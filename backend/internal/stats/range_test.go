package stats

import (
	"errors"
	"testing"
	"time"
)

func TestParseRange(t *testing.T) {
	loc, _ := time.LoadLocation("Asia/Shanghai")
	now := time.Date(2026, 12, 10, 10, 30, 0, 0, loc)

	rp, err := ParseRange("7d", "", "", "Asia/Shanghai", now)
	if err != nil {
		t.Fatal(err)
	}
	if rp.Days != 7 || rp.Label != "7d" {
		t.Errorf("days=%d label=%q", rp.Days, rp.Label)
	}
	if rp.FromDate != "2026-12-04" || rp.ToDate != "2026-12-10" {
		t.Errorf("dates = %s..%s", rp.FromDate, rp.ToDate)
	}
	if rp.PrevEnd != rp.Start {
		t.Errorf("prev end mismatch")
	}
	if rp.Start-rp.PrevStart != 7*86400 {
		t.Errorf("prev range length = %d", rp.Start-rp.PrevStart)
	}

	rp30, err := ParseRange("", "", "", "Asia/Shanghai", now)
	if err != nil || rp30.Days != 30 || rp30.Label != "30d" {
		t.Fatalf("default range wrong: %+v err=%v", rp30, err)
	}

	rpCustom, err := ParseRange("", "2026-12-01", "2026-12-03", "Asia/Shanghai", now)
	if err != nil {
		t.Fatal(err)
	}
	if rpCustom.Days != 3 || rpCustom.Label != "custom" || rpCustom.FromDate != "2026-12-01" || rpCustom.ToDate != "2026-12-03" {
		t.Errorf("custom range wrong: %+v", rpCustom)
	}

	badCases := [][3]string{
		{"1y", "", ""},
		{"", "2026-12-01", ""},
		{"", "", "2026-12-03"},
		{"", "2026-13-01", "2026-12-03"},
		{"", "2026-12-05", "2026-12-01"},
		{"", "2024-01-01", "2026-12-31"},
	}
	for _, bc := range badCases {
		_, err := ParseRange(bc[0], bc[1], bc[2], "Asia/Shanghai", now)
		var bre *BadRequestError
		if !errors.As(err, &bre) {
			t.Errorf("ParseRange(%v) error = %v, want BadRequestError", bc, err)
		}
	}

	// Unknown timezone falls back to UTC without panicking.
	utcRange, err := ParseRange("7d", "", "", "No/Such_Zone", now)
	if err != nil || utcRange.Loc != time.UTC {
		t.Errorf("fallback tz failed: %+v err=%v", utcRange, err)
	}
}
