package service

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (s *Service) invite(ctx context.Context, user string, c Command) error {
	email, err := normalizeEmail(c.Email)
	if err != nil {
		return err
	}
	var recipient User
	if err := s.DB.WithContext(ctx).Where(&User{Email: email}).Take(&recipient).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return bad("user_not_found")
		}
		return err
	}
	if recipient.ID == user {
		return bad("cannot_invite_self")
	}
	if err := s.rateLimit(ctx, "invite:"+user, 30, time.Hour, 0); err != nil {
		return err
	}
	return s.transaction(ctx, func(tx *gorm.DB) error {
		if err := lockUsers(tx, user, recipient.ID); err != nil {
			return err
		}
		yes, err := isFriend(tx, user, recipient.ID)
		if err != nil {
			return err
		}
		if yes {
			return bad("already_friends")
		}
		a, b := canonical(user, recipient.ID)
		key := a + ":" + b
		var count int64
		if err := tx.Model(&Invitation{}).Where(&Invitation{ActiveKey: &key}).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return bad("invitation_pending")
		}
		row := Invitation{ID: id(), FromID: user, ToID: recipient.ID, Status: Pending, ActiveKey: &key, CreatedAt: s.Now()}
		if err := tx.Create(&row).Error; err != nil {
			return err
		}
		var actor User
		if err := tx.Where(&User{ID: user}).Take(&actor).Error; err != nil {
			return err
		}
		lang := LanguageFromContext(ctx)
		return s.queueMailFor(tx, lang, recipient.Email, "invite_subject", s.messageFor(lang, "invite_body", map[string]any{"Name": actor.Name, "URL": s.Config.PublicURL + "/#friends"}), "invite", row.ID, Pending)
	})
}
func (s *Service) replyInvite(ctx context.Context, user string, c Command) error {
	var original Invitation
	if err := s.DB.WithContext(ctx).Where(&Invitation{ID: c.ID}).Take(&original).Error; err != nil {
		return notFound(err)
	}
	if original.ToID != user {
		return denied()
	}
	return s.transaction(ctx, func(tx *gorm.DB) error {
		if err := lockUsers(tx, original.FromID, original.ToID); err != nil {
			return err
		}
		var row Invitation
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where(&Invitation{ID: c.ID}).Take(&row).Error; err != nil {
			return err
		}
		target := Rejected
		if c.Accept {
			target = Accepted
		}
		if row.Status == target {
			return nil
		}
		if row.Status != Pending {
			return stateChanged()
		}
		if err := tx.Model(&row).Select("status", "active_key").Updates(&Invitation{Status: target, ActiveKey: nil}).Error; err != nil {
			return err
		}
		if c.Accept {
			a, b := canonical(row.FromID, row.ToID)
			return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&Friendship{UserA: a, UserB: b, CreatedAt: s.Now()}).Error
		}
		return nil
	})
}
