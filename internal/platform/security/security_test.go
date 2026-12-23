package security

import (
	"crypto/ed25519"
	"encoding/base64"
	"strings"
	"testing"
	"time"
)

var fast = Argon2Params{MemoryKiB: 1024, Iterations: 1, Parallelism: 1, SaltLen: 16, KeyLen: 32}

func TestArgon2RoundTrip(t *testing.T) {
	h := NewArgon2Hasher(fast)
	enc, err := h.Hash("correct horse")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(enc, "$argon2id$v=19$m=1024,t=1,p=1$") {
		t.Fatalf("unexpected encoding %q", enc)
	}
	if ok, err := h.Verify("correct horse", enc); !ok || err != nil {
		t.Fatalf("verify = %v, %v", ok, err)
	}
	if ok, _ := h.Verify("wrong", enc); ok {
		t.Fatal("wrong password accepted")
	}
	if _, err := h.Verify("x", "garbage"); err == nil {
		t.Fatal("malformed hash accepted")
	}
	// A hash made with other params is still checked with its own params.
	other, _ := NewArgon2Hasher(DefaultArgon2).Hash("pw-12345678")
	if ok, _ := h.Verify("pw-12345678", other); !ok {
		t.Fatal("params in hash not honoured")
	}
}

func TestCheckPassword(t *testing.T) {
	cases := map[string]bool{"short": false, "password123": false, "a-good-pass": true, "x9876543210y": false}
	for pw, good := range cases {
		if got := CheckPassword(pw, "+919876543210") == ""; got != good {
			t.Errorf("CheckPassword(%q) ok=%v want %v", pw, got, good)
		}
	}
}

func TestTemporaryPassword(t *testing.T) {
	p, err := TemporaryPassword(12)
	if err != nil || len(p) != 12 || strings.ContainsAny(p, "0O1lI") {
		t.Fatalf("got %q, %v", p, err)
	}
}

func TestJWT(t *testing.T) {
	seed := make([]byte, ed25519.SeedSize)
	key, err := ParseEd25519Seed(base64.StdEncoding.EncodeToString(seed))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	s := NewTokenSigner(key, "stockbox", clock)
	tok, _, err := s.Sign(42, "ADMIN", "access", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	c, err := s.Verify(tok)
	if err != nil {
		t.Fatal(err)
	}
	if id, _ := c.UserID(); id != 42 || c.Role != "ADMIN" || c.Scope != "access" {
		t.Fatalf("claims %+v", c)
	}
	now = now.Add(2 * time.Minute)
	if _, err := s.Verify(tok); err == nil {
		t.Fatal("expired token accepted")
	}
}

func TestJWTRejectsOtherIssuerAndKey(t *testing.T) {
	now := func() time.Time { return time.Now() }
	k1 := ed25519.NewKeyFromSeed(make([]byte, 32))
	seed2 := make([]byte, 32)
	seed2[0] = 1
	k2 := ed25519.NewKeyFromSeed(seed2)
	tok, _, _ := NewTokenSigner(k1, "stockbox", now).Sign(1, "USER", "access", time.Minute)
	if _, err := NewTokenSigner(k2, "stockbox", now).Verify(tok); err == nil {
		t.Fatal("token signed by another key accepted")
	}
	if _, err := NewTokenSigner(k1, "other", now).Verify(tok); err == nil {
		t.Fatal("token for another issuer accepted")
	}
}
