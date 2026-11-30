package service

import (
	"context"
	"sync"
	"testing"
	"time"
)

func testAssistantTransactions(t *testing.T, f *fixture) {
	ctx := context.Background()
	s, user := f.s, f.u[0].ID
	s.Config.AssistantRateLimit = 120
	t.Cleanup(func() { must(t, s.DB.Delete(&AuthBucket{ID: digest("assistant:" + user)}).Error) })
	profile, err := s.AgentProfile(ctx, user)
	must(t, err)
	c := f.command(0, "09:30")
	action, err := s.prepareAssistantAction(ctx, profile, "activities", c)
	must(t, err)
	var count int64
	must(t, s.DB.Model(&Activity{}).Where(&Activity{OwnerID: user}).Count(&count).Error)
	if count != 0 {
		t.Fatal("draft executed without confirmation")
	}
	var wg sync.WaitGroup
	results := make(chan AgentWriteResult, 2)
	failures := make(chan error, 2)
	for range 2 {
		wg.Go(func() {
			result, _, err := s.ConfirmAssistantAction(ctx, user, action.Token)
			results <- result
			failures <- err
		})
	}
	wg.Wait()
	first, second := <-results, <-results
	must(t, <-failures)
	must(t, <-failures)
	if first.ID == "" || first.ID != second.ID {
		t.Fatal("concurrent confirm was not idempotent")
	}
	must(t, s.DB.Model(&Activity{}).Where(&Activity{OwnerID: user}).Count(&count).Error)
	if count != 1 {
		t.Fatal("confirmation duplicated activity")
	}
	_, _, err = s.ConfirmAssistantAction(ctx, f.u[1].ID, action.Token)
	wantCode(t, err, "assistant_action_expired")

	conflict, err := s.prepareAssistantAction(ctx, profile, "activities", c)
	must(t, err)
	_, _, err = s.ConfirmAssistantAction(ctx, user, conflict.Token)
	wantCode(t, err, "time_conflict")
	_, replay, err := s.ConfirmAssistantAction(ctx, user, conflict.Token)
	wantCode(t, err, "time_conflict")
	if !replay {
		t.Fatal("terminal conflict was not recorded")
	}

	from, _ := time.Parse(time.RFC3339, c.Start)
	to, _ := time.Parse(time.RFC3339, c.End)
	calendar, err := s.AgentCalendar(ctx, f.u[1].ID, user, from, to)
	must(t, err)
	if len(calendar.Activities) != 1 || calendar.Activities[0]["readable"] != false || calendar.Activities[0]["title"] != nil || calendar.Activities[0]["notes"] != nil {
		t.Fatal("assistant read exposed private details")
	}
	a, b := canonical(user, f.u[3].ID)
	must(t, s.DB.Delete(&Friendship{UserA: a, UserB: b}).Error)
	_, err = s.AgentCalendar(ctx, f.u[3].ID, user, from, to)
	wantCode(t, err, "not_found")

	booking, err := s.prepareAssistantAction(ctx, profile, "bookings", f.command(1, "11:30"))
	must(t, err)
	result, _, err := s.ConfirmAssistantAction(ctx, user, booking.Token)
	must(t, err)
	var row Booking
	must(t, s.DB.Take(&row, &Booking{ID: result.ID}).Error)
	if row.Status != Pending || row.RequesterID != user {
		t.Fatal("assistant bypassed booking approval")
	}
	_, replay, err = s.ConfirmAssistantAction(ctx, user, booking.Token)
	must(t, err)
	if !replay {
		t.Fatal("booking replay was not idempotent")
	}

	op, hours, err := assistantAvailabilityCommand(`{"enabled":false,"start":"10:00","end":"18:00"}`)
	must(t, err)
	availability, err := s.prepareAssistantAction(ctx, profile, op, hours)
	must(t, err)
	_, _, err = s.ConfirmAssistantAction(ctx, user, availability.Token)
	must(t, err)
	var rule AvailabilityRule
	must(t, s.DB.Take(&rule, &AvailabilityRule{OwnerID: user, Day: ""}).Error)
	if !rule.Closed || rule.StartMinute != 600 || rule.EndMinute != 1080 {
		t.Fatal("disabled default did not preserve hours")
	}

	op, hours, err = assistantAvailabilityCommand(`{"day":"2030-06-04","enabled":false}`)
	must(t, err)
	availability, err = s.prepareAssistantAction(ctx, profile, op, hours)
	must(t, err)
	_, _, err = s.ConfirmAssistantAction(ctx, user, availability.Token)
	must(t, err)
	must(t, s.DB.Take(&rule, &AvailabilityRule{OwnerID: user, Day: "2030-06-04"}).Error)
	if !rule.Closed {
		t.Fatal("date override was not closed")
	}

	future, err := s.prepareAssistantAction(ctx, profile, "activities", f.command(0, "15:30"))
	must(t, err)
	must(t, s.DB.Model(&User{ID: user}).Update("timezone", "Asia/Tokyo").Error)
	_, _, err = s.ConfirmAssistantAction(ctx, user, future.Token)
	wantCode(t, err, "state_changed")

	limitedUser := f.u[2].ID
	t.Cleanup(func() { must(t, s.DB.Delete(&AuthBucket{ID: digest("assistant:" + limitedUser)}).Error) })
	s.Config.AssistantRateLimit = 1
	must(t, s.AssistantLimit(ctx, limitedUser))
	wantCode(t, s.AssistantLimit(ctx, limitedUser), "rate_limited")
}
