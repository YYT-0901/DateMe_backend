package service

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net"
	"net/smtp"
	"strings"
	"text/template"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (s *Service) message(key string, data map[string]any) string {
	value, ok := s.Text[key]
	if !ok {
		panic("message catalog key missing: " + key)
	}
	t, err := template.New(key).Option("missingkey=error").Parse(value)
	if err != nil {
		panic("invalid message template")
	}
	var body bytes.Buffer
	if err := t.Execute(&body, data); err != nil {
		panic("message template parameters missing")
	}
	return body.String()
}
func (s *Service) queueMail(tx *gorm.DB, email, subjectKey, body, kind, ref string, expected Status) error {
	return tx.Create(&MailTask{ID: id(), ToEmail: email, Subject: s.message(subjectKey, nil), Body: body, Kind: kind, RefID: ref, ExpectedStatus: expected, State: "pending", NextAt: s.Now(), CreatedAt: s.Now()}).Error
}
func (s *Service) emit(tx *gorm.DB, b Booking, event, actor, kind, ref string, expected Status) error {
	var users []User
	if err := tx.Where("id IN ?", []string{b.OwnerID, b.RequesterID, actor}).Find(&users).Error; err != nil {
		return err
	}
	byID := map[string]User{}
	for _, u := range users {
		byID[u.ID] = u
	}
	now := s.Now()
	for _, to := range []string{b.OwnerID, b.RequesterID} {
		u := byID[to]
		loc, err := time.LoadLocation(u.Timezone)
		if err != nil {
			loc = time.UTC
		}
		data := map[string]any{"Actor": byID[actor].Name, "Title": b.Title, "Start": b.StartsAt.In(loc).Format("2006-01-02 15:04"), "End": b.EndsAt.In(loc).Format("2006-01-02 15:04"), "Timezone": u.Timezone, "URL": s.Config.PublicURL + "/#bookings"}
		title := s.message("event_"+event, data)
		data["Event"] = title
		noticeBody := s.message("notice_body", data)
		var mailID *string
		if u.EmailNotifications {
			body := s.message("event_body", data)
			task := MailTask{ID: id(), ToEmail: u.Email, Subject: s.message("booking_subject", nil), Body: body, Kind: kind, RefID: ref, ExpectedStatus: expected, State: "pending", NextAt: now, CreatedAt: now}
			if err := tx.Create(&task).Error; err != nil {
				return err
			}
			mailID = &task.ID
		}
		notice := Notice{ID: id(), ToID: to, BookingID: &b.ID, Title: title, Body: noticeBody, MailID: mailID, CreatedAt: now}
		if err := tx.Create(&notice).Error; err != nil {
			return err
		}
		shouldNotify := u.SystemNotifications && (to != actor || event == "expired" || event == "proposal_expired")
		ev := RealtimeEvent{
			Type:      "sync",
			Event:     event,
			ID:        notice.ID,
			BookingID: b.ID,
			Route:     "bookings",
			Notify:    shouldNotify,
			Scopes:    []string{"home", "bookings", "calendar", "messages"},
			At:        instant(now),
		}
		if shouldNotify {
			ev.Type = "notification"
			ev.Title = title
			ev.Body = noticeBody
			if err := s.queuePush(tx, to, event, title, noticeBody, "bookings", &b.ID, nil, &notice.ID); err != nil {
				return err
			}
		}
		s.queueEvent(tx, to, ev)
	}
	return nil
}
func (s *Service) retryMail(ctx context.Context, user, noticeID string) error {
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var n Notice
		if err := tx.Where(&Notice{ID: noticeID, ToID: user}).Take(&n).Error; err != nil {
			return notFound(err)
		}
		if n.MailID == nil || *n.MailID == "" {
			return bad("mail_not_retryable")
		}
		var task MailTask
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where(&MailTask{ID: *n.MailID}).Take(&task).Error; err != nil {
			return err
		}
		if task.State == "sent" || task.State == "pending" || task.State == "sending" {
			return nil
		}
		if task.State != "failed" {
			return bad("mail_not_retryable")
		}
		return tx.Model(&task).Select("state", "attempts", "next_at", "lease_until", "last_error").Updates(&MailTask{State: "pending", Attempts: 0, NextAt: s.Now(), LeaseUntil: nil, LastError: ""}).Error
	})
}
func (s *Service) taskCurrent(tx *gorm.DB, m MailTask) (bool, error) {
	switch m.Kind {
	case "auth":
		var v Verification
		err := tx.Where(&Verification{ID: m.RefID}).Take(&v).Error
		if err != nil {
			return false, err
		}
		return !v.Consumed && s.Now().Before(v.ExpiresAt), nil
	case "booking", "proposal", "token":
		// Each committed business event must be delivered, even if the request
		// subsequently changes state. The message describes an event in history.
		return true, nil
	case "invite":
		var i Invitation
		err := tx.Where(&Invitation{ID: m.RefID}).Take(&i).Error
		return i.Status == Pending, err
	}
	return false, nil
}
func (s *Service) ProcessMail(ctx context.Context) (bool, error) {
	var job MailTask
	found := false
	err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		err := tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).Where("((state IN ? AND attempts < 5 AND next_at <= ?) OR (state = ? AND lease_until < ?))", []string{"pending", "failed"}, s.Now(), "sending", s.Now()).Order("created_at, id").Take(&job).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		found = true
		current, err := s.taskCurrent(tx, job)
		if err != nil {
			return err
		}
		if !current {
			job.State = "skipped"
			return tx.Model(&job).Select("state", "body", "lease_until").Updates(&MailTask{State: "skipped", Body: "", LeaseUntil: nil}).Error
		}
		lease := s.Now().Add(time.Minute)
		job.State = "sending"
		job.Attempts++
		job.LeaseUntil = &lease
		return tx.Model(&job).Select("state", "attempts", "lease_until").Updates(&job).Error
	})
	if err != nil || !found || job.State != "sending" {
		return found, err
	}
	err = s.sendSMTP(ctx, job)
	update := MailTask{State: "sent", Body: "", LeaseUntil: nil, NextAt: s.Now()}
	if err != nil {
		update.State = "failed"
		update.Body = job.Body
		update.LastError = "smtp_delivery_failed"
		update.NextAt = s.Now().Add(time.Duration(1<<min(job.Attempts, 5)) * 15 * time.Second)
	}
	result := s.DB.WithContext(ctx).Model(&MailTask{ID: job.ID}).Where("state = ? AND attempts = ?", "sending", job.Attempts).Select("state", "body", "lease_until", "last_error", "next_at").Updates(&update)
	return true, result.Error
}
func (s *Service) sendSMTP(ctx context.Context, m MailTask) error {
	address := net.JoinHostPort(s.Config.SMTPHost, s.Config.SMTPPort)
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	var conn net.Conn
	var err error
	tlsConfig := &tls.Config{ServerName: s.Config.SMTPHost, MinVersion: tls.VersionTLS12}
	if s.Config.SMTPTLS == "tls" {
		conn, err = (&tls.Dialer{NetDialer: dialer, Config: tlsConfig}).DialContext(ctx, "tcp", address)
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", address)
	}
	if err != nil {
		return err
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	conn.SetDeadline(time.Now().Add(10 * time.Second))
	client, err := smtp.NewClient(conn, s.Config.SMTPHost)
	if err != nil {
		return err
	}
	defer client.Close()
	if s.Config.SMTPTLS == "starttls" {
		if err := client.StartTLS(tlsConfig); err != nil {
			return err
		}
	}
	if s.Config.SMTPUser != "" {
		if err := client.Auth(smtp.PlainAuth("", s.Config.SMTPUser, s.Config.SMTPPassword, s.Config.SMTPHost)); err != nil {
			return err
		}
	}
	if err := client.Mail(s.Config.SMTPFrom); err != nil {
		return err
	}
	if err := client.Rcpt(m.ToEmail); err != nil {
		return err
	}
	w, err := client.Data()
	if err != nil {
		return err
	}
	body := "From: DateMe <" + s.Config.SMTPFrom + ">\r\nTo: <" + m.ToEmail + ">\r\nSubject: " + mime.QEncoding.Encode("utf-8", m.Subject) + "\r\nDate: " + s.Now().Format(time.RFC1123Z) + "\r\nMessage-ID: <" + m.ID + "@dateme.local>\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: 8bit\r\n\r\n" + strings.ReplaceAll(strings.ReplaceAll(m.Body, "\r\n", "\n"), "\n", "\r\n")
	if _, err := io.WriteString(w, body); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return client.Quit()
}
func (s *Service) Expire(ctx context.Context) error {
	var rows []Booking
	if err := s.DB.WithContext(ctx).Where(&Booking{Status: Pending}).Where("starts_at <= ?", s.Now()).Limit(100).Find(&rows).Error; err != nil {
		return err
	}
	for _, row := range rows {
		err := s.bookingTransaction(ctx, row.ID, func(tx *gorm.DB, b *Booking) error {
			if b.Status != Pending || b.StartsAt.After(s.Now()) {
				return nil
			}
			if err := tx.Model(b).Select("status", "reason", "active_key").Updates(&Booking{Status: Expired, Reason: "start_time_reached", ActiveKey: nil}).Error; err != nil {
				return err
			}
			b.Status = Expired
			return s.emit(tx, *b, "expired", b.OwnerID, "booking", b.ID, Expired)
		})
		if err != nil {
			return err
		}
	}
	var proposals []Proposal
	stale := s.DB.Model(&Booking{}).Select("id").Where("status <> ? OR starts_at <= ?", Confirmed, s.Now())
	if err := s.DB.WithContext(ctx).Where(&Proposal{Status: Pending}).Where("booking_id IN (?) OR starts_at <= ?", stale, s.Now()).Limit(100).Find(&proposals).Error; err != nil {
		return err
	}
	for _, p := range proposals {
		err := s.bookingTransaction(ctx, p.BookingID, func(tx *gorm.DB, b *Booking) error {
			if b.Status == Confirmed && b.StartsAt.After(s.Now()) && (p.StartsAt == nil || p.StartsAt.After(s.Now())) {
				return nil
			}
			result := tx.Model(&Proposal{ID: p.ID}).Where(&Proposal{Status: Pending}).Select("status", "active_key").Updates(&Proposal{Status: Expired, ActiveKey: nil})
			if result.Error != nil || result.RowsAffected == 0 {
				return result.Error
			}
			return s.emit(tx, *b, "proposal_expired", p.ToID, "proposal", p.ID, Expired)
		})
		if err != nil {
			return err
		}
	}
	return nil
}
func (s *Service) RunWorker(ctx context.Context) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	lastExpiry := time.Time{}
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		for i := 0; i < 20; i++ {
			if s.Now().Sub(lastExpiry) >= 30*time.Second {
				if err := s.Expire(ctx); err != nil && ctx.Err() == nil {
					slog.Error("expiration worker failed", "error_type", fmtType(err))
				}
				lastExpiry = s.Now()
			}
			foundMail, mailErr := s.ProcessMail(ctx)
			if mailErr != nil && ctx.Err() == nil {
				slog.Error("mail worker failed", "error_type", fmtType(mailErr))
			}
			foundPush, pushErr := s.ProcessPush(ctx)
			if pushErr != nil && ctx.Err() == nil {
				slog.Error("push worker failed", "error_type", fmtType(pushErr))
			}
			if mailErr != nil && pushErr != nil {
				break
			}
			if !foundMail && !foundPush {
				break
			}
		}
	}
}
