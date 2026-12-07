package service

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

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
		now := s.Now()
		row := Invitation{ID: id(), FromID: user, ToID: recipient.ID, Status: Pending, ActiveKey: &key, CreatedAt: now}
		if err := tx.Create(&row).Error; err != nil {
			return err
		}
		var actor, targetUser User
		if err := tx.Where(&User{ID: user}).Take(&actor).Error; err != nil {
			return err
		}
		if err := tx.Where(&User{ID: recipient.ID}).Take(&targetUser).Error; err != nil {
			return err
		}
		var mailID *string
		if targetUser.EmailNotifications {
			task := MailTask{
				ID:             id(),
				ToEmail:        targetUser.Email,
				Subject:        s.message("invite_subject", nil),
				Body:           s.message("invite_body", map[string]any{"Name": actor.Name, "URL": s.Config.PublicURL + "/#friends"}),
				Kind:           "invite",
				RefID:          row.ID,
				ExpectedStatus: Pending,
				State:          "pending",
				NextAt:         now,
				CreatedAt:      now,
			}
			if err := tx.Create(&task).Error; err != nil {
				return err
			}
			mailID = &task.ID
		}
		title := s.message("event_friend_invited", map[string]any{"Actor": actor.Name})
		body := s.message("friend_invited_body", nil)
		notice := Notice{ID: id(), ToID: targetUser.ID, Title: title, Body: body, MailID: mailID, CreatedAt: now}
		if err := tx.Create(&notice).Error; err != nil {
			return err
		}
		ev := RealtimeEvent{
			Type:         "sync",
			Event:        "friend_invited",
			ID:           notice.ID,
			InvitationID: row.ID,
			Route:        "friends",
			Notify:       targetUser.SystemNotifications,
			Scopes:       []string{"home", "friends", "messages"},
			At:           instant(now),
		}
		if targetUser.SystemNotifications {
			ev.Type = "notification"
			ev.Title = title
			ev.Body = body
			if err := s.queuePush(tx, targetUser.ID, "friend_invited", title, body, "friends", nil, &row.ID, &notice.ID); err != nil {
				return err
			}
		}
		s.queueEvent(tx, targetUser.ID, ev)
		s.queueSync(tx, user, "friend_invited", "home", "friends")
		return nil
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
		now := s.Now()
		if c.Accept {
			a, b := canonical(row.FromID, row.ToID)
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&Friendship{UserA: a, UserB: b, CreatedAt: now}).Error; err != nil {
				return err
			}
		}
		var actor, sender User
		if err := tx.Where(&User{ID: user}).Take(&actor).Error; err != nil {
			return err
		}
		if err := tx.Where(&User{ID: row.FromID}).Take(&sender).Error; err != nil {
			return err
		}
		eventName := "friend_rejected"
		bodyKey := "friend_rejected_body"
		if c.Accept {
			eventName = "friend_accepted"
			bodyKey = "friend_accepted_body"
		}
		title := s.message("event_"+eventName, map[string]any{"Actor": actor.Name})
		body := s.message(bodyKey, nil)
		notice := Notice{ID: id(), ToID: sender.ID, Title: title, Body: body, CreatedAt: now}
		if err := tx.Create(&notice).Error; err != nil {
			return err
		}
		ev := RealtimeEvent{
			Type:         "sync",
			Event:        eventName,
			ID:           notice.ID,
			InvitationID: row.ID,
			Route:        "friends",
			Notify:       sender.SystemNotifications,
			Scopes:       []string{"home", "friends", "calendar", "messages"},
			At:           instant(now),
		}
		if sender.SystemNotifications {
			ev.Type = "notification"
			ev.Title = title
			ev.Body = body
			if err := s.queuePush(tx, sender.ID, eventName, title, body, "friends", nil, &row.ID, &notice.ID); err != nil {
				return err
			}
		}
		s.queueEvent(tx, sender.ID, ev)
		s.queueSync(tx, user, eventName, "home", "friends", "calendar")
		return nil
	})
}

func (s *Service) setFriendAlias(ctx context.Context, user string, c Command) error {
	if c.ID == user {
		return bad("invalid_request")
	}
	alias := strings.TrimSpace(c.Alias)
	if utf8.RuneCountInString(alias) > 80 || strings.ContainsAny(alias, "\r\n") {
		return bad("invalid_alias")
	}
	return s.transaction(ctx, func(tx *gorm.DB) error {
		if err := requireFriend(tx, user, c.ID); err != nil {
			return err
		}
		a, b := canonical(user, c.ID)
		column := "alias_b"
		if user == a {
			column = "alias_a"
		}
		if err := tx.Model(&Friendship{}).
			Where(&Friendship{UserA: a, UserB: b}).
			Update(column, alias).Error; err != nil {
			return err
		}
		s.queueSync(tx, user, "friend_alias_updated", "home", "friends", "calendar")
		return nil
	})
}
