package service

import (
	"testing"
	"time"
)

func TestMonthRange(t *testing.T) {
	now := time.Date(2026, 12, 7, 13, 45, 0, 0, time.UTC)

	start, end, err := monthRange(now, "Asia/Shanghai", "2026-12")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if start.Format("2006-01-02") != "2026-12-01" || end.Format("2006-01-02") != "2027-01-01" {
		t.Fatalf("expected 2026-12-01..2027-01-01, got %s..%s", start.Format("2006-01-02"), end.Format("2006-01-02"))
	}

	start, end, err = monthRange(now, "Asia/Shanghai", "")
	if err != nil {
		t.Fatalf("unexpected error for empty month: %v", err)
	}
	if start.Format("2006-01-02") != "2026-12-01" || end.Format("2006-01-02") != "2027-01-01" {
		t.Fatalf("expected current month 2026-12-01..2027-01-01, got %s..%s", start.Format("2006-01-02"), end.Format("2006-01-02"))
	}

	start, end, err = monthRange(now, "UTC", "2028-02")
	if err != nil {
		t.Fatalf("unexpected error for leap month: %v", err)
	}
	if start.Format("2006-01-02") != "2028-02-01" || end.Format("2006-01-02") != "2028-03-01" {
		t.Fatalf("expected leap month 2028-02-01..2028-03-01, got %s..%s", start.Format("2006-01-02"), end.Format("2006-01-02"))
	}

	for _, badMonth := range []string{"2026-13", "2026-00", "2026-12-01", "not-a-month", "0999-12"} {
		if _, _, err := monthRange(now, "Asia/Shanghai", badMonth); err == nil {
			t.Fatalf("expected error for invalid month %q", badMonth)
		}
	}
}
