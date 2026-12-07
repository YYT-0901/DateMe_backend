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

func weekRange(now time.Time, timezone, week string) (time.Time, time.Time, error) {
	loc, err := time.LoadLocation(timezone)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	var start time.Time
	if week == "" {
		local := now.In(loc)
		start = time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, loc)
		start = start.AddDate(0, 0, -(int(start.Weekday())+6)%7)
	} else {
		start, err = time.ParseInLocation("2006-01-02", week, loc)
		if err != nil || start.Year() < 1000 {
			return time.Time{}, time.Time{}, bad("invalid_time")
		}
	}
	return start, start.AddDate(0, 0, 7), nil
}

func monthRange(now time.Time, timezone, month string) (time.Time, time.Time, error) {
	loc, err := time.LoadLocation(timezone)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	var start time.Time
	if month == "" {
		local := now.In(loc)
		start = time.Date(local.Year(), local.Month(), 1, 0, 0, 0, 0, loc)
	} else {
		start, err = time.ParseInLocation("2006-01", month, loc)
		if err != nil || start.Year() < 1000 {
			return time.Time{}, time.Time{}, bad("invalid_time")
		}
	}
	return start, start.AddDate(0, 1, 0), nil
}

func (s *Service) preferencesDTO(tx *gorm.DB, current User) (map[string]any, error) {
	visibility := "private"
	if current.DefaultPublicName {
		visibility = "public-name"
	}
	var rules []AvailabilityRule
	if err := tx.Where("owner_id = ?", current.ID).Find(&rules).Error; err != nil {
		return nil, err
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
	return map[string]any{
		"visibility":          visibility,
		"defaultAvailability": defaults,
		"dateOverrides":       overrides,
		"notifications": NotificationPreferences{
			System: current.SystemNotifications,
			Email:  current.EmailNotifications,
		},
	}, nil
}

// Home returns only the stable application shell and navigation counters. Page
// records are deliberately loaded by their own endpoints.
func (s *Service) Home(ctx context.Context, session Session) (map[string]any, error) {
	result := map[string]any{"csrf": session.CSRF, "now": instant(s.Now()), "members": []any{}}
	err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var current User
		if err := tx.Where(&User{ID: session.UserID}).Take(&current).Error; err != nil {
			return err
		}
		result["viewer"] = map[string]any{
			"id":                  current.ID,
			"name":                current.Name,
			"timezone":            current.Timezone,
			"systemNotifications": current.SystemNotifications,
			"emailNotifications":  current.EmailNotifications,
		}
		friendIDs, aliases, err := friendAliases(tx, current.ID)
		if err != nil {
			return err
		}
		memberIDs := append([]string{current.ID}, friendIDs...)
		var members []User
		if err := tx.Select("id", "name").Where("id IN ?", memberIDs).Order("created_at, id").Find(&members).Error; err != nil {
			return err
		}
		memberDTO := make([]any, 0, len(members))
		for _, member := range members {
			item := map[string]any{"id": member.ID, "name": member.Name}
			if member.ID != current.ID {
				item["alias"] = aliases[member.ID]
			}
			memberDTO = append(memberDTO, item)
		}
		result["members"] = memberDTO

		var pendingBookings, pendingProposals, pendingInvitations, unreadMessages int64
		if err := tx.Model(&Booking{}).Where("owner_id = ? AND status = ?", current.ID, Pending).Count(&pendingBookings).Error; err != nil {
			return err
		}
		if err := tx.Model(&Proposal{}).Where("to_id = ? AND status = ?", current.ID, Pending).Count(&pendingProposals).Error; err != nil {
			return err
		}
		if err := tx.Model(&Invitation{}).Where("to_id = ? AND status = ?", current.ID, Pending).Count(&pendingInvitations).Error; err != nil {
			return err
		}
		if err := tx.Model(&Notice{}).Where("to_id = ? AND read_at IS NULL", current.ID).Count(&unreadMessages).Error; err != nil {
			return err
		}
		result["counts"] = map[string]int64{
			"pendingBookings":    pendingBookings + pendingProposals,
			"pendingInvitations": pendingInvitations,
			"unreadMessages":     unreadMessages,
		}
		return nil
	}, &sql.TxOptions{ReadOnly: true})
	return result, err
}

// Calendar returns one member's week. Access to a friend's calendar is checked
// before any activities or availability are read.
func (s *Service) Calendar(ctx context.Context, viewer, owner, week string) (map[string]any, error) {
	return s.calendarForRange(ctx, viewer, owner, "week", "2006-01-02", func(now time.Time, timezone string) (time.Time, time.Time, error) {
		return weekRange(now, timezone, week)
	})
}

// CalendarMonth returns one member's full calendar month (YYYY-MM). Access to a
// friend's calendar is checked before any activities or availability are read.
func (s *Service) CalendarMonth(ctx context.Context, viewer, owner, month string) (map[string]any, error) {
	return s.calendarForRange(ctx, viewer, owner, "month", "2006-01", func(now time.Time, timezone string) (time.Time, time.Time, error) {
		return monthRange(now, timezone, month)
	})
}

func (s *Service) calendarForRange(
	ctx context.Context,
	viewer, owner, periodKey, periodFormat string,
	resolveRange func(now time.Time, timezone string) (time.Time, time.Time, error),
) (map[string]any, error) {
	result := map[string]any{"owner": owner, "activities": []any{}, "availability": []any{}}
	err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if viewer != owner {
			allowed, err := isFriend(tx, viewer, owner)
			if err != nil {
				return err
			}
			if !allowed {
				return missing()
			}
		}
		var current, target User
		if err := tx.Where(&User{ID: viewer}).Take(&current).Error; err != nil {
			return err
		}
		if err := tx.Where(&User{ID: owner}).Take(&target).Error; err != nil {
			return notFound(err)
		}
		start, end, err := resolveRange(s.Now(), current.Timezone)
		if err != nil {
			return err
		}
		result[periodKey] = start.Format(periodFormat)

		var activities []struct {
			Activity
			RequesterName *string
		}
		if err := tx.Model(&Activity{}).
			Select("activities.*, requester.name AS requester_name").
			Joins("LEFT JOIN users AS requester ON requester.id = activities.requester_id").
			Where("(activities.owner_id = ? OR activities.requester_id = ?) AND activities.starts_at < ? AND activities.ends_at > ?", owner, owner, end.UTC(), start.UTC()).
			Order("activities.starts_at, activities.id").Find(&activities).Error; err != nil {
			return err
		}
		activityDTOs := make([]any, 0, len(activities))
		for _, activity := range activities {
			projection, err := s.activityDTO(tx, activity.Activity, viewer, owner)
			if err != nil {
				return err
			}
			if projection["requester"] != nil && activity.RequesterName != nil {
				projection["requesterName"] = *activity.RequesterName
			}
			activityDTOs = append(activityDTOs, projection)
		}
		result["activities"] = activityDTOs

		windows, err := loadWindows(tx, target, start.UTC(), end.UTC())
		if err != nil {
			return err
		}
		availability := make([]any, 0, len(windows))
		for _, window := range windows {
			availability = append(availability, map[string]any{"id": window.ID, "start": instant(window.StartsAt), "end": instant(window.EndsAt)})
		}
		result["availability"] = availability

		if viewer == owner {
			preferences, err := s.preferencesDTO(tx, current)
			if err != nil {
				return err
			}
			result["preferences"] = preferences
			var next Booking
			err = tx.Where("(owner_id = ? OR requester_id = ?) AND status = ? AND starts_at > ?", viewer, viewer, Confirmed, s.Now()).
				Order("starts_at, id").Take(&next).Error
			if err == nil {
				revisions, err := bookingRevisions(tx, []string{next.ID})
				if err != nil {
					return err
				}
				result["nextBooking"] = s.bookingSummary(next, revisions[next.ID])
			} else if !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
		}
		return nil
	}, &sql.TxOptions{ReadOnly: true})
	return result, err
}

func (s *Service) bookingSummary(b Booking, revision uint) map[string]any {
	reason := ""
	if b.Reason != "" {
		reason = s.Text["reason_"+b.Reason]
	}
	return map[string]any{"id": b.ID, "owner": b.OwnerID, "requester": b.RequesterID, "title": b.Title,
		"place": b.Place, "start": instant(b.StartsAt), "end": instant(b.EndsAt), "status": b.Status,
		"reason": reason, "revision": revision}
}

func bookingRevisions(tx *gorm.DB, bookingIDs []string) (map[string]uint, error) {
	result := map[string]uint{}
	if len(bookingIDs) == 0 {
		return result, nil
	}
	var rows []struct {
		BookingID string
		Revision  uint
	}
	err := tx.Model(&BookingVersion{}).Select("booking_id, MAX(number) AS revision").Where("booking_id IN ?", bookingIDs).Group("booking_id").Scan(&rows).Error
	for _, row := range rows {
		result[row.BookingID] = row.Revision
	}
	return result, err
}

func (s *Service) Bookings(ctx context.Context, user string) (map[string]any, error) {
	result := map[string]any{"bookings": []any{}, "proposals": []any{}}
	err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var bookings []Booking
		if err := tx.Where("owner_id = ? OR requester_id = ?", user, user).Order("created_at DESC, id").Find(&bookings).Error; err != nil {
			return err
		}
		ids := make([]string, 0, len(bookings))
		for _, booking := range bookings {
			ids = append(ids, booking.ID)
		}
		revisions, err := bookingRevisions(tx, ids)
		if err != nil {
			return err
		}
		bookingDTOs := make([]any, 0, len(bookings))
		for _, booking := range bookings {
			bookingDTOs = append(bookingDTOs, s.bookingSummary(booking, revisions[booking.ID]))
		}
		result["bookings"] = bookingDTOs

		var proposals []Proposal
		if err := tx.Where("from_id = ? OR to_id = ?", user, user).Order("created_at DESC, id").Find(&proposals).Error; err != nil {
			return err
		}
		proposalDTOs := make([]any, 0, len(proposals))
		for _, proposal := range proposals {
			proposalDTOs = append(proposalDTOs, proposalDTO(proposal))
		}
		result["proposals"] = proposalDTOs
		return nil
	}, &sql.TxOptions{ReadOnly: true})
	return result, err
}

func (s *Service) Friends(ctx context.Context, user string) (map[string]any, error) {
	result := map[string]any{"friends": []any{}, "people": []any{}, "invitations": []any{}}
	err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		friendIDs, aliases, err := friendAliases(tx, user)
		if err != nil {
			return err
		}
		var friendRows []User
		if len(friendIDs) > 0 {
			if err := tx.Where("id IN ?", friendIDs).Order("created_at, id").Find(&friendRows).Error; err != nil {
				return err
			}
		}
		friendDTOs := make([]any, 0, len(friendRows))
		for _, friend := range friendRows {
			dto := s.personDTO(friend)
			dto["alias"] = aliases[friend.ID]
			friendDTOs = append(friendDTOs, dto)
		}
		result["friends"] = friendDTOs

		var invitations []Invitation
		if err := tx.Where("from_id = ? OR to_id = ?", user, user).Order("created_at DESC, id").Find(&invitations).Error; err != nil {
			return err
		}
		personIDs := []string{}
		invitationDTOs := make([]any, 0, len(invitations))
		for _, invitation := range invitations {
			personIDs = append(personIDs, invitation.FromID, invitation.ToID)
			invitationDTOs = append(invitationDTOs, map[string]any{"id": invitation.ID, "from": invitation.FromID, "to": invitation.ToID, "status": invitation.Status})
		}
		result["invitations"] = invitationDTOs
		if len(personIDs) > 0 {
			var people []User
			if err := tx.Select("id", "name").Where("id IN ?", personIDs).Find(&people).Error; err != nil {
				return err
			}
			peopleDTOs := make([]any, 0, len(people))
			for _, person := range people {
				peopleDTOs = append(peopleDTOs, map[string]any{"id": person.ID, "name": person.Name})
			}
			result["people"] = peopleDTOs
		}
		return nil
	}, &sql.TxOptions{ReadOnly: true})
	return result, err
}

func (s *Service) Notifications(ctx context.Context, user string) ([]any, error) {
	var rows []struct {
		Notice
		Email *string
	}
	err := s.DB.WithContext(ctx).Model(&Notice{}).
		Select("notices.*, mail_tasks.state AS email").
		Joins("LEFT JOIN mail_tasks ON mail_tasks.id = notices.mail_id").
		Where("notices.to_id = ?", user).Order("notices.created_at DESC, notices.id").Limit(200).Find(&rows).Error
	result := make([]any, 0, len(rows))
	for _, row := range rows {
		email := "disabled"
		if row.Email != nil && *row.Email != "" {
			email = *row.Email
			if email == "sending" {
				email = "pending"
			}
		}
		result = append(result, map[string]any{"id": row.ID, "to": row.ToID, "title": row.Title, "body": row.Body, "booking": row.BookingID, "read": row.ReadAt != nil, "email": email, "at": instant(row.CreatedAt)})
	}
	return result, err
}

func (s *Service) Settings(ctx context.Context, user string) (map[string]any, error) {
	result := map[string]any{}
	err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var current User
		if err := tx.Where(&User{ID: user}).Take(&current).Error; err != nil {
			return err
		}
		preferences, err := s.preferencesDTO(tx, current)
		if err != nil {
			return err
		}
		result["person"] = s.personDTO(current)
		result["preferences"] = preferences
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
		if err != nil {
			return err
		}
		var proposal Proposal
		err = tx.Where("booking_id = ? AND status = ?", b.ID, Pending).Take(&proposal).Error
		if err == nil {
			result["proposal"] = proposalDTO(proposal)
			return nil
		}
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		return err
	}, &sql.TxOptions{ReadOnly: true})
	return result, err
}
