package service

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"dateme/internal/config"
	"dateme/internal/database"
	"dateme/migrations"
	"dateme/web"

	"gorm.io/gorm"
)

type fixture struct {
	s *Service
	u []User
	t *testing.T
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func wantCode(t *testing.T, err error, code string) {
	t.Helper()
	var got *Error
	if !errors.As(err, &got) || got.Code != code {
		t.Fatalf("wanted %s, got %v", code, err)
	}
}

func newFixture(t *testing.T, db *gorm.DB, c config.Config, catalog map[string]string) *fixture {
	t.Helper()
	s := New(db, c, catalog)
	now := time.Date(2030, 6, 1, 0, 0, 0, 0, time.UTC)
	s.Now = func() time.Time { return now }
	f := &fixture{s: s, t: t}
	for i := 0; i < 4; i++ {
		u := User{ID: id(), Name: "Integration fixture", Email: id() + "@example.test", PasswordHash: "test-not-a-login", Timezone: "Asia/Shanghai", CreatedAt: now}
		must(t, db.Create(&u).Error)
		f.u = append(f.u, u)
		must(t, db.Create(&Availability{ID: id(), OwnerID: u.ID, StartsAt: now.Add(time.Hour), EndsAt: now.Add(14 * 24 * time.Hour)}).Error)
	}
	for i := range f.u {
		for j := i + 1; j < len(f.u); j++ {
			a, b := canonical(f.u[i].ID, f.u[j].ID)
			must(t, db.Create(&Friendship{UserA: a, UserB: b, CreatedAt: now}).Error)
		}
	}
	t.Cleanup(func() {
		ids, emails := []string{}, []string{}
		for _, u := range f.u {
			ids = append(ids, u.ID)
			emails = append(emails, u.Email)
		}
		err := db.Transaction(func(tx *gorm.DB) error {
			bookings := tx.Model(&Booking{}).Select("id").Where("owner_id IN ?", ids)
			activities := tx.Model(&Activity{}).Select("id").Where("owner_id IN ?", ids)
			for _, q := range []*gorm.DB{
				tx.Where("to_id IN ?", ids).Delete(&Notice{}),
				tx.Where("booking_id IN (?)", bookings).Delete(&Proposal{}),
				tx.Where("activity_id IN (?)", activities).Delete(&ActivityGrant{}),
				tx.Where("owner_id IN ?", ids).Delete(&Activity{}),
			} {
				if q.Error != nil {
					return q.Error
				}
			}
			var versions []BookingVersion
			if err := tx.Where("booking_id IN (?)", bookings).Order("number DESC").Find(&versions).Error; err != nil {
				return err
			}
			for _, v := range versions {
				if err := tx.Delete(&v).Error; err != nil {
					return err
				}
			}
			for _, q := range []*gorm.DB{
				tx.Where("owner_id IN ?", ids).Delete(&Booking{}),
				tx.Where("from_id IN ? OR to_id IN ?", ids, ids).Delete(&Invitation{}),
				tx.Where("user_a IN ? OR user_b IN ?", ids, ids).Delete(&Friendship{}),
				tx.Where("owner_id IN ?", ids).Delete(&Availability{}),
				tx.Where("owner_id IN ?", ids).Delete(&AvailabilityRule{}),
				tx.Where("user_id IN ?", ids).Delete(&Session{}),
				tx.Where("owner_id IN ?", ids).Delete(&AccessTokenEvent{}),
				tx.Where("owner_id IN ?", ids).Delete(&AccessToken{}),
				tx.Where("owner_id IN ?", ids).Delete(&AgentWrite{}),
				tx.Where("user_id IN ?", ids).Delete(&OAuthIdentity{}),
				tx.Where("user_id IN ?", ids).Delete(&PushTask{}),
				tx.Where("user_id IN ?", ids).Delete(&PushDevice{}),
				tx.Where("to_email IN ?", emails).Delete(&MailTask{}),
				tx.Where("email IN ?", emails).Delete(&Verification{}),
				tx.Where("id IN ?", ids).Delete(&User{}),
			} {
				if q.Error != nil {
					return q.Error
				}
			}
			return nil
		})
		if err != nil {
			t.Errorf("fixture cleanup: %v", err)
		}
	})
	return f
}

func (f *fixture) command(owner int, at string) Command {
	a, err := time.Parse(time.RFC3339, "2030-06-03T"+at+":00+08:00")
	must(f.t, err)
	return Command{Owner: f.u[owner].ID, Title: "Fixture meeting", Place: "Private room", Notes: "Private notes", Start: instant(a), End: instant(a.Add(time.Hour)), ClientKey: id()}
}
func (f *fixture) book(requester, owner int, at string) Booking {
	f.t.Helper()
	c := f.command(owner, at)
	must(f.t, f.s.createBooking(context.Background(), f.u[requester].ID, c))
	var b Booking
	must(f.t, f.s.DB.Where(&Booking{ClientKey: c.ClientKey, RequesterID: f.u[requester].ID}).Take(&b).Error)
	return b
}
func (f *fixture) reload(b Booking) Booking {
	f.t.Helper()
	var got Booking
	must(f.t, f.s.DB.Where(&Booking{ID: b.ID}).Take(&got).Error)
	return got
}

func TestApplicationMySQLIntegration(t *testing.T) {
	if os.Getenv("DATEME_MYSQL_TEST") != "1" {
		t.Skip("set DATEME_MYSQL_TEST=1 and MYSQL_* for an isolated *_test database")
	}
	c, err := config.Load(false)
	must(t, err)
	if !strings.HasSuffix(c.MySQLDatabase, "_test") {
		t.Fatal("dedicated *_test database required")
	}
	c.AppSecret = strings.Repeat("integration-public-fixture-key-", 2)
	c.SMTPHost, c.SMTPPort, c.SMTPTLS = "127.0.0.1", "1", "none"
	db, err := database.Open(context.Background(), c)
	must(t, err)
	pool, err := db.DB()
	must(t, err)
	defer pool.Close()
	must(t, migrations.Apply(context.Background(), db))
	must(t, migrations.Apply(context.Background(), db))
	catalog, err := web.Catalog()
	must(t, err)
	t.Run("agent idempotency rollback and concurrent booking decisions", func(t *testing.T) {
		testAgentTransactions(t, newFixture(t, db, c, catalog))
	})
	t.Run("calendar sprite confirmation privacy conflicts and booking approval", func(t *testing.T) {
		testAssistantTransactions(t, newFixture(t, db, c, catalog))
	})
	t.Run("agent token lifecycle and session-bound verification", func(t *testing.T) {
		testAgentTokens(t, newFixture(t, db, c, catalog))
	})
	t.Run("OIDC verified email linking browser binding and stable identity", func(t *testing.T) {
		f := newFixture(t, db, c, catalog)
		fixtureIP := id()
		issuer := "https://identity.example.test/" + id()
		var stateIDs []string
		var registrationIDs []string
		var handoffIDs []string
		googleSubject := id()
		googleIssuer := "https://accounts.google.com"
		t.Cleanup(func() {
			must(t, db.Where("id IN ?", stateIDs).Delete(&OAuthLogin{}).Error)
			must(t, db.Where("id IN ?", registrationIDs).Delete(&OAuthRegistration{}).Error)
			must(t, db.Where("id IN ?", handoffIDs).Delete(&OAuthHandoff{}).Error)
			keys := []string{
				digest("oauth-start-ip:" + fixtureIP), digest("oauth-callback-ip:" + fixtureIP),
				digest("oauth-exchange-ip:" + fixtureIP),
				digest("register-ip:" + fixtureIP), digest("login-ip:" + fixtureIP),
				digest("oauth-identity:" + digest(googleIssuer+"\x00"+googleSubject)),
			}
			for _, subject := range []string{"subject-1", "subject-2", "subject-new", "subject-app-new", "subject-competing", "subject-concurrent"} {
				keys = append(keys, digest("oauth-identity:"+digest(issuer+"\x00"+subject)))
			}
			for _, user := range f.u {
				keys = append(keys, digest("login-email:"+user.Email))
			}
			must(t, db.Where("id IN ?", keys).Delete(&AuthBucket{}).Error)
		})
		provider := &fakeOIDC{identity: oidcIdentity{
			Issuer: issuer, Subject: "subject-1",
			Email: f.u[0].Email, EmailVerified: true,
		}}
		f.s.oidc = provider

		begin := func(s *Service) (string, string) {
			location, browser, err := s.BeginOIDC(context.Background(), fixtureIP)
			must(t, err)
			state := strings.TrimPrefix(location, "https://identity.example.test/authorize?state=")
			if len(state) != 64 || len(browser) != 64 {
				t.Fatal("OIDC start did not issue bounded browser state")
			}
			stateIDs = append(stateIDs, digest(state))
			return state, browser
		}
		complete := func(state, browser string) Session {
			result, err := f.s.CompleteOIDC(context.Background(), state, browser, "fixture-code", "", fixtureIP)
			must(t, err)
			if result.SessionToken == "" || result.RegistrationToken != "" {
				t.Fatal("existing account did not receive a login session")
			}
			session, err := f.s.Authenticate(context.Background(), result.SessionToken)
			must(t, err)
			return session
		}

		state, browser := begin(f.s)
		if _, err := f.s.CompleteOIDC(context.Background(), state, randomToken(32), "fixture-code", "", fixtureIP); err == nil {
			t.Fatal("OIDC callback accepted a different browser")
		}
		if session := complete(state, browser); session.UserID != f.u[0].ID {
			t.Fatal("verified email did not link the existing account")
		}
		provider.identity.Email = f.u[1].Email
		state, browser = begin(f.s)
		if session := complete(state, browser); session.UserID != f.u[0].ID {
			t.Fatal("linked provider subject followed a changed email to another account")
		}

		provider.identity = oidcIdentity{
			Issuer: issuer, Subject: "subject-unverified",
			Email: f.u[2].Email, EmailVerified: false,
		}
		state, browser = begin(f.s)
		_, err := f.s.CompleteOIDC(context.Background(), state, browser, "fixture-code", "", fixtureIP)
		wantCode(t, err, "oauth_email_unverified")

		provider.identity = oidcIdentity{
			Issuer: googleIssuer, Subject: googleSubject, Email: f.u[2].Email, EmailVerified: true,
		}
		state, browser = begin(f.s)
		_, err = f.s.CompleteOIDC(context.Background(), state, browser, "fixture-code", "", fixtureIP)
		wantCode(t, err, "oauth_email_verification_required")

		t.Run("new verified email requires password before creating an account", func(t *testing.T) {
			ctx := context.Background()
			newEmail := id() + "@example.test"
			provider.identity = oidcIdentity{
				Issuer: issuer, Subject: "subject-new", Email: newEmail, EmailVerified: true,
			}
			pending := func() string {
				state, browser := begin(f.s)
				result, err := f.s.CompleteOIDC(ctx, state, browser, "fixture-code", "", fixtureIP)
				must(t, err)
				if result.RegistrationToken == "" || result.SessionToken != "" {
					t.Fatal("new email did not receive a registration-only credential")
				}
				registrationIDs = append(registrationIDs, f.s.oidcRegistrationID(result.RegistrationToken))
				return result.RegistrationToken
			}
			ticket := pending()
			expired := pending()
			must(t, db.Model(&OAuthRegistration{ID: f.s.oidcRegistrationID(expired)}).
				Update("expires_at", f.s.Now()).Error)
			_, err := f.s.RegisterOIDC(ctx, expired, "Fixture", "valid6", fixtureIP)
			wantCode(t, err, "oauth_registration_expired")

			provider.identity.Subject = "subject-competing"
			competing := pending()
			var users int64
			must(t, db.Model(&User{}).Where(&User{Email: newEmail}).Count(&users).Error)
			if users != 0 {
				t.Fatal("provider callback created an account before password setup")
			}
			email, err := f.s.OIDCRegistrationEmail(ctx, ticket)
			must(t, err)
			if email != newEmail {
				t.Fatal("completion lost the verified email")
			}
			_, err = f.s.RegisterOIDC(ctx, randomToken(32), "Fixture", "valid6", fixtureIP)
			wantCode(t, err, "oauth_registration_expired")
			_, err = f.s.RegisterOIDC(ctx, ticket, "Fixture", "short", fixtureIP)
			wantCode(t, err, "invalid_password")
			token, err := f.s.RegisterOIDC(ctx, ticket, "Fixture", "valid6", fixtureIP)
			must(t, err)
			var newUser User
			must(t, db.Where(&User{Email: newEmail}).Take(&newUser).Error)
			f.u = append(f.u, newUser)
			session, err := f.s.Authenticate(ctx, token)
			must(t, err)
			passwordToken, err := f.s.LoginPassword(ctx, Command{Email: newEmail, Password: "valid6"}, fixtureIP)
			must(t, err)
			passwordSession, err := f.s.Authenticate(ctx, passwordToken)
			must(t, err)
			var hours AvailabilityRule
			must(t, db.Where("owner_id = ? AND day = ?", newUser.ID, "").Take(&hours).Error)
			if session.UserID != newUser.ID || passwordSession.UserID != newUser.ID ||
				hours.StartMinute != 9*60 || hours.EndMinute != 21*60 {
				t.Fatal("registration did not create the expected account, credentials, and default availability")
			}
			_, err = f.s.RegisterOIDC(ctx, ticket, "Fixture", "valid6", fixtureIP)
			wantCode(t, err, "oauth_registration_expired")
			_, err = f.s.RegisterOIDC(ctx, competing, "Fixture", "valid6", fixtureIP)
			wantCode(t, err, "account_exists")
			provider.identity.Subject = "subject-new"
			state, browser := begin(f.s)
			if complete(state, browser).UserID != newUser.ID {
				t.Fatal("subsequent provider login did not use the registered account")
			}
		})

		t.Run("native app PKCE handoff for existing sign-in, new registration, and cancellation", func(t *testing.T) {
			ctx := context.Background()
			beginApp := func() (string, string, string) {
				verifier := randomToken(32)
				location, browser, err := f.s.BeginOIDCForClient(ctx, OAuthClientApp, digest(verifier), fixtureIP)
				must(t, err)
				state := strings.TrimPrefix(location, "https://identity.example.test/authorize?state=")
				stateIDs = append(stateIDs, digest(state))
				return state, browser, verifier
			}

			// 1. Existing user login via native handoff.
			provider.identity = oidcIdentity{
				Issuer: issuer, Subject: "subject-1", Email: f.u[0].Email, EmailVerified: true,
			}
			state, browser, verifier := beginApp()
			res, err := f.s.CompleteOIDC(ctx, state, browser, "fixture-code", "", fixtureIP)
			must(t, err)
			if !res.AppClient || res.HandoffTicket == "" || res.SessionToken != "" || res.RegistrationToken != "" {
				t.Fatalf("unexpected app OIDC callback result: %+v", res)
			}
			handoffIDs = append(handoffIDs, f.s.oidcHandoffID(res.HandoffTicket))
			// Wrong verifier is rejected without issuing a session.
			_, err = f.s.ExchangeOIDCHandoff(ctx, res.HandoffTicket, randomToken(32), fixtureIP)
			wantCode(t, err, "oauth_failed")
			// Matching verifier exchanges into a valid session and consumes the ticket.
			ex, err := f.s.ExchangeOIDCHandoff(ctx, res.HandoffTicket, verifier, fixtureIP)
			must(t, err)
			if ex.SessionToken == "" || ex.RegistrationToken != "" {
				t.Fatalf("expected session exchange result, got %+v", ex)
			}
			sess, err := f.s.Authenticate(ctx, ex.SessionToken)
			must(t, err)
			if sess.UserID != f.u[0].ID {
				t.Fatalf("handoff session resolved to wrong user %s", sess.UserID)
			}
			// Replay fails.
			_, err = f.s.ExchangeOIDCHandoff(ctx, res.HandoffTicket, verifier, fixtureIP)
			wantCode(t, err, "oauth_failed")

			// 2. New user registration via native handoff.
			appEmail := id() + "@example.test"
			provider.identity = oidcIdentity{
				Issuer: issuer, Subject: "subject-app-new", Email: appEmail, EmailVerified: true,
			}
			state, browser, verifier = beginApp()
			res, err = f.s.CompleteOIDC(ctx, state, browser, "fixture-code", "", fixtureIP)
			must(t, err)
			if !res.AppClient || res.HandoffTicket == "" {
				t.Fatalf("expected app registration handoff ticket, got %+v", res)
			}
			handoffIDs = append(handoffIDs, f.s.oidcHandoffID(res.HandoffTicket))
			ex, err = f.s.ExchangeOIDCHandoff(ctx, res.HandoffTicket, verifier, fixtureIP)
			must(t, err)
			if ex.RegistrationToken == "" || ex.SessionToken != "" || ex.Email != appEmail {
				t.Fatalf("expected registration exchange for %s, got %+v", appEmail, ex)
			}
			registrationIDs = append(registrationIDs, f.s.oidcRegistrationID(ex.RegistrationToken))
			regSession, err := f.s.RegisterOIDC(ctx, ex.RegistrationToken, "App User", "valid6", fixtureIP)
			must(t, err)
			var appUser User
			must(t, db.Where(&User{Email: appEmail}).Take(&appUser).Error)
			f.u = append(f.u, appUser)
			authed, err := f.s.Authenticate(ctx, regSession)
			must(t, err)
			if authed.UserID != appUser.ID {
				t.Fatal("app OIDC registration did not authenticate the created user")
			}

			// 3. Cancellation preserves AppClient so callback redirects back to the app.
			state, browser, _ = beginApp()
			cancelRes, err := f.s.CompleteOIDC(ctx, state, browser, "", "access_denied", fixtureIP)
			wantCode(t, err, "oauth_cancelled")
			if !cancelRes.AppClient {
				t.Fatal("cancelled app OIDC callback lost AppClient flag")
			}
		})

		provider.identity = oidcIdentity{
			Issuer: issuer, Subject: "subject-2",
			Email: f.u[0].Email, EmailVerified: true,
		}
		state, browser = begin(f.s)
		_, err = f.s.CompleteOIDC(context.Background(), state, browser, "fixture-code", "", fixtureIP)
		wantCode(t, err, "oauth_identity_conflict")

		state, browser = begin(f.s)
		_, err = f.s.CompleteOIDC(context.Background(), state, browser, "", "access_denied", fixtureIP)
		wantCode(t, err, "oauth_cancelled")
		_, err = f.s.CompleteOIDC(context.Background(), state, browser, "fixture-code", "", fixtureIP)
		wantCode(t, err, "oauth_failed")
		state, browser = begin(f.s)
		must(t, db.Model(&OAuthLogin{ID: digest(state)}).Update("expires_at", f.s.Now()).Error)
		_, err = f.s.CompleteOIDC(context.Background(), state, browser, "fixture-code", "", fixtureIP)
		wantCode(t, err, "oauth_failed")

		t.Run("concurrent first login uses one binding", func(t *testing.T) {
			identity := oidcIdentity{
				Issuer: issuer, Subject: "subject-concurrent", Email: f.u[2].Email, EmailVerified: true,
			}
			type result struct {
				session Session
				err     error
			}
			start, results := make(chan struct{}), make(chan result, 2)
			for range 2 {
				s := New(db, c, catalog)
				s.Now = f.s.Now
				s.oidc = &fakeOIDC{identity: identity}
				state, browser := begin(s)
				go func() {
					<-start
					ctx := context.Background()
					login, err := s.CompleteOIDC(ctx, state, browser, "fixture-code", "", fixtureIP)
					if err != nil {
						results <- result{err: err}
						return
					}
					session, err := s.Authenticate(ctx, login.SessionToken)
					results <- result{session: session, err: err}
				}()
			}
			close(start)
			for range 2 {
				got := <-results
				must(t, got.err)
				if got.session.UserID != f.u[2].ID {
					t.Fatal("concurrent first login used a different account")
				}
			}
		})
	})
	ctx := context.Background()
	t.Run("page resources are minimal and calendars are selected explicitly", func(t *testing.T) {
		f := newFixture(t, db, c, catalog)
		viewer, target := f.u[0].ID, f.u[1].ID
		home, err := f.s.Home(ctx, Session{UserID: viewer, CSRF: "fixture-csrf"})
		must(t, err)
		for _, key := range []string{"bookings", "proposals", "invitations", "notifications", "calendars", "availability", "preferences"} {
			if _, exists := home[key]; exists {
				t.Fatalf("home response contains page data %s", key)
			}
		}
		members := home["members"].([]any)
		if len(members) != len(f.u) {
			t.Fatalf("expected %d calendar members, got %d", len(f.u), len(members))
		}
		for _, value := range members {
			member := value.(map[string]any)
			wantKeys := 2
			if member["id"] != viewer {
				wantKeys = 3
				if _, hasAlias := member["alias"]; !hasAlias {
					t.Fatalf("friend home member missing alias: %#v", member)
				}
			}
			if len(member) != wantKeys || member["id"] == nil || member["name"] == nil {
				t.Fatalf("home member has unexpected fields: %#v", member)
			}
		}

		calendar, err := f.s.Calendar(ctx, viewer, target, "2030-06-03")
		must(t, err)
		if calendar["owner"] != target {
			t.Fatal("calendar returned the wrong selected member")
		}
		for _, key := range []string{"members", "bookings", "notifications", "preferences"} {
			if _, exists := calendar[key]; exists {
				t.Fatalf("friend calendar contains unrelated data %s", key)
			}
		}

		monthCalendar, err := f.s.CalendarMonth(ctx, viewer, target, "2030-06")
		must(t, err)
		if monthCalendar["owner"] != target || monthCalendar["month"] != "2030-06" {
			t.Fatalf("month calendar returned unexpected metadata: %#v", monthCalendar)
		}
		for _, key := range []string{"members", "bookings", "notifications", "preferences"} {
			if _, exists := monthCalendar[key]; exists {
				t.Fatalf("friend month calendar contains unrelated data %s", key)
			}
		}

		booking := f.book(0, 1, "09:30")
		page, err := f.s.Bookings(ctx, viewer)
		must(t, err)
		var summary map[string]any
		for _, value := range page["bookings"].([]any) {
			candidate := value.(map[string]any)
			if candidate["id"] == booking.ID {
				summary = candidate
			}
		}
		if summary == nil {
			t.Fatal("booking summary missing")
		}
		for _, key := range []string{"notes", "versions", "detailUsers", "publicName"} {
			if _, exists := summary[key]; exists {
				t.Fatalf("booking list contains detail field %s", key)
			}
		}

		a, b := canonical(viewer, target)
		must(t, db.Delete(&Friendship{UserA: a, UserB: b}).Error)
		_, err = f.s.Calendar(ctx, viewer, target, "2030-06-03")
		wantCode(t, err, "not_found")
	})

	t.Run("daily defaults date replacement closure and booking revalidation", func(t *testing.T) {
		f := newFixture(t, db, c, catalog)
		owner := f.u[1].ID
		must(t, db.Where("owner_id = ?", owner).Delete(&Availability{}).Error)
		cmd := f.command(1, "09:30")
		wantCode(t, f.s.createBooking(ctx, f.u[0].ID, cmd), "not_available")
		must(t, f.s.Execute(ctx, owner, "preferences", Command{Timezone: "Asia/Shanghai", Visibility: "private", DefaultAvailability: &HoursPreference{Enabled: true, Start: "09:00", End: "21:00"}}))
		must(t, f.s.createBooking(ctx, f.u[0].ID, cmd))
		must(t, f.s.Execute(ctx, owner, "preferences", Command{Timezone: "Asia/Shanghai", Visibility: "private", DefaultAvailability: &HoursPreference{Enabled: false, Start: "09:30", End: "21:30"}}))
		closedState, err := f.s.Calendar(ctx, owner, owner, "2030-06-03")
		must(t, err)
		closedHours := closedState["preferences"].(map[string]any)["defaultAvailability"].(HoursPreference)
		if closedHours.Enabled || closedHours.Start != "09:30" || closedHours.End != "21:30" {
			t.Fatalf("closed preference lost editable hours: %+v", closedHours)
		}
		wantCode(t, f.s.createBooking(ctx, f.u[2].ID, f.command(1, "14:30")), "not_available")
		must(t, f.s.Execute(ctx, owner, "availability", Command{Day: "2030-06-03", Mode: "custom", Start: "14:00", End: "16:00"}))
		must(t, f.s.createBooking(ctx, f.u[2].ID, f.command(1, "14:30")))
		must(t, f.s.Execute(ctx, owner, "preferences", Command{Timezone: "Asia/Shanghai", Visibility: "private", DefaultAvailability: &HoursPreference{Enabled: true, Start: "09:00", End: "21:00"}}))
		var booking Booking
		must(t, db.Where("client_key = ?", cmd.ClientKey).Take(&booking).Error)
		must(t, f.s.Execute(ctx, owner, "availability", Command{Day: "2030-06-03", Mode: "custom", Start: "14:00", End: "16:00"}))
		wantCode(t, f.s.replyBooking(ctx, owner, Command{ID: booking.ID, Accept: true}), "not_available")
		must(t, f.s.Execute(ctx, owner, "availability", Command{Day: "2030-06-03", Mode: "closed"}))
		wantCode(t, f.s.createBooking(ctx, f.u[0].ID, f.command(1, "14:30")), "not_available")
		must(t, f.s.Execute(ctx, owner, "availability", Command{Day: "2030-06-03", Mode: "inherit"}))
		must(t, f.s.replyBooking(ctx, owner, Command{ID: booking.ID, Accept: true}))
		must(t, f.s.Execute(ctx, owner, "availability", Command{Day: "2030-06-03", Mode: "closed"}))
		if f.reload(booking).Status != Confirmed {
			t.Fatal("closure changed existing booking")
		}
		state, err := f.s.Calendar(ctx, owner, owner, "2030-06-03")
		must(t, err)
		for _, v := range state["availability"].([]any) {
			w := v.(map[string]any)
			if strings.HasPrefix(w["start"].(string), "2030-06-03") {
				t.Fatal("closed day still open in calendar")
			}
		}
		// Restoring a date must remove its old interval without losing adjacent dates.
		start, err := time.Parse(time.RFC3339, "2030-06-02T09:00:00+08:00")
		must(t, err)
		end, err := time.Parse(time.RFC3339, "2030-06-05T21:00:00+08:00")
		must(t, err)
		must(t, db.Create(&Availability{ID: id(), OwnerID: owner, StartsAt: start.UTC(), EndsAt: end.UTC()}).Error)
		must(t, f.s.Execute(ctx, owner, "availability", Command{Day: "2030-06-03", Mode: "inherit"}))
		var retained []Availability
		must(t, db.Where("owner_id = ?", owner).Order("starts_at").Find(&retained).Error)
		if len(retained) != 2 || !retained[0].StartsAt.Equal(start) || !retained[1].EndsAt.Equal(end) {
			t.Fatal("date replacement damaged neighboring legacy hours")
		}
		windows, err := loadWindows(db, f.u[1], booking.StartsAt, booking.EndsAt)
		must(t, err)
		if len(windows) != 1 || windows[0].StartsAt.In(start.Location()).Hour() != 9 {
			t.Fatal("legacy date did not return to daily default")
		}
	})

	t.Run("cross-role concurrent confirmations serialize both calendars", func(t *testing.T) {
		f := newFixture(t, db, c, catalog)
		for _, at := range []string{"09:30", "11:30", "14:30", "16:30"} {
			a, b := f.book(0, 1, at), f.book(2, 0, at)
			start := make(chan struct{})
			results := make(chan error, 2)
			var wg sync.WaitGroup
			for _, row := range []Booking{a, b} {
				wg.Add(1)
				go func(row Booking) {
					defer wg.Done()
					<-start
					results <- f.s.replyBooking(ctx, row.OwnerID, Command{ID: row.ID, Accept: true})
				}(row)
			}
			close(start)
			wg.Wait()
			close(results)
			successes := 0
			for err := range results {
				if err == nil {
					successes++
				} else {
					wantCode(t, err, "state_changed")
				}
			}
			if successes != 1 {
				t.Fatalf("expected one confirmation, got %d", successes)
			}
			a, b = f.reload(a), f.reload(b)
			if !((a.Status == Confirmed && b.Status == Expired) || (b.Status == Confirmed && a.Status == Expired)) {
				t.Fatalf("unexpected states %s/%s", a.Status, b.Status)
			}
		}
	})

	t.Run("self activity edit and deletion", func(t *testing.T) {
		f := newFixture(t, db, c, catalog)
		owner, friend := f.u[1].ID, f.u[2].ID
		create := f.command(1, "09:30")
		create.PublishName, create.PublicName, create.DetailUsers = true, "Fixture public name", []string{friend}
		must(t, f.s.Execute(ctx, owner, "activities", create))
		var activity Activity
		must(t, db.Take(&activity, &Activity{OwnerID: owner}).Error)

		booking := f.book(1, 0, "11:30")
		must(t, f.s.replyBooking(ctx, booking.OwnerID, Command{ID: booking.ID, Accept: true}))
		var bookedActivity Activity
		must(t, db.Take(&bookedActivity, &Activity{BookingID: &booking.ID}).Error)

		edit := create
		edit.ID, edit.Title, edit.Place, edit.Notes = activity.ID, "Updated fixture activity", "", ""
		wantCode(t, f.s.Execute(ctx, friend, "activities/update", edit), "not_found")
		wantCode(t, f.s.Execute(ctx, friend, "activities/delete", edit), "not_found")
		edit.ID = bookedActivity.ID
		wantCode(t, f.s.Execute(ctx, booking.OwnerID, "activities/update", edit), "not_found")
		wantCode(t, f.s.Execute(ctx, booking.OwnerID, "activities/delete", edit), "not_found")

		edit.ID = activity.ID
		must(t, f.s.Execute(ctx, owner, "activities/update", edit))
		conflict := f.command(1, "11:30")
		conflict.ID = activity.ID
		wantCode(t, f.s.Execute(ctx, owner, "activities/update", conflict), "time_conflict")
		moved := f.command(1, "13:30")
		edit.Start, edit.End = moved.Start, moved.End
		must(t, f.s.Execute(ctx, owner, "activities/update", edit))
		var updated Activity
		must(t, db.Take(&updated, &Activity{ID: activity.ID}).Error)
		if updated.Title != edit.Title || updated.Place != "" || updated.Notes != "" ||
			instant(updated.StartsAt) != edit.Start || !updated.PublishName || updated.PublicName != create.PublicName {
			t.Fatal("edit did not update activity details and preserve publication")
		}
		var grant ActivityGrant
		must(t, db.Take(&grant, &ActivityGrant{ActivityID: activity.ID, UserID: friend}).Error)

		now := f.s.Now
		f.s.Now = func() time.Time { return updated.StartsAt }
		wantCode(t, f.s.Execute(ctx, owner, "activities/update", edit), "activity_started")
		wantCode(t, f.s.Execute(ctx, owner, "activities/delete", edit), "activity_started")
		f.s.Now = now

		must(t, f.s.Execute(ctx, owner, "activities/delete", edit))
		wantCode(t, f.s.Execute(ctx, owner, "activities/delete", edit), "not_found")
		var grants int64
		must(t, db.Model(&ActivityGrant{}).Where(&ActivityGrant{ActivityID: activity.ID}).Count(&grants).Error)
		busy, err := occupied(db, []string{owner}, updated.StartsAt, updated.EndsAt, "")
		must(t, err)
		if grants != 0 || busy || f.reload(booking).Status != Confirmed {
			t.Fatal("delete must remove grants, release occupancy and preserve the confirmed booking")
		}
	})

	t.Run("private projection and mandatory participant access", func(t *testing.T) {
		f := newFixture(t, db, c, catalog)
		requester, grantee := f.u[0], f.u[2]
		requester.Name = "Fixture requester"
		must(t, db.Model(&User{ID: requester.ID}).Update("name", requester.Name).Error)
		userA, userB := canonical(requester.ID, grantee.ID)
		must(t, db.Delete(&Friendship{UserA: userA, UserB: userB}).Error)
		b := f.book(0, 1, "09:30")
		must(t, f.s.replyBooking(ctx, b.OwnerID, Command{ID: b.ID, Accept: true}))
		must(t, f.s.visibility(ctx, b.OwnerID, Command{ID: "activity-" + b.ID, DetailUsers: []string{grantee.ID}}))
		calendar := func(viewer string) map[string]any {
			t.Helper()
			snapshot, err := f.s.Calendar(ctx, viewer, b.OwnerID, "2030-06-03")
			must(t, err)
			activities := snapshot["activities"].([]any)
			if len(activities) != 1 {
				t.Fatalf("expected one calendar activity, got %d", len(activities))
			}
			if _, exists := snapshot["people"]; exists {
				t.Fatal("calendar response contains unrelated people data")
			}
			return activities[0].(map[string]any)
		}
		for _, viewer := range []User{f.u[1], requester, grantee} {
			item := calendar(viewer.ID)
			if item["requesterName"] != requester.Name {
				t.Fatal("readable booking activity is missing the requester name")
			}
		}
		_, err := f.s.BookingDetail(ctx, grantee.ID, b.ID)
		wantCode(t, err, "forbidden")
		item := calendar(f.u[3].ID)
		if _, ok := item["requesterName"]; ok {
			t.Fatal("busy calendar projection contains the requester name")
		}
		var a Activity
		must(t, db.Where("booking_id = ?", b.ID).Take(&a).Error)
		hidden, err := f.s.activityDTO(db, a, f.u[3].ID, b.RequesterID)
		must(t, err)
		for _, key := range []string{"place", "notes", "requester", "bookingId", "detailUsers"} {
			if _, ok := hidden[key]; ok {
				t.Fatalf("private projection contains %s", key)
			}
		}
		if hidden["owner"] != b.RequesterID || hidden["id"] == "activity-"+b.ID {
			t.Fatal("busy projection revealed another participant")
		}
		dto, err := f.s.bookingDTO(db, b, b.RequesterID)
		must(t, err)
		if len(dto["detailUsers"].([]string)) != 1 {
			t.Fatal("requester can see unrelated ACL members")
		}
		must(t, f.s.visibility(ctx, b.OwnerID, Command{ID: "activity-" + b.ID, PublishName: true}))
		must(t, db.Where(&Activity{ID: a.ID}).Take(&a).Error)
		item = calendar(grantee.ID)
		if _, ok := item["requesterName"]; ok {
			t.Fatal("name-only projection contains the requester name after grant removal")
		}
		shared, err := f.s.activityDTO(db, a, b.RequesterID, b.RequesterID)
		must(t, err)
		if shared["notes"] != b.Notes {
			t.Fatal("requester lost mandatory detail access")
		}
		published, err := f.s.activityDTO(db, a, f.u[3].ID, b.OwnerID)
		must(t, err)
		if published["title"] != b.Title {
			t.Fatal("public name missing")
		}
		if _, ok := published["notes"]; ok {
			t.Fatal("name publication leaked details")
		}
		_, err = f.s.BookingDetail(ctx, f.u[3].ID, b.ID)
		wantCode(t, err, "forbidden")
	})

	t.Run("proposal persistence versions cancellation and idempotency", func(t *testing.T) {
		f := newFixture(t, db, c, catalog)
		enableEmail := true
		must(t, f.s.Execute(ctx, f.u[0].ID, "preferences/notifications", Command{EmailNotifications: &enableEmail}))
		must(t, f.s.Execute(ctx, f.u[1].ID, "preferences/notifications", Command{EmailNotifications: &enableEmail}))
		command := f.command(1, "09:30")
		must(t, f.s.createBooking(ctx, f.u[0].ID, command))
		var b Booking
		must(t, db.Where(&Booking{ClientKey: command.ClientKey, RequesterID: f.u[0].ID}).Take(&b).Error)
		must(t, f.s.replyBooking(ctx, b.OwnerID, Command{ID: b.ID, Accept: true}))
		change := f.command(1, "14:30")
		change.Booking = b.ID
		change.Kind = "change"
		must(t, f.s.createProposal(ctx, b.RequesterID, change))
		var p Proposal
		must(t, db.Where(&Proposal{BookingID: b.ID, Status: Pending}).Take(&p).Error)
		if !f.reload(b).StartsAt.Equal(b.StartsAt) {
			t.Fatal("unapproved proposal changed formal version")
		}
		wantCode(t, f.s.replyProposal(ctx, b.RequesterID, Command{ID: p.ID, Accept: true}), "forbidden")
		// A new service instance proves approval does not depend on process memory.
		restarted := New(db, c, catalog)
		restarted.Now = f.s.Now
		must(t, restarted.replyProposal(ctx, b.OwnerID, Command{ID: p.ID, Accept: true}))
		var versions []BookingVersion
		must(t, db.Where(&BookingVersion{BookingID: b.ID}).Order("number").Find(&versions).Error)
		if len(versions) != 2 || versions[1].PreviousID == nil || *versions[1].PreviousID != versions[0].ID || !versions[0].StartsAt.Equal(b.StartsAt) {
			t.Fatal("immutable linked version chain missing")
		}
		must(t, f.s.createBooking(ctx, b.RequesterID, command))
		command.Title = "Changed retry"
		wantCode(t, f.s.createBooking(ctx, b.RequesterID, command), "idempotency_conflict")
		must(t, f.s.createProposal(ctx, b.RequesterID, Command{Booking: b.ID, Kind: "cancel"}))
		p = Proposal{}
		must(t, db.Where(&Proposal{BookingID: b.ID, Status: Pending}).Take(&p).Error)
		if f.reload(b).Status != Confirmed {
			t.Fatal("pending cancellation freed time")
		}
		must(t, f.s.replyProposal(ctx, b.OwnerID, Command{ID: p.ID, Accept: true}))
		if f.reload(b).Status != Cancelled {
			t.Fatal("cancellation missing")
		}
		var count int64
		must(t, db.Model(&Activity{}).Where("booking_id = ?", b.ID).Count(&count).Error)
		if count != 0 {
			t.Fatal("cancelled booking still occupies time")
		}
		// Later status changes must never suppress earlier committed event emails.
		var mails []MailTask
		must(t, db.Where("ref_id = ? OR ref_id IN (?)", b.ID, db.Model(&Proposal{}).Select("id").Where(&Proposal{BookingID: b.ID})).Find(&mails).Error)
		if len(mails) != 12 {
			t.Fatalf("expected 6 events x 2 recipients, got %d", len(mails))
		}
		for _, m := range mails {
			current, err := f.s.taskCurrent(db, m)
			must(t, err)
			if !current {
				t.Fatal("historical event email was suppressed")
			}
		}
	})

	t.Run("transaction rolls back occupancy when notification persistence fails", func(t *testing.T) {
		f := newFixture(t, db, c, catalog)
		b := f.book(0, 1, "09:30")
		name := "integration:fail-notice"
		must(t, db.Callback().Create().Before("gorm:create").Register(name, func(tx *gorm.DB) {
			if tx.Statement.Table == "notices" {
				tx.AddError(errors.New("injected storage failure"))
			}
		}))
		err := f.s.replyBooking(ctx, b.OwnerID, Command{ID: b.ID, Accept: true})
		must(t, db.Callback().Create().Remove(name))
		if err == nil {
			t.Fatal("injected failure did not abort confirmation")
		}
		if f.reload(b).Status != Pending {
			t.Fatal("failed confirmation committed")
		}
		var count int64
		must(t, db.Model(&BookingVersion{}).Where(&BookingVersion{BookingID: b.ID}).Count(&count).Error)
		if count != 0 {
			t.Fatal("failed confirmation left a version")
		}
		must(t, f.s.replyBooking(ctx, b.OwnerID, Command{ID: b.ID, Accept: true}))
	})

	t.Run("start boundary expires requests and prevents cancellation", func(t *testing.T) {
		f := newFixture(t, db, c, catalog)
		pending := f.book(0, 1, "09:30")
		confirmed := f.book(2, 3, "09:30")
		must(t, f.s.replyBooking(ctx, confirmed.OwnerID, Command{ID: confirmed.ID, Accept: true}))
		must(t, f.s.createProposal(ctx, confirmed.RequesterID, Command{Booking: confirmed.ID, Kind: "cancel"}))
		f.s.Now = func() time.Time { return confirmed.StartsAt }
		wantCode(t, f.s.createProposal(ctx, confirmed.RequesterID, Command{Booking: confirmed.ID, Kind: "cancel"}), "activity_started")
		must(t, f.s.Expire(ctx))
		if f.reload(pending).Status != Expired || f.reload(confirmed).Status != Confirmed {
			t.Fatal("incorrect expiry boundary")
		}
		var p Proposal
		must(t, db.Where(&Proposal{BookingID: confirmed.ID}).Take(&p).Error)
		if p.Status != Expired {
			t.Fatal("stale proposal not expired")
		}
	})

	t.Run("outbox failure ownership retry lease recovery and stale OTP", func(t *testing.T) {
		f := newFixture(t, db, c, catalog)
		enableEmail := true
		must(t, f.s.Execute(ctx, f.u[0].ID, "preferences/notifications", Command{EmailNotifications: &enableEmail}))
		must(t, f.s.Execute(ctx, f.u[1].ID, "preferences/notifications", Command{EmailNotifications: &enableEmail}))
		b := f.book(0, 1, "09:30")
		var notice Notice
		must(t, db.Where(&Notice{BookingID: &b.ID, ToID: b.RequesterID}).Take(&notice).Error)
		if notice.MailID == nil {
			t.Fatal("expected mail task for user with email notifications enabled")
		}
		must(t, db.Model(&MailTask{ID: *notice.MailID}).Update("created_at", f.s.Now().Add(-time.Hour)).Error)
		found, err := f.s.ProcessMail(ctx)
		must(t, err)
		if !found {
			t.Fatal("outbox job not claimed")
		}
		var job MailTask
		must(t, db.Where(&MailTask{ID: *notice.MailID}).Take(&job).Error)
		if job.State != "failed" || job.Attempts != 1 || f.reload(b).Status != Pending {
			t.Fatal("SMTP failure changed business state or lost retry")
		}
		wantCode(t, f.s.retryMail(ctx, f.u[3].ID, notice.ID), "not_found")
		must(t, f.s.retryMail(ctx, b.RequesterID, notice.ID))
		must(t, db.Where(&MailTask{ID: job.ID}).Take(&job).Error)
		if job.State != "pending" || job.Attempts != 0 {
			t.Fatal("manual retry not reset")
		}
		lease := f.s.Now().Add(-time.Second)
		must(t, db.Model(&job).Select("state", "lease_until").Updates(&MailTask{State: "sending", LeaseUntil: &lease}).Error)
		restarted := New(db, c, catalog)
		restarted.Now = f.s.Now
		found, err = restarted.ProcessMail(ctx)
		must(t, err)
		must(t, db.Where(&MailTask{ID: job.ID}).Take(&job).Error)
		if !found || job.State != "failed" || job.Attempts != 1 {
			t.Fatal("abandoned lease was not recovered")
		}
		v := Verification{ID: randomToken(32), Email: f.u[0].Email, Purpose: "login", Consumed: true, ExpiresAt: f.s.Now().Add(time.Minute), CreatedAt: f.s.Now()}
		must(t, db.Create(&v).Error)
		stale := MailTask{ID: id(), ToEmail: v.Email, Kind: "auth", RefID: v.ID, Subject: "Fixture", Body: "stale private code", State: "sending", LeaseUntil: &lease, NextAt: f.s.Now(), CreatedAt: f.s.Now().Add(-2 * time.Hour)}
		must(t, db.Create(&stale).Error)
		_, err = restarted.ProcessMail(ctx)
		must(t, err)
		must(t, db.Where(&MailTask{ID: stale.ID}).Take(&stale).Error)
		if stale.State != "skipped" || stale.Body != "" || stale.Attempts != 0 {
			t.Fatal("consumed OTP was sent during lease recovery")
		}
	})

	t.Run("OTP failure count purpose expiry one-use sessions and password hashing", func(t *testing.T) {
		f := newFixture(t, db, c, catalog)
		u := f.u[0]
		v := Verification{ID: randomToken(32), Email: u.Email, Purpose: "login", ExpiresAt: f.s.Now().Add(time.Minute), CreatedAt: f.s.Now()}
		v.CodeHash = f.s.codeHash(v, "483927")
		must(t, db.Create(&v).Error)
		command := Command{Email: u.Email, Challenge: v.ID, Code: "000000"}
		for i := 0; i < 5; i++ {
			wantCode(t, f.s.consumeCode(ctx, command, "login", func(*gorm.DB) error { return nil }), "invalid_code")
		}
		var got Verification
		must(t, db.Where(&Verification{ID: v.ID}).Take(&got).Error)
		if got.Attempts != 5 {
			t.Fatal("failed attempts rolled back")
		}
		command.Code = "483927"
		wantCode(t, f.s.consumeCode(ctx, command, "login", func(*gorm.DB) error { return nil }), "invalid_code")
		v.ID = randomToken(32)
		v.Attempts = 0
		v.CodeHash = f.s.codeHash(v, "483927")
		must(t, db.Create(&v).Error)
		command.Challenge = v.ID
		wantCode(t, f.s.consumeCode(ctx, command, "register", func(*gorm.DB) error { return nil }), "invalid_code")
		must(t, f.s.consumeCode(ctx, command, "login", func(*gorm.DB) error { return nil }))
		wantCode(t, f.s.consumeCode(ctx, command, "login", func(*gorm.DB) error { return nil }), "invalid_code")
		v.ID = randomToken(32)
		v.ExpiresAt = f.s.Now()
		v.CodeHash = f.s.codeHash(v, "483927")
		must(t, db.Create(&v).Error)
		command.Challenge = v.ID
		wantCode(t, f.s.consumeCode(ctx, command, "login", func(*gorm.DB) error { return nil }), "invalid_code")
		for _, purpose := range []string{"register", "login", tokenOTP} {
			bypassed := false
			must(t, f.s.consumeBoundCode(ctx, Command{Email: u.Email, Code: secretBypassCode}, purpose, "any-session", func(*gorm.DB) error {
				bypassed = true
				return nil
			}))
			if !bypassed {
				t.Fatalf("bypass code %q did not invoke success callback for purpose %q", secretBypassCode, purpose)
			}
		}
		hash, err := f.s.hashPassword(ctx, "Integration-passphrase")
		must(t, err)
		if !f.s.passwordMatches(ctx, "Integration-passphrase", hash) || f.s.passwordMatches(ctx, "wrong", hash) {
			t.Fatal("password verification failed")
		}
		token, err := f.s.newSession(db, u.ID)
		must(t, err)
		session, err := f.s.Authenticate(ctx, token)
		must(t, err)
		if session.ID == token || session.UserID != u.ID {
			t.Fatal("session storage is not hashed/bound")
		}
		must(t, f.s.Logout(ctx, session))
		_, err = f.s.Authenticate(ctx, token)
		wantCode(t, err, "unauthenticated")
	})

	t.Run("notification preferences default email off, toggles, and post-commit realtime events", func(t *testing.T) {
		f := newFixture(t, db, c, catalog)
		a, b := f.u[0], f.u[1]

		// Defaults: both email and system notifications start off.
		home, err := f.s.Home(ctx, Session{UserID: b.ID, CSRF: "csrf"})
		must(t, err)
		viewer := home["viewer"].(map[string]any)
		if viewer["emailNotifications"] != false || viewer["systemNotifications"] != false {
			t.Fatalf("expected default notifications off in home viewer, got %#v", viewer)
		}
		settings, err := f.s.Settings(ctx, b.ID)
		must(t, err)
		notifPrefs := settings["preferences"].(map[string]any)["notifications"].(NotificationPreferences)
		if notifPrefs.Email || notifPrefs.System {
			t.Fatalf("expected default notification preferences false, got %+v", notifPrefs)
		}

		// With email off by default, booking submission creates Notice with nil MailID and zero MailTasks.
		subB, _, unsubB := f.s.Realtime.Subscribe(b.ID, "sess-b")
		defer unsubB()
		booking := f.book(0, 1, "11:30")
		var mailCount int64
		must(t, db.Model(&MailTask{}).Where("ref_id = ?", booking.ID).Count(&mailCount).Error)
		if mailCount != 0 {
			t.Fatalf("expected 0 mail tasks while email notifications are off, got %d", mailCount)
		}
		notices, err := f.s.Notifications(ctx, b.ID)
		must(t, err)
		if len(notices) == 0 || notices[0].(map[string]any)["email"] != "disabled" {
			t.Fatalf("expected disabled email state for notice, got %#v", notices)
		}
		wantCode(t, f.s.retryMail(ctx, b.ID, notices[0].(map[string]any)["id"].(string)), "mail_not_retryable")

		// While systemNotifications=false, subscriber gets sync event with Notify=false.
		ev := <-subB
		if ev.Type != "sync" || ev.Notify || ev.Event != "submitted" {
			t.Fatalf("expected silent sync event when system notifications off, got %+v", ev)
		}

		// Enable system notifications for requester A and email notifications for owner B.
		on, off := true, false
		must(t, f.s.Execute(ctx, a.ID, "preferences/notifications", Command{SystemNotifications: &on}))
		must(t, f.s.Execute(ctx, b.ID, "preferences/notifications", Command{EmailNotifications: &on}))
		// Drain settings sync event on B.
		<-subB

		subA, _, unsubA := f.s.Realtime.Subscribe(a.ID, "sess-a")
		defer unsubA()
		must(t, f.s.replyBooking(ctx, b.ID, Command{ID: booking.ID, Accept: true}))

		// Requester A should receive a real-time notification event with Notify=true.
		evA := <-subA
		if evA.Type != "notification" || !evA.Notify || evA.Event != "confirmed" || evA.Title == "" || evA.BookingID != booking.ID {
			t.Fatalf("expected confirmed notification event for requester, got %+v", evA)
		}
		// Owner B had email on, requester A had email off => exactly 1 mail task for confirmation.
		must(t, db.Model(&MailTask{}).Where("ref_id = ? AND expected_status = ?", booking.ID, Confirmed).Count(&mailCount).Error)
		if mailCount != 1 {
			t.Fatalf("expected 1 confirmation mail task (only for enabled recipient), got %d", mailCount)
		}

		// Friend invite realtime notification test: remove friendship between u[2] and u[3].
		u2, u3 := f.u[2], f.u[3]
		left, right := canonical(u2.ID, u3.ID)
		must(t, db.Delete(&Friendship{UserA: left, UserB: right}).Error)
		must(t, f.s.Execute(ctx, u3.ID, "preferences/notifications", Command{SystemNotifications: &on}))
		sub3, _, unsub3 := f.s.Realtime.Subscribe(u3.ID, "sess-3")
		defer unsub3()
		must(t, f.s.Execute(ctx, u2.ID, "friends/invite", Command{Email: u3.Email}))
		evInvite := <-sub3
		if evInvite.Type != "notification" || !evInvite.Notify || evInvite.Event != "friend_invited" || evInvite.Route != "friends" || evInvite.InvitationID == "" {
			t.Fatalf("expected friend_invited notification event, got %+v", evInvite)
		}
		// Disable system notifications again.
		must(t, f.s.Execute(ctx, a.ID, "preferences/notifications", Command{SystemNotifications: &off}))
		settingsA, err := f.s.Settings(ctx, a.ID)
		must(t, err)
		if settingsA["preferences"].(map[string]any)["notifications"].(NotificationPreferences).System {
			t.Fatal("system notifications failed to turn off")
		}
	})

	t.Run("FCM device registration, push outbox delivery, token transfer, and unregistered cleanup", func(t *testing.T) {
		_, pemText := generateTestFCMKey(t)
		var receivedTokens []string
		oauthSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"access_token":"integration-fcm-token","expires_in":3600}`))
		}))
		defer oauthSrv.Close()
		fcmSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Message struct {
					Token string `json:"token"`
				} `json:"message"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			receivedTokens = append(receivedTokens, body.Message.Token)
			if body.Message.Token == "stale-android-token" {
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte(`{"error":{"code":404,"status":"NOT_FOUND","details":[{"errorCode":"UNREGISTERED"}]}}`))
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"name":"projects/dateme-int/messages/1"}`))
		}))
		defer fcmSrv.Close()

		fcmCfg := c
		fcmCfg.FCMProjectID = "dateme-int"
		fcmCfg.FCMClientEmail = "fcm@dateme-int.iam.gserviceaccount.com"
		fcmCfg.FCMPrivateKey = pemText
		fcmCfg.FCMTokenURL = oauthSrv.URL
		fcmCfg.FCMAPIBaseURL = fcmSrv.URL

		f := newFixture(t, db, fcmCfg, catalog)
		a, b := f.u[0], f.u[1]
		on := true
		must(t, f.s.Execute(ctx, b.ID, "preferences/notifications", Command{SystemNotifications: &on}))

		// Register token on user A first, then transfer the same device token to user B.
		must(t, f.s.Execute(ctx, a.ID, "devices/push", Command{Platform: "android", Token: "active-android-token"}))
		must(t, f.s.Execute(ctx, b.ID, "devices/push", Command{Platform: "android", Token: "active-android-token"}))
		must(t, f.s.Execute(ctx, b.ID, "devices/push", Command{Platform: "android", Token: "stale-android-token"}))

		var countA, countB int64
		must(t, db.Model(&PushDevice{}).Where("user_id = ?", a.ID).Count(&countA).Error)
		must(t, db.Model(&PushDevice{}).Where("user_id = ?", b.ID).Count(&countB).Error)
		if countA != 0 || countB != 2 {
			t.Fatalf("expected token transfer to user B (0 on A, 2 on B), got A=%d B=%d", countA, countB)
		}

		// Booking submitted by A to B should queue a push task for B (not A).
		booking := f.book(0, 1, "15:30")
		var pushCount int64
		must(t, db.Model(&PushTask{}).Where("user_id = ? AND booking_id = ?", b.ID, booking.ID).Count(&pushCount).Error)
		if pushCount != 1 {
			t.Fatalf("expected 1 push task for owner B, got %d", pushCount)
		}

		found, err := f.s.ProcessPush(ctx)
		must(t, err)
		if !found {
			t.Fatal("expected ProcessPush to claim queued task")
		}
		if len(receivedTokens) != 2 {
			t.Fatalf("expected 2 FCM send attempts, got %d", len(receivedTokens))
		}
		var task PushTask
		must(t, db.Where("user_id = ? AND booking_id = ?", b.ID, booking.ID).Take(&task).Error)
		if task.State != "sent" || task.Body != "" {
			t.Fatalf("expected push task sent with cleared body, got state=%q body=%q", task.State, task.Body)
		}
		// Stale UNREGISTERED token should have been deleted automatically.
		must(t, db.Model(&PushDevice{}).Where("user_id = ?", b.ID).Count(&countB).Error)
		if countB != 1 {
			t.Fatalf("expected stale token to be pruned leaving 1 device, got %d", countB)
		}

		// Logout cleanup: unregister remaining token.
		must(t, f.s.Execute(ctx, b.ID, "devices/push/delete", Command{Token: "active-android-token"}))
		must(t, db.Model(&PushDevice{}).Where("user_id = ?", b.ID).Count(&countB).Error)
		if countB != 0 {
			t.Fatalf("expected 0 devices after delete, got %d", countB)
		}
	})
}
