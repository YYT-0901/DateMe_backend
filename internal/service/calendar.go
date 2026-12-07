package service

import (
	"context"
	"strings"
	"time"

	"gorm.io/gorm"
)

func overlappingActivities(tx *gorm.DB, users []string, a, b time.Time) *gorm.DB {
	return tx.Model(&Activity{}).Where("(owner_id IN ? OR requester_id IN ?) AND starts_at < ? AND ends_at > ?", users, users, b, a)
}

func occupied(tx *gorm.DB, users []string, a, b time.Time, ignoreBooking string) (bool, error) {
	q := overlappingActivities(tx, users, a, b)
	if ignoreBooking != "" {
		q = q.Where("booking_id IS NULL OR booking_id <> ?", ignoreBooking)
	}
	var count int64
	err := q.Count(&count).Error
	return count > 0, err
}
func (s *Service) available(tx *gorm.DB, owner, requester string, a, b time.Time, ignore string) error {
	if !a.After(s.Now()) {
		return bad("invalid_time")
	}
	if err := requireFriend(tx, owner, requester); err != nil {
		return err
	}
	var u User
	if err := tx.Where(&User{ID: owner}).Take(&u).Error; err != nil {
		return err
	}
	windows, err := loadWindows(tx, u, a, b)
	if err != nil {
		return err
	}
	cursor := a
	for _, w := range windows {
		if w.StartsAt.After(cursor) {
			break
		}
		if w.EndsAt.After(cursor) {
			cursor = w.EndsAt
		}
		if !cursor.Before(b) {
			break
		}
	}
	if cursor.Before(b) {
		return bad("not_available")
	}
	busy, err := occupied(tx, []string{owner, requester}, a, b, ignore)
	if err != nil {
		return err
	}
	if busy {
		return bad("time_conflict")
	}
	return nil
}
func setGrants(tx *gorm.DB, a Activity, users []string) error {
	unique := map[string]bool{}
	for _, user := range users {
		if user == a.OwnerID || user == a.RequesterID {
			continue
		}
		if err := requireFriend(tx, a.OwnerID, user); err != nil {
			return err
		}
		unique[user] = true
	}
	if err := tx.Where(&ActivityGrant{ActivityID: a.ID}).Delete(&ActivityGrant{}).Error; err != nil {
		return err
	}
	for user := range unique {
		if err := tx.Create(&ActivityGrant{ActivityID: a.ID, UserID: user}).Error; err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) selfActivityRange(tx *gorm.DB, user, skipID string, c Command) (time.Time, time.Time, error) {
	start, end, err := parseRange(c, s.Now(), true)
	if err != nil {
		return start, end, err
	}
	query := overlappingActivities(tx, []string{user}, start, end)
	if skipID != "" {
		query = query.Where("id <> ?", skipID)
	}
	var count int64
	if err := query.Count(&count).Error; err != nil {
		return start, end, err
	}
	if count > 0 {
		return start, end, bad("time_conflict")
	}
	if !start.After(s.Now()) {
		return start, end, bad("invalid_time")
	}
	return start, end, nil
}

func (s *Service) createActivity(ctx context.Context, user string, c Command) error {
	if err := validText(c); err != nil {
		return err
	}
	return s.transaction(ctx, func(tx *gorm.DB) error {
		if err := lockUsers(tx, user); err != nil {
			return err
		}
		a, b, err := s.selfActivityRange(tx, user, "", c)
		if err != nil {
			return err
		}
		name := strings.TrimSpace(c.PublicName)
		if c.PublishName && name == "" {
			name = c.Title
		}
		row := Activity{ID: id(), OwnerID: user, Title: strings.TrimSpace(c.Title), Place: c.Place, Notes: c.Notes, PublicName: name, PublishName: c.PublishName, StartsAt: a, EndsAt: b, CreatedAt: s.Now()}
		if err := tx.Create(&row).Error; err != nil {
			return err
		}
		c.setCreatedID(row.ID)
		if err := setGrants(tx, row, c.DetailUsers); err != nil {
			return err
		}
		s.queueSync(tx, user, "calendar_updated", "calendar")
		return nil
	})
}

func (s *Service) withUpcomingSelfActivity(ctx context.Context, user, activityID string, edit func(*gorm.DB, Activity) error) error {
	return s.transaction(ctx, func(tx *gorm.DB) error {
		if err := lockUsers(tx, user); err != nil {
			return err
		}
		var activity Activity
		if err := tx.Where("id = ? AND owner_id = ? AND booking_id IS NULL", activityID, user).Take(&activity).Error; err != nil {
			return notFound(err)
		}
		if !activity.StartsAt.After(s.Now()) {
			return bad("activity_started")
		}
		return edit(tx, activity)
	})
}

func (s *Service) updateActivity(ctx context.Context, user string, c Command) error {
	if err := validText(c); err != nil {
		return err
	}
	return s.withUpcomingSelfActivity(ctx, user, c.ID, func(tx *gorm.DB, activity Activity) error {
		start, end, err := s.selfActivityRange(tx, user, activity.ID, c)
		if err != nil {
			return err
		}
		changes := Activity{Title: strings.TrimSpace(c.Title), Place: c.Place, Notes: c.Notes, StartsAt: start, EndsAt: end}
		if err := tx.Model(&activity).Select("title", "place", "notes", "starts_at", "ends_at").Updates(&changes).Error; err != nil {
			return err
		}
		s.queueSync(tx, user, "calendar_updated", "calendar")
		return nil
	})
}

func (s *Service) deleteActivity(ctx context.Context, user, activityID string) error {
	return s.withUpcomingSelfActivity(ctx, user, activityID, func(tx *gorm.DB, activity Activity) error {
		if err := tx.Where(&ActivityGrant{ActivityID: activity.ID}).Delete(&ActivityGrant{}).Error; err != nil {
			return err
		}
		if err := tx.Delete(&activity).Error; err != nil {
			return err
		}
		s.queueSync(tx, user, "calendar_updated", "calendar")
		return nil
	})
}

func findActivity(tx *gorm.DB, displayID string) (Activity, error) {
	var a Activity
	var err error
	if strings.HasPrefix(displayID, "activity-") {
		err = tx.Where("booking_id = ?", strings.TrimPrefix(displayID, "activity-")).Take(&a).Error
	} else {
		err = tx.Where(&Activity{ID: displayID}).Take(&a).Error
	}
	return a, notFound(err)
}
func (s *Service) visibility(ctx context.Context, user string, c Command) error {
	if len([]rune(c.PublicName)) > 200 {
		return bad("invalid_text")
	}
	return s.transaction(ctx, func(tx *gorm.DB) error {
		if err := lockUsers(tx, user); err != nil {
			return err
		}
		a, err := findActivity(tx, c.ID)
		if err != nil {
			return err
		}
		if a.OwnerID != user {
			return denied()
		}
		name := strings.TrimSpace(c.PublicName)
		if c.PublishName && name == "" {
			name = a.Title
		}
		if err := tx.Model(&a).Select("public_name", "publish_name").Updates(&Activity{PublicName: name, PublishName: c.PublishName}).Error; err != nil {
			return err
		}
		if err := setGrants(tx, a, c.DetailUsers); err != nil {
			return err
		}
		s.queueSync(tx, user, "calendar_updated", "calendar", "bookings")
		return nil
	})
}
func (s *Service) addAvailability(ctx context.Context, user string, c Command) error {
	a, b, err := parseRange(c, s.Now(), false)
	if err != nil {
		return err
	}
	return s.transaction(ctx, func(tx *gorm.DB) error {
		if err := lockUsers(tx, user); err != nil {
			return err
		}
		if !a.After(s.Now()) {
			return bad("invalid_time")
		}
		var count int64
		if err := tx.Model(&Availability{}).Where(&Availability{OwnerID: user, StartsAt: a, EndsAt: b}).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return nil
		}
		if err := tx.Create(&Availability{ID: id(), OwnerID: user, StartsAt: a, EndsAt: b}).Error; err != nil {
			return err
		}
		s.queueSync(tx, user, "availability_updated", "calendar")
		return nil
	})
}
