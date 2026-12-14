// Package config loads the application configuration from environment
// variables. Every variable is documented in .env.example and README.md.
//
// Secrets (DATABASE_URL) are only read from the environment, never from
// files in the repository, and are never logged.
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Environment names the deployment stage.
type Environment string

// Supported environments.
const (
	EnvDevelopment Environment = "development"
	EnvStaging     Environment = "staging"
	EnvProduction  Environment = "production"
)

// Config is the complete application configuration.
type Config struct {
	Env      Environment
	LogLevel string

	HTTP     HTTPConfig
	Database DatabaseConfig
	Security SecurityConfig
}

// HTTPConfig configures the HTTP server. The timeouts protect against slow
// clients (Slowloris) holding connections open.
type HTTPConfig struct {
	Addr              string
	ReadHeaderTimeout time.Duration
	ReadTimeout       time.Duration
	WriteTimeout      time.Duration
	IdleTimeout       time.Duration
	ShutdownTimeout   time.Duration
}

// DatabaseConfig configures PostgreSQL access.
type DatabaseConfig struct {
	// URL contains credentials. Never log it.
	URL            string
	MaxConns       int32
	ConnectTimeout time.Duration
	QueryTimeout   time.Duration
}

// SecurityConfig configures abuse protections.
type SecurityConfig struct {
	// RegisterRatePerMinute is the sustained registrations allowed per
	// client IP per minute; RegisterRateBurst is the short burst allowed.
	RegisterRatePerMinute int
	RegisterRateBurst     int
	// PasswordHashConcurrency caps simultaneous password hashes. Peak
	// hashing memory is 64 MiB × this value.
	PasswordHashConcurrency int
}

// Load reads and validates the configuration. All problems are reported
// together so a misconfigured deployment can be fixed in one pass.
func Load() (Config, error) {
	var errs []error
	r := reader{errs: &errs}

	cfg := Config{
		Env:      Environment(r.str("APP_ENV", string(EnvDevelopment))),
		LogLevel: r.str("LOG_LEVEL", "info"),
		HTTP: HTTPConfig{
			Addr:              r.str("HTTP_ADDR", ":8080"),
			ReadHeaderTimeout: r.duration("HTTP_READ_HEADER_TIMEOUT", 5*time.Second),
			ReadTimeout:       r.duration("HTTP_READ_TIMEOUT", 10*time.Second),
			WriteTimeout:      r.duration("HTTP_WRITE_TIMEOUT", 15*time.Second),
			IdleTimeout:       r.duration("HTTP_IDLE_TIMEOUT", 60*time.Second),
			ShutdownTimeout:   r.duration("HTTP_SHUTDOWN_TIMEOUT", 20*time.Second),
		},
		Database: DatabaseConfig{
			URL:            r.required("DATABASE_URL"),
			MaxConns:       int32(r.intInRange("DB_MAX_CONNS", 10, 1, 1000)),
			ConnectTimeout: r.duration("DB_CONNECT_TIMEOUT", 5*time.Second),
			QueryTimeout:   r.duration("DB_QUERY_TIMEOUT", 3*time.Second),
		},
		Security: SecurityConfig{
			RegisterRatePerMinute:   r.intInRange("REGISTER_RATE_LIMIT_PER_MINUTE", 5, 1, 10000),
			RegisterRateBurst:       r.intInRange("REGISTER_RATE_LIMIT_BURST", 5, 1, 10000),
			PasswordHashConcurrency: r.intInRange("PASSWORD_HASH_CONCURRENCY", 4, 1, 256),
		},
	}

	switch cfg.Env {
	case EnvDevelopment, EnvStaging, EnvProduction:
	default:
		errs = append(errs, fmt.Errorf("APP_ENV must be one of development, staging, production"))
	}

	// The handler must finish (including hashing and the DB write) before
	// the server's write deadline, otherwise clients get a cut connection.
	if cfg.HTTP.WriteTimeout <= cfg.Database.QueryTimeout {
		errs = append(errs, errors.New("HTTP_WRITE_TIMEOUT must be greater than DB_QUERY_TIMEOUT"))
	}

	if len(errs) > 0 {
		return Config{}, errors.Join(errs...)
	}
	return cfg, nil
}

// reader reads typed environment variables and records every error.
type reader struct {
	errs *[]error
}

func (r reader) str(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	return def
}

func (r reader) required(key string) string {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		*r.errs = append(*r.errs, fmt.Errorf("%s is required", key))
	}
	return v
}

func (r reader) duration(key string, def time.Duration) time.Duration {
	v := r.str(key, "")
	if v == "" {
		return def
	}
	d, err := time.ParseDuration(v)
	if err != nil || d <= 0 {
		*r.errs = append(*r.errs, fmt.Errorf("%s must be a positive duration such as 5s", key))
		return def
	}
	return d
}

func (r reader) intInRange(key string, def, minVal, maxVal int) int {
	v := r.str(key, "")
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < minVal || n > maxVal {
		*r.errs = append(*r.errs, fmt.Errorf("%s must be an integer between %d and %d", key, minVal, maxVal))
		return def
	}
	return n
}
