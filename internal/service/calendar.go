package service

import (
	"context"
	"strings"
	"time"

	"gorm.io/gorm"
)

func occupied(tx *gorm.DB, users []string, a, b time.Time, ignoreBooking string) (bool, error) {
	q := tx.Model(&Activity{}).Where("(owner_id IN ? OR requester_id IN ?) AND starts_at < ? AND ends_at > ?", users, users, b, a)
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
func (s *Service) createActivity(ctx context.Context, user string, c Command) error {
	if err := validText(c); err != nil {
		return err
	}
	a, b, err := parseRange(c, s.Now(), true)
	if err != nil {
		return err
	}
	return s.transaction(ctx, func(tx *gorm.DB) error {
		if err := lockUsers(tx, user); err != nil {
			return err
		}
		busy, err := occupied(tx, []string{user}, a, b, "")
		if err != nil {
			return err
		}
		if busy {
			return bad("time_conflict")
		}
		if !a.After(s.Now()) {
			return bad("invalid_time")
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
		return setGrants(tx, row, c.DetailUsers)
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
		return setGrants(tx, a, c.DetailUsers)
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
		return tx.Create(&Availability{ID: id(), OwnerID: user, StartsAt: a, EndsAt: b}).Error
	})
}
