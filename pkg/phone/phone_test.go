package phone

import "testing"

func TestNormalize(t *testing.T) {
	ok := map[string]string{
		"9876543210":       "+919876543210",
		"09876543210":      "+919876543210",
		"+91 98765-43210":  "+919876543210",
		"919876543210":     "+919876543210",
		"0091 98765 43210": "+919876543210",
		"+14155552671":     "+14155552671",
	}
	for in, want := range ok {
		got, err := Normalize(in)
		if err != nil || got != want {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "12345", "abc9876543210", "+915876543210", "+0123456789", "98765+43210"} {
		if _, err := Normalize(bad); err == nil {
			t.Errorf("Normalize(%q) should fail", bad)
		}
	}
}
