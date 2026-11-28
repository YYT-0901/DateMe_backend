package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (s *Service) bookingTransaction(ctx context.Context, bookingID string, fn func(*gorm.DB, *Booking) error) error {
	var original Booking
	if err := s.businessDB(ctx).Where(&Booking{ID: bookingID}).Take(&original).Error; err != nil {
		return notFound(err)
	}
	return s.transaction(ctx, func(tx *gorm.DB) error {
		if err := lockUsers(tx, original.OwnerID, original.RequesterID); err != nil {
			return err
		}
		var b Booking
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where(&Booking{ID: bookingID}).Take(&b).Error; err != nil {
			return err
		}
		return fn(tx, &b)
	})
}
func (s *Service) createBooking(ctx context.Context, user string, c Command) error {
	if err := validText(c); err != nil {
		return err
	}
	if c.Owner == "" || c.ClientKey == "" || len(c.ClientKey) > 80 {
		return bad("invalid_request")
	}
	a, b, err := parseRange(c, time.Time{}, true)
	if err != nil {
		return err
	}
	payload, _ := json.Marshal([]string{c.Owner, strings.TrimSpace(c.Title), c.Place, c.Notes, instant(a), instant(b)})
	requestHash := digest(string(payload))
	return s.transaction(ctx, func(tx *gorm.DB) error {
		if err := lockUsers(tx, user, c.Owner); err != nil {
			return err
		}
		var existing Booking
		err := tx.Where(&Booking{RequesterID: user, ClientKey: c.ClientKey}).Take(&existing).Error
		if err == nil {
			if existing.RequestHash == requestHash {
				c.setCreatedID(existing.ID)
				return nil
			}
			return bad("idempotency_conflict")
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if err := s.available(tx, c.Owner, user, a, b, ""); err != nil {
			return err
		}
		key := digest(c.Owner + ":" + user + ":" + a.Format(time.RFC3339Nano) + ":" + b.Format(time.RFC3339Nano))
		var count int64
		if err := tx.Model(&Booking{}).Where(&Booking{ActiveKey: &key}).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return bad("duplicate_request")
		}
		row := Booking{ID: id(), OwnerID: c.Owner, RequesterID: user, Title: strings.TrimSpace(c.Title), Place: c.Place, Notes: c.Notes, StartsAt: a, EndsAt: b, Status: Pending, ActiveKey: &key, ClientKey: c.ClientKey, RequestHash: requestHash, CreatedAt: s.Now()}
		if err := tx.Create(&row).Error; err != nil {
			return err
		}
		c.setCreatedID(row.ID)
		return s.emit(tx, row, "submitted", user, "booking", row.ID, Pending)
	})
}
func (s *Service) expireConflicts(tx *gorm.DB, b Booking) error {
	var rows []Booking
	if err := tx.Where(&Booking{Status: Pending}).Where("id <> ? AND (owner_id IN ? OR requester_id IN ?) AND starts_at < ? AND ends_at > ?", b.ID, []string{b.OwnerID, b.RequesterID}, []string{b.OwnerID, b.RequesterID}, b.EndsAt, b.StartsAt).Order("id").Find(&rows).Error; err != nil {
		return err
	}
	for _, other := range rows {
		result := tx.Model(&Booking{ID: other.ID}).Where(&Booking{Status: Pending}).Select("status", "active_key", "reason").Updates(&Booking{Status: Expired, ActiveKey: nil, Reason: "schedule_conflict"})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			continue
		}
		other.Status = Expired
		if err := s.emit(tx, other, "expired", b.OwnerID, "booking", other.ID, Expired); err != nil {
			return err
		}
	}
	return nil
}
func (s *Service) replyBooking(ctx context.Context, user string, c Command) error {
	return s.bookingTransaction(ctx, c.ID, func(tx *gorm.DB, b *Booking) error {
		if b.OwnerID != user {
			return denied()
		}
		target := Rejected
		if c.Accept {
			target = Confirmed
		}
		if b.Status == target && !isAgentWrite(ctx) {
			return nil
		}
		if b.Status != Pending {
			return stateChanged()
		}
		if !b.StartsAt.After(s.Now()) {
			return bad("activity_started")
		}
		if c.Accept {
			if err := s.available(tx, b.OwnerID, b.RequesterID, b.StartsAt, b.EndsAt, ""); err != nil {
				return err
			}
			row := Activity{ID: id(), BookingID: &b.ID, OwnerID: b.OwnerID, RequesterID: b.RequesterID, Title: b.Title, Place: b.Place, Notes: b.Notes, StartsAt: b.StartsAt, EndsAt: b.EndsAt, Revision: 1, CreatedAt: s.Now()}
			if err := tx.Create(&row).Error; err != nil {
				return err
			}
			version := BookingVersion{ID: id(), BookingID: b.ID, Number: 1, StartsAt: b.StartsAt, EndsAt: b.EndsAt, Title: b.Title, ApprovedBy: user, CreatedAt: s.Now()}
			if err := tx.Create(&version).Error; err != nil {
				return err
			}
		}
		update := Booking{Status: target, ActiveKey: b.ActiveKey}
		if !c.Accept {
			update.ActiveKey = nil
		}
		if err := tx.Model(b).Select("status", "active_key").Updates(&update).Error; err != nil {
			return err
		}
		b.Status = target
		if c.Accept {
			if err := s.expireConflicts(tx, *b); err != nil {
				return err
			}
		}
		event := "rejected"
		if c.Accept {
			event = "confirmed"
		}
		return s.emit(tx, *b, event, user, "booking", b.ID, target)
	})
}
func (s *Service) withdraw(ctx context.Context, user string, c Command) error {
	return s.bookingTransaction(ctx, c.ID, func(tx *gorm.DB, b *Booking) error {
		if b.RequesterID != user {
			return denied()
		}
		if b.Status == Withdrawn && !isAgentWrite(ctx) {
			return nil
		}
		if b.Status != Pending {
			return stateChanged()
		}
		if err := tx.Model(b).Select("status", "active_key").Updates(&Booking{Status: Withdrawn, ActiveKey: nil}).Error; err != nil {
			return err
		}
		b.Status = Withdrawn
		return s.emit(tx, *b, "withdrawn", user, "booking", b.ID, Withdrawn)
	})
}
func (s *Service) createProposal(ctx context.Context, user string, c Command) error {
	if c.Kind != "change" && c.Kind != "cancel" {
		return bad("invalid_request")
	}
	if utf8.RuneCountInString(c.Reason) > 1000 {
		return bad("invalid_text")
	}
	return s.bookingTransaction(ctx, c.Booking, func(tx *gorm.DB, b *Booking) error {
		if !participant(*b, user) {
			return denied()
		}
		if b.Status != Confirmed {
			return stateChanged()
		}
		if !b.StartsAt.After(s.Now()) {
			return bad("activity_started")
		}
		var current Activity
		if err := tx.Where("booking_id = ?", b.ID).Take(&current).Error; err != nil {
			return err
		}
		var count int64
		if err := tx.Model(&Proposal{}).Where(&Proposal{ActiveKey: &b.ID}).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return bad("proposal_pending")
		}
		row := Proposal{ID: id(), BookingID: b.ID, Kind: c.Kind, FromID: user, ToID: b.OwnerID, Status: Pending, Base: current.Revision, Reason: c.Reason, ActiveKey: &b.ID, CreatedAt: s.Now()}
		if user == b.OwnerID {
			row.ToID = b.RequesterID
		}
		if c.Kind == "change" {
			a, end, err := parseRange(c, s.Now(), true)
			if err != nil {
				return err
			}
			if err := s.available(tx, b.OwnerID, b.RequesterID, a, end, b.ID); err != nil {
				return err
			}
			row.StartsAt = &a
			row.EndsAt = &end
		}
		if err := tx.Create(&row).Error; err != nil {
			return err
		}
		c.setCreatedID(row.ID)
		return s.emit(tx, *b, c.Kind+"_requested", user, "proposal", row.ID, Pending)
	})
}
func (s *Service) replyProposal(ctx context.Context, user string, c Command) error {
	var original Proposal
	if err := s.businessDB(ctx).Where(&Proposal{ID: c.ID}).Take(&original).Error; err != nil {
		return notFound(err)
	}
	return s.bookingTransaction(ctx, original.BookingID, func(tx *gorm.DB, b *Booking) error {
		var p Proposal
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where(&Proposal{ID: c.ID}).Take(&p).Error; err != nil {
			return err
		}
		if p.ToID != user {
			return denied()
		}
		target := Rejected
		if c.Accept {
			target = Approved
		}
		if p.Status == target && !isAgentWrite(ctx) {
			return nil
		}
		if p.Status != Pending || b.Status != Confirmed {
			return stateChanged()
		}
		if !b.StartsAt.After(s.Now()) {
			return bad("activity_started")
		}
		var a Activity
		if err := tx.Where("booking_id = ?", b.ID).Take(&a).Error; err != nil {
			return err
		}
		if a.Revision != p.Base {
			return stateChanged()
		}
		if c.Accept && p.Kind == "change" {
			if p.StartsAt == nil || p.EndsAt == nil {
				return stateChanged()
			}
			if err := s.available(tx, b.OwnerID, b.RequesterID, *p.StartsAt, *p.EndsAt, b.ID); err != nil {
				return err
			}
			var previous BookingVersion
			if err := tx.Where(&BookingVersion{BookingID: b.ID, Number: a.Revision}).Take(&previous).Error; err != nil {
				return err
			}
			newVersion := BookingVersion{ID: id(), BookingID: b.ID, Number: a.Revision + 1, PreviousID: &previous.ID, StartsAt: *p.StartsAt, EndsAt: *p.EndsAt, Title: b.Title, ApprovedBy: user, CreatedAt: s.Now()}
			if err := tx.Create(&newVersion).Error; err != nil {
				return err
			}
			if err := tx.Model(&a).Select("starts_at", "ends_at", "revision").Updates(&Activity{StartsAt: *p.StartsAt, EndsAt: *p.EndsAt, Revision: a.Revision + 1}).Error; err != nil {
				return err
			}
			b.StartsAt = *p.StartsAt
			b.EndsAt = *p.EndsAt
			key := digest(b.OwnerID + ":" + b.RequesterID + ":" + b.StartsAt.Format(time.RFC3339Nano) + ":" + b.EndsAt.Format(time.RFC3339Nano))
			b.ActiveKey = &key
			if err := tx.Model(b).Select("starts_at", "ends_at", "active_key").Updates(b).Error; err != nil {
				return err
			}
			if err := s.expireConflicts(tx, *b); err != nil {
				return err
			}
		} else if c.Accept && p.Kind == "cancel" {
			if err := tx.Where(&ActivityGrant{ActivityID: a.ID}).Delete(&ActivityGrant{}).Error; err != nil {
				return err
			}
			if err := tx.Delete(&a).Error; err != nil {
				return err
			}
			b.Status = Cancelled
			b.ActiveKey = nil
			if err := tx.Model(b).Select("status", "active_key").Updates(b).Error; err != nil {
				return err
			}
		}
		if err := tx.Model(&p).Select("status", "active_key").Updates(&Proposal{Status: target, ActiveKey: nil}).Error; err != nil {
			return err
		}
		event := p.Kind + "_rejected"
		if c.Accept {
			event = p.Kind + "_approved"
		}
		return s.emit(tx, *b, event, user, "proposal", p.ID, target)
	})
}
