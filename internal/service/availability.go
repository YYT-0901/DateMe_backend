package service

import (
	"context"
	"fmt"
	"sort"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type HoursPreference struct {
	Enabled bool   `json:"enabled"`
	Start   string `json:"start"`
	End     string `json:"end"`
}

type NotificationPreferences struct {
	System bool `json:"system"`
	Email  bool `json:"email"`
}

func minute(v string) (int, error) {
	if v == "24:00" {
		return 1440, nil
	}
	t, err := time.Parse("15:04", v)
	if err != nil {
		return 0, bad("invalid_time")
	}
	return t.Hour()*60 + t.Minute(), nil
}
func hoursRule(user, day, start, end string, closed bool) (AvailabilityRule, error) {
	r := AvailabilityRule{OwnerID: user, Day: day, Closed: closed}
	if closed {
		return r, nil
	}
	a, e1 := minute(start)
	b, e2 := minute(end)
	if e1 != nil || e2 != nil || a >= b || a == 1440 {
		return r, bad("invalid_time")
	}
	r.StartMinute, r.EndMinute = a, b
	return r, nil
}
func saveRule(tx *gorm.DB, r AvailabilityRule) error {
	return tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "owner_id"}, {Name: "day"}}, DoUpdates: clause.AssignmentColumns([]string{"closed", "start_minute", "end_minute"})}).Create(&r).Error
}

func (s *Service) setDefaultAvailability(ctx context.Context, user string, p HoursPreference) error {
	rule, err := hoursRule(user, "", p.Start, p.End, false)
	if err != nil {
		return err
	}
	rule.Closed = !p.Enabled
	return s.transaction(ctx, func(tx *gorm.DB) error {
		if err := lockUsers(tx, user); err != nil {
			return err
		}
		if err := saveRule(tx, rule); err != nil {
			return err
		}
		s.queueSync(tx, user, "availability_updated", "calendar", "settings")
		return nil
	})
}
func (s *Service) savePreferences(ctx context.Context, user string, c Command) error {
	var rule AvailabilityRule
	if p := c.DefaultAvailability; p != nil {
		var err error
		rule, err = hoursRule(user, "", p.Start, p.End, false)
		if err != nil {
			return err
		}
		rule.Closed = !p.Enabled
	}
	return s.transaction(ctx, func(tx *gorm.DB) error {
		if err := lockUsers(tx, user); err != nil {
			return err
		}
		if err := tx.Model(&User{ID: user}).Select("timezone", "default_public_name").Updates(&User{Timezone: c.Timezone, DefaultPublicName: c.Visibility == "public-name"}).Error; err != nil {
			return err
		}
		if c.DefaultAvailability != nil {
			if err := saveRule(tx, rule); err != nil {
				return err
			}
		}
		s.queueSync(tx, user, "preferences_updated", "home", "calendar", "settings")
		return nil
	})
}
func (s *Service) saveNotificationPreferences(ctx context.Context, user string, c Command) error {
	if c.SystemNotifications == nil && c.EmailNotifications == nil {
		return bad("invalid_request")
	}
	return s.transaction(ctx, func(tx *gorm.DB) error {
		if err := lockUsers(tx, user); err != nil {
			return err
		}
		cols := make([]string, 0, 2)
		update := User{}
		if c.SystemNotifications != nil {
			cols = append(cols, "system_notifications")
			update.SystemNotifications = *c.SystemNotifications
		}
		if c.EmailNotifications != nil {
			cols = append(cols, "email_notifications")
			update.EmailNotifications = *c.EmailNotifications
		}
		if err := tx.Model(&User{ID: user}).Select(cols).Updates(&update).Error; err != nil {
			return err
		}
		s.queueSync(tx, user, "notification_preferences_updated", "home", "settings")
		return nil
	})
}
func (s *Service) setDateAvailability(ctx context.Context, user string, c Command) error {
	if c.Mode != "inherit" && c.Mode != "custom" && c.Mode != "closed" {
		return bad("invalid_request")
	}
	day, err := time.Parse("2006-01-02", c.Day)
	if err != nil || day.Year() < 1000 {
		return bad("invalid_time")
	}
	rule, err := hoursRule(user, c.Day, c.Start, c.End, c.Mode != "custom")
	if err != nil {
		return err
	}
	return s.transaction(ctx, func(tx *gorm.DB) error {
		if err := lockUsers(tx, user); err != nil {
			return err
		}
		var u User
		if err := tx.Where(&User{ID: user}).Take(&u).Error; err != nil {
			return err
		}
		loc, err := time.LoadLocation(u.Timezone)
		if err != nil {
			return err
		}
		a, err := time.ParseInLocation("2006-01-02", c.Day, loc)
		if err != nil {
			return bad("invalid_time")
		}
		b := a.AddDate(0, 0, 1)
		if !b.After(s.Now()) {
			return bad("invalid_time")
		}
		if c.Mode == "custom" {
			_, startOK := localBoundary(a, rule.StartMinute, loc)
			_, endOK := localBoundary(a, rule.EndMinute, loc)
			if !startOK || !endOK {
				return bad("invalid_time")
			}
		}
		// Split legacy intervals at the date boundary so restoring inheritance cannot revive them.
		var old []Availability
		if err := tx.Where("owner_id = ? AND starts_at < ? AND ends_at > ?", user, b.UTC(), a.UTC()).Find(&old).Error; err != nil {
			return err
		}
		for _, w := range old {
			if err := tx.Delete(&w).Error; err != nil {
				return err
			}
			if w.StartsAt.Before(a) {
				if err := tx.Create(&Availability{ID: id(), OwnerID: user, StartsAt: w.StartsAt, EndsAt: a.UTC()}).Error; err != nil {
					return err
				}
			}
			if w.EndsAt.After(b) {
				if err := tx.Create(&Availability{ID: id(), OwnerID: user, StartsAt: b.UTC(), EndsAt: w.EndsAt}).Error; err != nil {
					return err
				}
			}
		}
		if c.Mode == "inherit" {
			if err := tx.Where("owner_id = ? AND day = ?", user, c.Day).Delete(&AvailabilityRule{}).Error; err != nil {
				return err
			}
		} else if err := saveRule(tx, rule); err != nil {
			return err
		}
		s.queueSync(tx, user, "availability_updated", "calendar", "settings")
		return nil
	})
}

func clockMinute(v int) string { return fmt.Sprintf("%02d:%02d", v/60, v%60) }

// Recurring wall-clock boundaries must resolve to exactly one instant. On a DST
// gap or fold the day's default is closed, matching explicit input validation.
func localBoundary(day time.Time, minutes int, loc *time.Location) (time.Time, bool) {
	target := time.Date(day.Year(), day.Month(), day.Day(), 0, minutes, 0, 0, time.UTC)
	offsets := map[int]bool{}
	for h := -36; h <= 36; h++ {
		_, offset := target.Add(time.Duration(h) * time.Hour).In(loc).Zone()
		offsets[offset] = true
	}
	var match time.Time
	count := 0
	for offset := range offsets {
		candidate := target.Add(-time.Duration(offset) * time.Second)
		wall := candidate.In(loc)
		if wall.Format("2006-01-02 15:04") == target.Format("2006-01-02 15:04") {
			match = candidate
			count++
		}
	}
	return match, count == 1
}

func effectiveWindows(u User, a, b time.Time, legacy []Availability, rules []AvailabilityRule) ([]Availability, error) {
	loc, err := time.LoadLocation(u.Timezone)
	if err != nil {
		return nil, err
	}
	byDay := map[string]AvailabilityRule{}
	for _, r := range rules {
		byDay[r.Day] = r
	}
	start := a.In(loc)
	day := time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, loc)
	result := []Availability{}
	for ; day.Before(b); day = day.AddDate(0, 0, 1) {
		next := day.AddDate(0, 0, 1)
		key := day.Format("2006-01-02")
		rule, explicit := byDay[key]
		if !explicit {
			found := false
			for _, w := range legacy {
				if w.StartsAt.Before(next) && w.EndsAt.After(day) {
					found = true
					w.StartsAt = maxTime(w.StartsAt, day)
					w.EndsAt = minTime(w.EndsAt, next)
					result = append(result, w)
				}
			}
			if found {
				continue
			}
			rule = byDay[""]
		}
		if rule.Closed || rule.EndMinute <= rule.StartMinute {
			continue
		}
		x, ok1 := localBoundary(day, rule.StartMinute, loc)
		y, ok2 := localBoundary(day, rule.EndMinute, loc)
		if ok1 && ok2 && y.After(x) {
			result = append(result, Availability{ID: "rule-" + u.ID + "-" + key, OwnerID: u.ID, StartsAt: x, EndsAt: y})
		}
	}
	sort.Slice(result, func(i, j int) bool { return result[i].StartsAt.Before(result[j].StartsAt) })
	return result, nil
}
func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}
func maxTime(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}
func loadWindows(tx *gorm.DB, u User, a, b time.Time) ([]Availability, error) {
	var legacy []Availability
	var rules []AvailabilityRule
	loc, err := time.LoadLocation(u.Timezone)
	if err != nil {
		return nil, err
	}
	local := a.In(loc)
	day := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, loc)
	last := b.In(loc)
	endDay := time.Date(last.Year(), last.Month(), last.Day(), 0, 0, 0, 0, loc).AddDate(0, 0, 1)
	if err := tx.Where("owner_id = ? AND starts_at < ? AND ends_at > ?", u.ID, endDay.UTC(), day.UTC()).Find(&legacy).Error; err != nil {
		return nil, err
	}
	if err := tx.Where("owner_id = ? AND (day = '' OR day BETWEEN ? AND ?)", u.ID, day.Format("2006-01-02"), b.In(loc).Format("2006-01-02")).Find(&rules).Error; err != nil {
		return nil, err
	}
	return effectiveWindows(u, a, b, legacy, rules)
}
