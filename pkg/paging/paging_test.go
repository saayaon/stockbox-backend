package paging

import (
	"testing"
	"time"
)

func TestCursorRoundTripAndBuild(t *testing.T) {
	c := Cursor{At: time.Date(2026, 1, 2, 3, 4, 5, 123456000, time.UTC), ID: "42"}
	back, err := Decode(c.Encode())
	if err != nil || !back.At.Equal(c.At) || back.ID != "42" {
		t.Fatalf("got %+v %v", back, err)
	}
	if _, err := Decode("!!"); err == nil {
		t.Fatal("bad cursor accepted")
	}
	p := Build([]int{1, 2, 3}, 2, func(i int) Cursor { return Cursor{ID: "x"} })
	if len(p.Items) != 2 || p.NextCursor == "" {
		t.Fatalf("%+v", p)
	}
	p = Build([]int{1}, 2, func(i int) Cursor { return Cursor{ID: "x"} })
	if p.NextCursor != "" {
		t.Fatal("no next page expected")
	}
}
