package service

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"
)

func instant(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }
func (s *Service) personDTO(u User) map[string]any {
	r, _ := utf8.DecodeRuneInString(u.Name)
	colors := []string{"", "lilac", "peach", "blue", "rose"}
	color := 0
	for _, c := range u.ID {
		color += int(c)
	}
	region := s.Text["zone_"+u.Timezone]
	if region == "" {
		region = u.Timezone
	}
	return map[string]any{"id": u.ID, "name": u.Name, "short": u.Name, "letter": string(r), "email": u.Email, "region": region, "color": colors[color%len(colors)], "timezone": u.Timezone}
}
func (s *Service) State(ctx context.Context, session Session, week string) (map[string]any, error) {
	result := map[string]any{"viewer": session.UserID, "now": instant(s.Now()), "csrf": session.CSRF, "people": []any{}, "friendships": []any{}, "bookings": []any{}, "selfActivities": []any{}, "calendars": map[string][]any{}, "availability": []any{}, "invites": []any{}, "proposals": []any{}, "preferences": map[string]any{}, "notifications": []any{}}
	err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var current User
		if err := tx.Where(&User{ID: session.UserID}).Take(&current).Error; err != nil {
			return err
		}
		loc, err := time.LoadLocation(current.Timezone)
		if err != nil {
			return err
		}
		var start time.Time
		if week == "" {
			now := s.Now().In(loc)
			start = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
			start = start.AddDate(0, 0, -(int(start.Weekday())+6)%7)
		} else {
			start, err = time.ParseInLocation("2006-01-02", week, loc)
			if err != nil || start.Year() < 1000 {
				return bad("invalid_time")
			}
		}
		end := start.AddDate(0, 0, 7)
		result["week"] = start.Format("2006-01-02")
		friendIDs, err := friends(tx, current.ID)
		if err != nil {
			return err
		}
		calendarIDs := append([]string{current.ID}, friendIDs...)
		pairs := []any{}
		for _, friend := range friendIDs {
			pairs = append(pairs, []string{current.ID, friend})
		}
		result["friendships"] = pairs
		var invitations []Invitation
		if err := tx.Where("from_id = ? OR to_id = ?", current.ID, current.ID).Order("created_at DESC, id").Find(&invitations).Error; err != nil {
			return err
		}
		peopleIDs := append([]string{}, calendarIDs...)
		invites := []any{}
		for _, i := range invitations {
			peopleIDs = append(peopleIDs, i.FromID, i.ToID)
			invites = append(invites, map[string]any{"id": i.ID, "from": i.FromID, "to": i.ToID, "status": i.Status})
		}
		result["invites"] = invites
		var bookings []Booking
		if err := tx.Where("owner_id = ? OR requester_id = ?", current.ID, current.ID).Order("created_at DESC, id").Find(&bookings).Error; err != nil {
			return err
		}
		for _, b := range bookings {
			peopleIDs = append(peopleIDs, b.OwnerID, b.RequesterID)
		}
		var people []User
		if err := tx.Where("id IN ?", peopleIDs).Order("created_at, id").Find(&people).Error; err != nil {
			return err
		}
		peopleDTO := []any{}
		for _, u := range people {
			peopleDTO = append(peopleDTO, s.personDTO(u))
		}
		result["people"] = peopleDTO
		var acts []struct {
			Activity
			RequesterName *string
		}
		if err := tx.Model(&Activity{}).
			Select("activities.*, requester.name AS requester_name").
			Joins("LEFT JOIN users AS requester ON requester.id = activities.requester_id").
			Where("(activities.owner_id IN ? OR activities.requester_id IN ?) AND activities.starts_at < ? AND activities.ends_at > ?", calendarIDs, calendarIDs, end.UTC(), start.UTC()).
			Find(&acts).Error; err != nil {
			return err
		}
		calendars := map[string][]any{}
		for _, user := range calendarIDs {
			calendars[user] = []any{}
		}
		for _, a := range acts {
			for _, user := range calendarIDs {
				if a.OwnerID == user || a.RequesterID == user {
					projection, err := s.activityDTO(tx, a.Activity, current.ID, user)
					if err != nil {
						return err
					}
					if projection["requester"] != nil && a.RequesterName != nil {
						projection["requesterName"] = *a.RequesterName
					}
					calendars[user] = append(calendars[user], projection)
				}
			}
		}
		result["calendars"] = calendars
		availability := []any{}
		for _, u := range people {
			allowed := u.ID == current.ID
			for _, friend := range friendIDs {
				if u.ID == friend {
					allowed = true
				}
			}
			if !allowed {
				continue
			}
			windows, err := loadWindows(tx, u, start.UTC(), end.UTC())
			if err != nil {
				return err
			}
			for _, w := range windows {
				availability = append(availability, map[string]any{"id": w.ID, "owner": w.OwnerID, "start": instant(w.StartsAt), "end": instant(w.EndsAt)})
			}
		}
		result["availability"] = availability
		bookingDTO := []any{}
		for _, b := range bookings {
			dto, err := s.bookingDTO(tx, b, current.ID)
			if err != nil {
				return err
			}
			bookingDTO = append(bookingDTO, dto)
		}
		result["bookings"] = bookingDTO
		var proposals []Proposal
		if err := tx.Where("from_id = ? OR to_id = ?", current.ID, current.ID).Order("created_at DESC, id").Find(&proposals).Error; err != nil {
			return err
		}
		proposalsDTO := []any{}
		for _, p := range proposals {
			proposalsDTO = append(proposalsDTO, proposalDTO(p))
		}
		result["proposals"] = proposalsDTO
		visibility := "private"
		if current.DefaultPublicName {
			visibility = "public-name"
		}
		var rules []AvailabilityRule
		if err := tx.Where("owner_id = ?", current.ID).Find(&rules).Error; err != nil {
			return err
		}
		defaults := HoursPreference{Start: "09:00", End: "21:00"}
		overrides := []any{}
		for _, r := range rules {
			if r.Day == "" {
				defaults.Enabled = !r.Closed
				if r.EndMinute > r.StartMinute {
					defaults.Start, defaults.End = clockMinute(r.StartMinute), clockMinute(r.EndMinute)
				}
				continue
			}
			mode := "custom"
			if r.Closed {
				mode = "closed"
			}
			overrides = append(overrides, map[string]any{"day": r.Day, "mode": mode, "start": clockMinute(r.StartMinute), "end": clockMinute(r.EndMinute)})
		}
		result["preferences"] = map[string]any{current.ID: map[string]any{"visibility": visibility, "defaultAvailability": defaults, "dateOverrides": overrides}}
		var notices []Notice
		if err := tx.Where(&Notice{ToID: current.ID}).Order("created_at DESC, id").Limit(200).Find(&notices).Error; err != nil {
			return err
		}
		noticesDTO := []any{}
		for _, n := range notices {
			var mail MailTask
			if err := tx.Select("id", "state").Where(&MailTask{ID: n.MailID}).Take(&mail).Error; err != nil {
				return err
			}
			email := mail.State
			if email == "sending" {
				email = "pending"
			}
			noticesDTO = append(noticesDTO, map[string]any{"id": n.ID, "to": n.ToID, "title": n.Title, "body": n.Body, "booking": n.BookingID, "read": n.ReadAt != nil, "email": email, "at": instant(n.CreatedAt)})
		}
		result["notifications"] = noticesDTO
		return nil
	}, &sql.TxOptions{ReadOnly: true})
	return result, err
}
func (s *Service) activityDTO(tx *gorm.DB, a Activity, viewer, calendarOwner string) (map[string]any, error) {
	displayID := a.ID
	if a.BookingID != nil {
		displayID = "activity-" + *a.BookingID
	}
	var grants []ActivityGrant
	if err := tx.Where(&ActivityGrant{ActivityID: a.ID}).Find(&grants).Error; err != nil {
		return nil, err
	}
	readable := a.OwnerID == viewer || a.RequesterID == viewer
	grantIDs := []string{}
	for _, g := range grants {
		grantIDs = append(grantIDs, g.UserID)
		if g.UserID == viewer {
			readable = true
		}
	}
	dto := map[string]any{"id": displayID, "owner": a.OwnerID, "start": instant(a.StartsAt), "end": instant(a.EndsAt), "publishName": a.PublishName, "readable": readable}
	if !readable {
		dto["id"] = a.ID
		dto["owner"] = calendarOwner
		if a.PublishName {
			dto["title"] = a.PublicName
		} else {
			dto["title"] = s.Text["busy"]
		}
		return dto, nil
	}
	dto["title"] = a.Title
	dto["place"] = a.Place
	dto["notes"] = a.Notes
	dto["publicName"] = a.PublicName
	if a.BookingID != nil {
		dto["bookingId"] = *a.BookingID
		dto["requester"] = a.RequesterID
		grantIDs = append(grantIDs, a.RequesterID)
	}
	if a.OwnerID == viewer {
		dto["detailUsers"] = grantIDs
	} else {
		dto["detailUsers"] = []string{}
	}
	return dto, nil
}
func (s *Service) bookingDTO(tx *gorm.DB, b Booking, viewer string) (map[string]any, error) {
	var versions []BookingVersion
	if err := tx.Where(&BookingVersion{BookingID: b.ID}).Order("number").Find(&versions).Error; err != nil {
		return nil, err
	}
	versionDTO := []any{}
	revision := uint(0)
	for _, v := range versions {
		revision = v.Number
		versionDTO = append(versionDTO, map[string]any{"id": v.ID, "number": v.Number, "start": instant(v.StartsAt), "end": instant(v.EndsAt), "title": v.Title, "by": v.ApprovedBy, "at": instant(v.CreatedAt), "previous": v.PreviousID})
	}
	dto := map[string]any{"id": b.ID, "owner": b.OwnerID, "requester": b.RequesterID, "title": b.Title, "place": b.Place, "notes": b.Notes, "start": instant(b.StartsAt), "end": instant(b.EndsAt), "status": b.Status, "reason": "", "revision": revision, "versions": versionDTO, "publishName": false, "publicName": "", "detailUsers": []string{b.RequesterID}}
	if b.Reason != "" {
		dto["reason"] = s.Text["reason_"+b.Reason]
	}
	var a Activity
	err := tx.Where("booking_id = ?", b.ID).Take(&a).Error
	if err == nil {
		dto["publishName"] = a.PublishName
		dto["publicName"] = a.PublicName
		var grants []ActivityGrant
		if err := tx.Where(&ActivityGrant{ActivityID: a.ID}).Find(&grants).Error; err != nil {
			return nil, err
		}
		ids := []string{b.RequesterID}
		if viewer == b.OwnerID {
			for _, g := range grants {
				ids = append(ids, g.UserID)
			}
		}
		dto["detailUsers"] = ids
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	return dto, nil
}
func (s *Service) BookingDetail(ctx context.Context, user, bookingID string) (map[string]any, error) {
	if strings.TrimSpace(bookingID) == "" {
		return nil, bad("invalid_request")
	}
	var b Booking
	var result map[string]any
	err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where(&Booking{ID: bookingID}).Take(&b).Error; err != nil {
			return notFound(err)
		}
		if !participant(b, user) {
			return denied()
		}
		var err error
		result, err = s.bookingDTO(tx, b, user)
		return err
	}, &sql.TxOptions{ReadOnly: true})
	return result, err
}
