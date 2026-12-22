package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func lookupFrom(env map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) { v, ok := env[k]; return v, ok }
}

func TestParseShippedFileWithEnvOverrides(t *testing.T) {
	raw, err := os.ReadFile("../../configs/config.yaml")
	if err != nil {
		t.Fatal(err)
	}
	env := map[string]string{
		"DB_HOST": "db.abc.supabase.co", "DB_PORT": "6543", "DB_QUERY_EXEC_MODE": "simple",
		EnvDatabaseUsername: "postgres", EnvDatabasePassword: "secret", EnvJWTSigningKey: "key",
	}
	cfg, err := Parse(raw, lookupFrom(env))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Database.Host != "db.abc.supabase.co" || cfg.Database.Port != 6543 || cfg.Database.QueryExecMode != "simple" {
		t.Fatalf("env overrides not applied: %+v", cfg.Database)
	}
	if cfg.Server.Port != 8080 || cfg.Auth.AccessTokenTTL != 15*time.Minute || cfg.Auth.RefreshTokenTTL != 720*time.Hour {
		t.Fatalf("defaults wrong: %+v %+v", cfg.Server, cfg.Auth)
	}
	if cfg.Database.Username != "postgres" || cfg.Database.Password != "secret" || cfg.Auth.SigningKey != "key" {
		t.Fatalf("credentials not read from the environment: %+v", cfg.Database)
	}
}

func TestCredentialsAreRequired(t *testing.T) {
	file := []byte("database:\n  host: h\n  name: n\n")
	for _, tc := range []struct {
		name string
		env  map[string]string
	}{
		{"no username", map[string]string{EnvDatabasePassword: "p"}},
		{"no password", map[string]string{EnvDatabaseUsername: "u"}},
		{"nothing", map[string]string{}},
	} {
		if _, err := Parse(file, lookupFrom(tc.env)); err == nil {
			t.Errorf("%s: expected an error", tc.name)
		}
	}
}

func TestDatabaseURLReplacesHostAndName(t *testing.T) {
	cfg, err := Parse([]byte("database:\n  host: \"\"\n  name: \"\"\n"),
		lookupFrom(map[string]string{EnvDatabaseURL: "postgres://db.example.com:5432/stockbox"}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Database.URL != "postgres://db.example.com:5432/stockbox" {
		t.Fatalf("url = %q", cfg.Database.URL)
	}
	if _, err := Parse(nil, lookupFrom(map[string]string{EnvDatabaseURL: "mysql://nope"})); err == nil {
		t.Fatal("expected a scheme error")
	}
}

func TestExpandEnv(t *testing.T) {
	lookup := func(k string) (string, bool) {
		if k == "SET" {
			return "yes", true
		}
		return "", false
	}
	got := ExpandEnv("a=${SET:no} b=${UNSET:fallback} c=${UNSET}", lookup)
	if got != "a=yes b=fallback c=" {
		t.Fatalf("got %q", got)
	}
}

func TestValidateRejectsBadExecMode(t *testing.T) {
	_, err := Parse([]byte("database:\n  host: h\n  name: n\n  queryExecMode: prepared\n"),
		lookupFrom(map[string]string{EnvDatabaseUsername: "u", EnvDatabasePassword: "p"}))
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestLoadDotEnvDoesNotOverrideTheEnvironment(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".env")
	body := "# comment\n\nexport DB_PASSWORD=\"from-file\"\nOTHER_VALUE=plain\n"
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DB_PASSWORD", "from-environment")
	if err := LoadDotEnv(path); err != nil {
		t.Fatal(err)
	}
	if got := os.Getenv("DB_PASSWORD"); got != "from-environment" {
		t.Fatalf("DB_PASSWORD = %q, want the environment's value", got)
	}
	if got := os.Getenv("OTHER_VALUE"); got != "plain" {
		t.Fatalf("OTHER_VALUE = %q", got)
	}
	os.Unsetenv("OTHER_VALUE")

	if err := LoadDotEnv(filepath.Join(dir, "absent")); err != nil {
		t.Fatalf("a missing file must be ignored: %v", err)
	}
}
