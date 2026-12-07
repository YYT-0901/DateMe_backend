package service

import (
	"context"
	"crypto/hmac"
	"database/sql"
	"strings"
	"time"

	"gorm.io/gorm"
)

type AgentProfile struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Alias    string `json:"alias,omitempty"`
	Timezone string `json:"timezone"`
}

func (s *Service) AgentProfile(ctx context.Context, user string) (AgentProfile, error) {
	var u User
	err := s.DB.WithContext(ctx).Select("id", "name", "timezone").Take(&u, &User{ID: user}).Error
	return AgentProfile{ID: u.ID, Name: u.Name, Timezone: u.Timezone}, notFound(err)
}

type AgentWindow struct {
	Start string `json:"start"`
	End   string `json:"end"`
}

type AgentCalendar struct {
	UserID       string           `json:"user_id"`
	Timezone     string           `json:"timezone"`
	From         string           `json:"from"`
	To           string           `json:"to"`
	Activities   []map[string]any `json:"activities"`
	Availability []AgentWindow    `json:"availability"`
}

func (s *Service) AgentCalendar(ctx context.Context, viewer, owner string, from, to time.Time) (AgentCalendar, error) {
	if from.Year() < 1000 || !to.After(from) || to.Sub(from) > 31*24*time.Hour {
		return AgentCalendar{}, bad("invalid_time_range")
	}
	result := AgentCalendar{UserID: owner, From: instant(from), To: instant(to),
		Activities: []map[string]any{}, Availability: []AgentWindow{}}
	err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if viewer != owner {
			ok, err := isFriend(tx, viewer, owner)
			if err != nil {
				return err
			}
			if !ok {
				return missing()
			}
		}
		var u User
		if err := tx.Take(&u, &User{ID: owner}).Error; err != nil {
			return notFound(err)
		}
		result.Timezone = u.Timezone
		var activities []Activity
		if err := tx.Where("(owner_id = ? OR requester_id = ?) AND starts_at < ? AND ends_at > ?", owner, owner, to.UTC(), from.UTC()).
			Order("starts_at, id").Find(&activities).Error; err != nil {
			return err
		}
		for _, a := range activities {
			dto, err := s.activityDTO(tx, a, viewer, owner)
			if err != nil {
				return err
			}
			if dto["readable"] == false {
				dto = map[string]any{"readable": false, "start": dto["start"], "end": dto["end"]}
				if a.PublishName {
					dto["title"] = a.PublicName
				}
			}
			result.Activities = append(result.Activities, dto)
		}
		windows, err := loadWindows(tx, u, from.UTC(), to.UTC())
		if err != nil {
			return err
		}
		for _, w := range windows {
			result.Availability = append(result.Availability, AgentWindow{instant(w.StartsAt), instant(w.EndsAt)})
		}
		return nil
	}, &sql.TxOptions{ReadOnly: true})
	return result, err
}

type AgentPageOptions struct {
	After     string
	Limit     int
	Status    Status
	Direction string
}

type AgentPage struct {
	Items      []any  `json:"items"`
	NextCursor string `json:"next_cursor,omitempty"`
}

func agentPage[T any](db *gorm.DB, options AgentPageOptions, project func(T) (string, any)) (AgentPage, error) {
	var rows []T
	if options.After != "" {
		db = db.Where("id > ?", options.After)
	}
	err := db.Order("id").Limit(options.Limit + 1).Find(&rows).Error
	page := AgentPage{Items: []any{}}
	var last string
	for i, row := range rows {
		if i == options.Limit {
			page.NextCursor = last
			break
		}
		var item any
		last, item = project(row)
		page.Items = append(page.Items, item)
	}
	return page, err
}

func (s *Service) AgentFriends(ctx context.Context, user string, options AgentPageOptions) (AgentPage, error) {
	db := s.DB.WithContext(ctx)
	friendIDs, aliases, err := friendAliases(db, user)
	if err != nil {
		return AgentPage{}, err
	}
	if len(friendIDs) == 0 {
		return AgentPage{Items: []any{}}, nil
	}
	query := db.Model(&User{}).Select("id", "name", "timezone").Where("id IN ?", friendIDs)
	return agentPage(query, options, func(u User) (string, any) {
		return u.ID, AgentProfile{ID: u.ID, Name: u.Name, Alias: aliases[u.ID], Timezone: u.Timezone}
	})
}

func (s *Service) AgentBookings(ctx context.Context, user string, options AgentPageOptions) (AgentPage, error) {
	query := s.DB.WithContext(ctx).Model(&Booking{})
	switch options.Direction {
	case "incoming":
		query = query.Where("owner_id = ?", user)
	case "outgoing":
		query = query.Where("requester_id = ?", user)
	case "":
		query = query.Where("(owner_id = ? OR requester_id = ?)", user, user)
	default:
		return AgentPage{}, bad("invalid_direction")
	}
	switch options.Status {
	case Pending, Confirmed, Rejected, Withdrawn, Expired, Cancelled:
		query = query.Where("status = ?", options.Status)
	case "":
	default:
		return AgentPage{}, bad("invalid_status")
	}
	return agentPage(query, options, func(b Booking) (string, any) {
		return b.ID, map[string]any{"id": b.ID, "owner": b.OwnerID, "requester": b.RequesterID,
			"title": b.Title, "start": instant(b.StartsAt), "end": instant(b.EndsAt), "status": b.Status}
	})
}

func (s *Service) AgentBooking(ctx context.Context, user, id string) (map[string]any, error) {
	var result map[string]any
	err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var b Booking
		if err := tx.Where("id = ? AND (owner_id = ? OR requester_id = ?)", id, user, user).Take(&b).Error; err != nil {
			return notFound(err)
		}
		var err error
		result, err = s.bookingDTO(tx, b, user)
		return err
	}, &sql.TxOptions{ReadOnly: true})
	return result, err
}

func proposalDTO(p Proposal) map[string]any {
	dto := map[string]any{"id": p.ID, "booking": p.BookingID, "kind": p.Kind, "from": p.FromID,
		"to": p.ToID, "status": p.Status, "base": p.Base, "reason": p.Reason}
	if p.StartsAt != nil {
		dto["start"] = instant(*p.StartsAt)
	}
	if p.EndsAt != nil {
		dto["end"] = instant(*p.EndsAt)
	}
	return dto
}

func (s *Service) AgentProposals(ctx context.Context, user string, options AgentPageOptions) (AgentPage, error) {
	query := s.DB.WithContext(ctx).Model(&Proposal{}).Where("(from_id = ? OR to_id = ?)", user, user)
	return agentPage(query, options, func(p Proposal) (string, any) { return p.ID, proposalDTO(p) })
}

func (s *Service) AgentNotices(ctx context.Context, user string, options AgentPageOptions) (AgentPage, error) {
	query := s.DB.WithContext(ctx).Model(&Notice{}).Where("to_id = ?", user)
	return agentPage(query, options, func(n Notice) (string, any) {
		return n.ID, map[string]any{"id": n.ID, "title": n.Title, "body": n.Body, "booking": n.BookingID,
			"read": n.ReadAt != nil, "at": instant(n.CreatedAt)}
	})
}

func (s *Service) AgentCursor(user, query, value string) string {
	return value + "." + s.tokenVerifier("cursor\x00"+user+"\x00"+query+"\x00"+value)
}

func (s *Service) ParseAgentCursor(user, query, cursor string) (string, error) {
	id, signature, ok := strings.Cut(cursor, ".")
	if !ok || !validHex(id, 32) || !validHex(signature, 64) ||
		!hmac.Equal([]byte(cursor), []byte(s.AgentCursor(user, query, id))) {
		return "", bad("invalid_cursor")
	}
	return id, nil
}
