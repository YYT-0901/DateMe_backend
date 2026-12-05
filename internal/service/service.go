package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/mail"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"dateme/internal/config"
	"dateme/web"
	driver "github.com/go-sql-driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Error struct {
	Code   string
	Status int
}

func (e *Error) Error() string { return e.Code }
func bad(code string) error    { return &Error{code, 400} }
func denied() error            { return &Error{"forbidden", 403} }
func fmtType(err error) string { return fmt.Sprintf("%T", err) }
func missing() error           { return &Error{"not_found", 404} }
func stateChanged() error      { return &Error{"state_changed", 409} }

type Command struct {
	ID                  string           `json:"id"`
	Name                string           `json:"name"`
	Email               string           `json:"email"`
	Password            string           `json:"password"`
	Purpose             string           `json:"purpose"`
	Challenge           string           `json:"challenge"`
	Code                string           `json:"code"`
	Owner               string           `json:"owner"`
	Booking             string           `json:"booking"`
	Kind                string           `json:"kind"`
	Accept              bool             `json:"accept"`
	Start               string           `json:"start"`
	End                 string           `json:"end"`
	Title               string           `json:"title"`
	Place               string           `json:"place"`
	Notes               string           `json:"notes"`
	PublicName          string           `json:"publicName"`
	PublishName         bool             `json:"publishName"`
	DetailUsers         []string         `json:"detailUsers"`
	Reason              string           `json:"reason"`
	Timezone            string           `json:"timezone"`
	Visibility          string           `json:"visibility"`
	ClientKey           string           `json:"clientKey"`
	All                 bool             `json:"all"`
	Day                 string           `json:"day"`
	Mode                string           `json:"mode"`
	DefaultAvailability *HoursPreference `json:"defaultAvailability"`
	createdID           *string
}

func (c Command) setCreatedID(id string) {
	if c.createdID != nil {
		*c.createdID = id
	}
}

type Service struct {
	assistantHTTP *http.Client
	oidc          oidcAuthenticator
	DB            *gorm.DB
	Config        config.Config
	Text          map[string]string
	Catalogs      map[string]map[string]string
	Now           func() time.Time
	passwordSlots chan struct{}
}

func New(db *gorm.DB, c config.Config, text map[string]string) *Service {
	catalogs := map[string]map[string]string{DefaultLanguage: text}
	if embedded, err := web.Catalogs(); err == nil {
		if en, ok := embedded[EnglishLanguage]; ok {
			catalogs[EnglishLanguage] = en
		}
	}
	s := &Service{DB: db, Config: c, Text: text, Catalogs: catalogs, Now: func() time.Time { return time.Now().UTC() }, passwordSlots: make(chan struct{}, 2),
		assistantHTTP: &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	if c.OIDCEnabled() {
		s.oidc = newRemoteOIDC(c)
	}
	return s
}

// InnoDB can deadlock on foreign-key checks when conflict expiry notifies a
// third participant. Retry the entire rolled-back transaction, never one query.
func (s *Service) transaction(ctx context.Context, fn func(*gorm.DB) error) error {
	if tx, ok := ctx.Value(agentTxKey{}).(*gorm.DB); ok {
		return fn(tx.Session(&gorm.Session{NewDB: true, Context: ctx}))
	}
	return s.runTransaction(ctx, fn, nil)
}

func (s *Service) runTransaction(ctx context.Context, fn func(*gorm.DB) error, options *sql.TxOptions) error {
	for attempt := 0; ; attempt++ {
		err := s.DB.WithContext(ctx).Transaction(fn, options)
		var mysqlError *driver.MySQLError
		if !errors.As(err, &mysqlError) || mysqlError.Number != 1213 || attempt >= 3 {
			return err
		}
		timer := time.NewTimer(time.Duration(attempt+1) * 10 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}

func (s *Service) businessDB(ctx context.Context) *gorm.DB {
	if tx, ok := ctx.Value(agentTxKey{}).(*gorm.DB); ok {
		return tx.Session(&gorm.Session{NewDB: true})
	}
	return s.DB.WithContext(ctx)
}
func randomToken(bytes int) string {
	b := make([]byte, bytes)
	if _, err := rand.Read(b); err != nil {
		panic("secure random source unavailable")
	}
	return hex.EncodeToString(b)
}
func id() string             { return randomToken(16) }
func digest(v string) string { h := sha256.Sum256([]byte(v)); return hex.EncodeToString(h[:]) }
func normalizeEmail(v string) (string, error) {
	v = strings.ToLower(strings.TrimSpace(v))
	a, err := mail.ParseAddress(v)
	if err != nil || a.Address != v || len(v) > 254 || strings.ContainsAny(v, "\r\n") {
		return "", bad("invalid_email")
	}
	return v, nil
}
func validText(c Command) error {
	if strings.TrimSpace(c.Title) == "" || utf8.RuneCountInString(c.Title) > 200 || utf8.RuneCountInString(c.Place) > 500 || utf8.RuneCountInString(c.Notes) > 4000 || utf8.RuneCountInString(c.PublicName) > 200 {
		return bad("invalid_text")
	}
	return nil
}
func parseRange(c Command, now time.Time, hours bool) (time.Time, time.Time, error) {
	a, e1 := time.Parse(time.RFC3339, c.Start)
	b, e2 := time.Parse(time.RFC3339, c.End)
	if e1 != nil || e2 != nil || a.Year() < 1000 || b.Year() < 1000 || !a.After(now) || !b.After(a) {
		return a, b, bad("invalid_time")
	}
	if hours && ((b.Unix()-a.Unix())%3600 != 0 || a.Nanosecond() != b.Nanosecond()) {
		return a, b, bad("whole_hours_required")
	}
	return a.UTC(), b.UTC(), nil
}
func canonical(a, b string) (string, string) {
	if a > b {
		return b, a
	}
	return a, b
}
func lockUsers(tx *gorm.DB, ids ...string) error {
	sort.Strings(ids)
	last := ""
	for _, u := range ids {
		if u == last {
			continue
		}
		last = u
		var row User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where(&User{ID: u}).Take(&row).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return missing()
			}
			return err
		}
	}
	return nil
}
func isFriend(tx *gorm.DB, a, b string) (bool, error) {
	a, b = canonical(a, b)
	var n int64
	err := tx.Model(&Friendship{}).Where(&Friendship{UserA: a, UserB: b}).Count(&n).Error
	return n > 0, err
}
func requireFriend(tx *gorm.DB, a, b string) error {
	if a == b {
		return bad("cannot_invite_self")
	}
	ok, err := isFriend(tx, a, b)
	if err != nil {
		return err
	}
	if !ok {
		return bad("friendship_required")
	}
	return nil
}
func friends(tx *gorm.DB, user string) ([]string, error) {
	var pairs []Friendship
	if err := tx.Where("user_a = ? OR user_b = ?", user, user).Find(&pairs).Error; err != nil {
		return nil, err
	}
	ids := []string{}
	for _, p := range pairs {
		if p.UserA == user {
			ids = append(ids, p.UserB)
		} else {
			ids = append(ids, p.UserA)
		}
	}
	return ids, nil
}
func participant(b Booking, user string) bool { return b.OwnerID == user || b.RequesterID == user }
func notFound(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return missing()
	}
	return err
}
func (s *Service) Execute(ctx context.Context, user, action string, c Command) error {
	if user == "" {
		return &Error{"unauthenticated", 401}
	}
	switch action {
	case "bookings":
		if strings.HasPrefix(c.ClientKey, "agent:") {
			return bad("invalid_request")
		}
	case "friends/reply", "activities/update", "activities/delete", "activities/visibility", "bookings/reply", "bookings/withdraw", "proposals/reply", "notifications/retry":
		if c.ID == "" {
			return bad("invalid_request")
		}
	case "proposals":
		if c.Booking == "" {
			return bad("invalid_request")
		}
	case "notifications/read":
		if !c.All && c.ID == "" {
			return bad("invalid_request")
		}
	}
	if err := s.rateLimit(ctx, "action:"+user, 180, time.Minute, 0); err != nil {
		return err
	}
	return s.execute(ctx, user, action, c)
}

func (s *Service) execute(ctx context.Context, user, action string, c Command) error {
	switch action {
	case "friends/invite":
		return s.invite(ctx, user, c)
	case "friends/reply":
		return s.replyInvite(ctx, user, c)
	case "activities":
		return s.createActivity(ctx, user, c)
	case "activities/update":
		return s.updateActivity(ctx, user, c)
	case "activities/delete":
		return s.deleteActivity(ctx, user, c.ID)
	case "activities/visibility":
		return s.visibility(ctx, user, c)
	case "availability":
		if c.Mode != "" {
			return s.setDateAvailability(ctx, user, c)
		}
		return s.addAvailability(ctx, user, c)
	case "bookings":
		return s.createBooking(ctx, user, c)
	case "bookings/reply":
		return s.replyBooking(ctx, user, c)
	case "bookings/withdraw":
		return s.withdraw(ctx, user, c)
	case "proposals":
		return s.createProposal(ctx, user, c)
	case "proposals/reply":
		return s.replyProposal(ctx, user, c)
	case "preferences":
		if _, err := time.LoadLocation(c.Timezone); err != nil {
			return bad("invalid_timezone")
		}
		if c.Visibility != "private" && c.Visibility != "public-name" {
			return bad("invalid_visibility")
		}
		return s.savePreferences(ctx, user, c)
	case "notifications/read":
		q := s.businessDB(ctx).Model(&Notice{}).Where(&Notice{ToID: user})
		if !c.All {
			q = q.Where(&Notice{ID: c.ID})
		}
		now := s.Now()
		return q.Update("read_at", now).Error
	case "notifications/retry":
		return s.retryMail(ctx, user, c.ID)
	default:
		return missing()
	}
}
