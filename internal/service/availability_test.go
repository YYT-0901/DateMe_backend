package service

import (
	"testing"
	"time"
	_ "time/tzdata"
)

func TestEffectiveAvailability(t *testing.T) {
	u := User{ID: "owner", Timezone: "Asia/Shanghai"}
	a := time.Date(2030, 6, 3, 0, 0, 0, 0, time.UTC)
	b := a.AddDate(0, 0, 2)
	defaults := AvailabilityRule{OwnerID: u.ID, StartMinute: 540, EndMinute: 1260}
	windows, err := effectiveWindows(u, a, b, nil, nil)
	must(t, err)
	if len(windows) != 0 {
		t.Fatal("unconfigured account is open")
	}
	windows, err = effectiveWindows(u, a, b, nil, []AvailabilityRule{defaults})
	must(t, err)
	if len(windows) != 3 || windows[0].StartsAt.Hour() != 1 {
		t.Fatalf("owner-local daily expansion: %v", windows)
	}
	custom := AvailabilityRule{OwnerID: u.ID, Day: "2030-06-03", StartMinute: 600, EndMinute: 720}
	closed := AvailabilityRule{OwnerID: u.ID, Day: "2030-06-04", Closed: true}
	windows, err = effectiveWindows(u, a, b, nil, []AvailabilityRule{defaults, custom, closed})
	must(t, err)
	if len(windows) != 2 || windows[0].StartsAt.Hour() != 2 || windows[0].EndsAt.Hour() != 4 {
		t.Fatalf("date override did not replace default: %v", windows)
	}
	legacy := []Availability{{OwnerID: u.ID, StartsAt: a.Add(5 * time.Hour), EndsAt: a.Add(6 * time.Hour)}}
	windows, err = effectiveWindows(u, a, b, legacy, []AvailabilityRule{defaults})
	must(t, err)
	if !windows[0].StartsAt.Equal(legacy[0].StartsAt) {
		t.Fatal("legacy date hours did not override default")
	}
	windows, err = effectiveWindows(u, a, b, legacy, []AvailabilityRule{defaults, {OwnerID: u.ID, Day: "2030-06-03", Closed: true}})
	must(t, err)
	if len(windows) != 2 || windows[0].StartsAt.Before(a.AddDate(0, 0, 1)) {
		t.Fatal("closed day leaked legacy hours")
	}
}

func TestAvailabilityDST(t *testing.T) {
	loc, err := time.LoadLocation("Europe/London")
	must(t, err)
	for _, day := range []string{"2030-03-31", "2030-10-27"} {
		date, err := time.Parse("2006-01-02", day)
		must(t, err)
		if _, ok := localBoundary(date, 90, loc); ok {
			t.Fatalf("ambiguous or missing time accepted: %s", day)
		}
		if _, ok := localBoundary(date, 180, loc); !ok {
			t.Fatalf("ordinary time rejected: %s", day)
		}
	}
	day := time.Date(2030, 3, 31, 0, 0, 0, 0, loc)
	windows, err := effectiveWindows(User{ID: "owner", Timezone: loc.String()}, day, day.AddDate(0, 0, 1), nil, []AvailabilityRule{{StartMinute: 0, EndMinute: 1440}})
	must(t, err)
	if len(windows) != 1 || windows[0].EndsAt.Sub(windows[0].StartsAt) != 23*time.Hour {
		t.Fatal("full DST day must use local midnight boundaries")
	}
}

func TestHoursValidation(t *testing.T) {
	for _, r := range [][2]string{{"12:00", "09:00"}, {"24:00", "24:00"}, {"bad", "12:00"}, {"09:00", "25:00"}} {
		if _, err := hoursRule("owner", "", r[0], r[1], false); err == nil {
			t.Fatalf("accepted invalid hours %v", r)
		}
	}
	if _, err := hoursRule("owner", "", "00:00", "24:00", false); err != nil {
		t.Fatal(err)
	}
}
