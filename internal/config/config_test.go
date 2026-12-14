package config

import (
	"strings"
	"testing"
	"time"
)

func TestLoadDefaults(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://u:p@localhost:5432/db")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Env != EnvDevelopment || cfg.HTTP.Addr != ":8080" || cfg.Database.MaxConns != 10 ||
		cfg.Database.QueryTimeout != 3*time.Second || cfg.Security.PasswordHashConcurrency != 4 {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
}

func TestLoadReportsAllErrors(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	t.Setenv("APP_ENV", "prod")
	t.Setenv("DB_MAX_CONNS", "0")
	t.Setenv("HTTP_READ_TIMEOUT", "soon")

	_, err := Load()
	if err == nil {
		t.Fatal("expected an error")
	}
	for _, want := range []string{"DATABASE_URL is required", "APP_ENV", "DB_MAX_CONNS", "HTTP_READ_TIMEOUT"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not mention %q", err, want)
		}
	}
}

func TestLoadRejectsWriteTimeoutShorterThanQueryTimeout(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://u:p@localhost:5432/db")
	t.Setenv("HTTP_WRITE_TIMEOUT", "2s")
	t.Setenv("DB_QUERY_TIMEOUT", "3s")

	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "HTTP_WRITE_TIMEOUT") {
		t.Fatalf("err = %v, want a write timeout error", err)
	}
}
