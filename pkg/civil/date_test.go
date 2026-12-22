package civil

import (
	"encoding/json"
	"testing"
	"time"
)

func TestDate(t *testing.T) {
	d, err := Parse("2026-02-28")
	if err != nil {
		t.Fatal(err)
	}
	if d.AddDays(1).String() != "2026-03-01" || d.AddDays(-59).String() != "2025-12-31" {
		t.Fatal(d.AddDays(1), d.AddDays(-59))
	}
	if d.DaysUntil(d.AddDays(10)) != 10 {
		t.Fatal("DaysUntil")
	}
	b, _ := json.Marshal(d)
	var back Date
	if err := json.Unmarshal(b, &back); err != nil || back != d {
		t.Fatalf("round trip %s -> %v %v", b, back, err)
	}
	if err := json.Unmarshal([]byte(`"28-02-2026"`), &back); err == nil {
		t.Fatal("bad format accepted")
	}
}

func TestClockUsesBusinessZone(t *testing.T) {
	ist, _ := time.LoadLocation("Asia/Kolkata")
	// 20:00 UTC on 1 Jan is 01:30 on 2 Jan in India.
	c := Clock{Loc: ist, Now: func() time.Time { return time.Date(2026, 1, 1, 20, 0, 0, 0, time.UTC) }}
	if c.Today().String() != "2026-01-02" {
		t.Fatal(c.Today())
	}
}
