// Package config loads configs/config.yaml. Any value in the file may be written as
// ${ENV_VAR:default}: the environment variable wins when it is set, otherwise the default
// is used.
//
// Credentials are never read from the file. The database URL, username and password and
// the JWT signing key come from the environment only (see Secrets and .env.example), so a
// configuration file can be committed and a secret cannot be committed by accident.
package config

import (
	"bufio"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Environment variables that hold the credentials.
const (
	EnvDatabaseURL      = "DATABASE_URL"
	EnvDatabaseUsername = "DB_USERNAME"
	EnvDatabasePassword = "DB_PASSWORD"
	EnvJWTSigningKey    = "JWT_SIGNING_KEY"
)

// DefaultPath is where the configuration file lives; CONFIG_PATH overrides it.
const DefaultPath = "configs/config.yaml"

// Config is the whole application configuration.
type Config struct {
	Server   ServerConfig   `yaml:"server"`
	Database DatabaseConfig `yaml:"database"`
	Auth     AuthConfig     `yaml:"auth"`
	CORS     CORSConfig     `yaml:"cors"`
	Business BusinessConfig `yaml:"business"`
	Logging  LoggingConfig  `yaml:"logging"`
}

// ServerConfig configures the HTTP listener.
type ServerConfig struct {
	Port            int           `yaml:"port"`
	ReadTimeout     time.Duration `yaml:"readTimeout"`
	WriteTimeout    time.Duration `yaml:"writeTimeout"`
	IdleTimeout     time.Duration `yaml:"idleTimeout"`
	ShutdownTimeout time.Duration `yaml:"shutdownTimeout"`
	MaxBodyBytes    int64         `yaml:"maxBodyBytes"`
	// TrustProxyHeaders makes the client IP come from X-Forwarded-For. Turn it on only
	// behind a load balancer that sets that header.
	TrustProxyHeaders bool `yaml:"trustProxyHeaders"`
}

// DatabaseConfig configures the PostgreSQL connection. URL, Username and Password are
// filled from the environment and are not part of the file.
type DatabaseConfig struct {
	// URL is DATABASE_URL: a complete postgres:// connection string. When it is set the
	// host, port and database name below are ignored.
	URL string `yaml:"-"`
	// Username is DB_USERNAME and Password is DB_PASSWORD. They override any credentials
	// inside URL, so the URL itself need not carry them.
	Username string `yaml:"-"`
	Password string `yaml:"-"`

	Host           string        `yaml:"host"`
	Port           int           `yaml:"port"`
	Name           string        `yaml:"name"`
	SSLMode        string        `yaml:"sslMode"`
	MaxConns       int32         `yaml:"maxConns"`
	MinConns       int32         `yaml:"minConns"`
	ConnectTimeout time.Duration `yaml:"connectTimeout"`
	// QueryExecMode is "simple" for a transaction pooler (Supabase port 6543), which does
	// not support prepared statements, or "cache_statement" for a direct or session
	// connection.
	QueryExecMode string `yaml:"queryExecMode"`
	RunMigrations bool   `yaml:"runMigrations"`
}

// AuthConfig configures sign-in and tokens.
type AuthConfig struct {
	// SigningKey is JWT_SIGNING_KEY: the base64 Ed25519 seed access tokens are signed
	// with. Generate one with `make keygen`.
	SigningKey              string        `yaml:"-"`
	Issuer                  string        `yaml:"issuer"`
	AccessTokenTTL          time.Duration `yaml:"accessTokenTTL"`
	RefreshTokenTTL         time.Duration `yaml:"refreshTokenTTL"`
	PasswordChangeTokenTTL  time.Duration `yaml:"passwordChangeTokenTTL"`
	MaxFailedAttempts       int           `yaml:"maxFailedAttempts"`
	LockoutDuration         time.Duration `yaml:"lockoutDuration"`
	LoginAttemptsPerMinute  int           `yaml:"loginAttemptsPerMinute"`
	UserStatusCacheTTL      time.Duration `yaml:"userStatusCacheTTL"`
	TemporaryPasswordLength int           `yaml:"temporaryPasswordLength"`
}

// CORSConfig is the cross-origin policy. No allowed origin means CORS is off.
type CORSConfig struct {
	AllowedOrigins   []string      `yaml:"allowedOrigins"`
	AllowedMethods   []string      `yaml:"allowedMethods"`
	AllowedHeaders   []string      `yaml:"allowedHeaders"`
	AllowCredentials bool          `yaml:"allowCredentials"`
	MaxAge           time.Duration `yaml:"maxAge"`
}

// BusinessConfig holds rules about entries.
type BusinessConfig struct {
	TimeZone string `yaml:"timeZone"`
	// UserBackdateDays is how many days before today a USER may date an entry.
	UserBackdateDays int `yaml:"userBackdateDays"`
	MaxBatchEntries  int `yaml:"maxBatchEntries"`
}

// LoggingConfig configures the logger.
type LoggingConfig struct {
	Level  string `yaml:"level"`
	Format string `yaml:"format"`
}

var placeholder = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)(?::([^}]*))?\}`)

// ExpandEnv replaces ${VAR:default} and ${VAR} with the environment value or the default.
func ExpandEnv(raw string, lookup func(string) (string, bool)) string {
	return placeholder.ReplaceAllStringFunc(raw, func(m string) string {
		parts := placeholder.FindStringSubmatch(m)
		if v, ok := lookup(parts[1]); ok {
			return v
		}
		return parts[2]
	})
}

// Path returns the configuration file to read: $CONFIG_PATH, or DefaultPath.
func Path() string {
	if p := os.Getenv("CONFIG_PATH"); p != "" {
		return p
	}
	return DefaultPath
}

// Load reads a .env file if there is one, then reads, expands and validates path.
func Load(path string) (*Config, error) {
	if err := LoadDotEnv(".env"); err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config %s: %w", path, err)
	}
	return Parse(raw, os.LookupEnv)
}

// Parse expands placeholders in raw YAML, decodes it, applies defaults, reads the
// credentials from the environment through lookup, and validates the result.
func Parse(raw []byte, lookup func(string) (string, bool)) (*Config, error) {
	expanded := ExpandEnv(string(raw), lookup)
	cfg := defaults()
	if err := yaml.Unmarshal([]byte(expanded), cfg); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}
	cfg.Database.URL = strings.TrimSpace(value(lookup, EnvDatabaseURL))
	cfg.Database.Username = value(lookup, EnvDatabaseUsername)
	cfg.Database.Password = value(lookup, EnvDatabasePassword)
	cfg.Auth.SigningKey = value(lookup, EnvJWTSigningKey)
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

func value(lookup func(string) (string, bool), key string) string {
	v, _ := lookup(key)
	return v
}

// LoadDotEnv reads KEY=value lines from path into the environment. Variables already set
// in the environment are left alone, and a missing file is not an error, so .env is a
// convenience for development and the environment is what counts in production.
func LoadDotEnv(path string) error {
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("read %s: %w", path, err)
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			return fmt.Errorf("%s:%d: expected KEY=value", path, n)
		}
		key = strings.TrimSpace(key)
		val = strings.TrimSpace(val)
		if len(val) >= 2 && (val[0] == '"' && val[len(val)-1] == '"' || val[0] == '\'' && val[len(val)-1] == '\'') {
			val = val[1 : len(val)-1]
		}
		if _, set := os.LookupEnv(key); set {
			continue
		}
		if err := os.Setenv(key, val); err != nil {
			return err
		}
	}
	return sc.Err()
}

func defaults() *Config {
	return &Config{
		Server: ServerConfig{
			Port: 8080, ReadTimeout: 10 * time.Second, WriteTimeout: 15 * time.Second,
			IdleTimeout: 60 * time.Second, ShutdownTimeout: 20 * time.Second, MaxBodyBytes: 64 << 10,
		},
		Database: DatabaseConfig{
			Port: 5432, SSLMode: "require", MaxConns: 10, MinConns: 1,
			ConnectTimeout: 10 * time.Second, QueryExecMode: "cache_statement",
		},
		Auth: AuthConfig{
			Issuer:         "stockbox",
			AccessTokenTTL: 15 * time.Minute, RefreshTokenTTL: 30 * 24 * time.Hour,
			PasswordChangeTokenTTL: 10 * time.Minute, MaxFailedAttempts: 5,
			LockoutDuration: 15 * time.Minute, LoginAttemptsPerMinute: 20,
			UserStatusCacheTTL: time.Minute, TemporaryPasswordLength: 12,
		},
		CORS:     CORSConfig{MaxAge: 10 * time.Minute},
		Business: BusinessConfig{TimeZone: "Asia/Kolkata", UserBackdateDays: 1, MaxBatchEntries: 100},
		Logging:  LoggingConfig{Level: "info", Format: "json"},
	}
}

func (c *Config) validate() error {
	switch {
	case c.Server.Port <= 0:
		return fmt.Errorf("server.port must be positive")
	case c.Database.QueryExecMode != "simple" && c.Database.QueryExecMode != "cache_statement":
		return fmt.Errorf("database.queryExecMode must be simple or cache_statement")
	case c.Auth.MaxFailedAttempts <= 0, c.Auth.LoginAttemptsPerMinute <= 0:
		return fmt.Errorf("auth limits must be positive")
	case c.Auth.TemporaryPasswordLength < 10:
		return fmt.Errorf("auth.temporaryPasswordLength must be at least 10")
	case c.Business.UserBackdateDays < 0 || c.Business.MaxBatchEntries <= 0:
		return fmt.Errorf("business limits are invalid")
	}
	if err := c.Database.validate(); err != nil {
		return err
	}
	if _, err := time.LoadLocation(c.Business.TimeZone); err != nil {
		return fmt.Errorf("business.timeZone: %w", err)
	}
	return nil
}

func (d DatabaseConfig) validate() error {
	if d.URL != "" {
		// The URL may carry the credentials itself, so they are not required here.
		if !strings.HasPrefix(d.URL, "postgres://") && !strings.HasPrefix(d.URL, "postgresql://") {
			return fmt.Errorf("%s must start with postgres:// or postgresql://", EnvDatabaseURL)
		}
		return nil
	}
	switch {
	case d.Host == "":
		return fmt.Errorf("database.host is required (or set %s)", EnvDatabaseURL)
	case d.Name == "":
		return fmt.Errorf("database.name is required (or set %s)", EnvDatabaseURL)
	case d.Username == "":
		return fmt.Errorf("%s is not set", EnvDatabaseUsername)
	case d.Password == "":
		return fmt.Errorf("%s is not set", EnvDatabasePassword)
	}
	return nil
}
