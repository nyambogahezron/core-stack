package database

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nyambogahezron/core-stack/services/email-service/database/sqlc"
)

var _ db.DBTX = (*pgxpool.Pool)(nil)

func TestPoolConfigFromEnvDefaults(t *testing.T) {
	setDatabaseEnv(t)
	t.Setenv("CALLSTACK_EMAIL_DATABASE_URL", "postgres://localhost/email_service")

	cfg, err := PoolConfigFromEnv()
	if err != nil {
		t.Fatalf("PoolConfigFromEnv() error = %v", err)
	}
	if cfg.MaxConnections != defaultMaxConnections {
		t.Errorf("MaxConnections = %d, want %d", cfg.MaxConnections, defaultMaxConnections)
	}
	if cfg.MinConnections != defaultMinConnections {
		t.Errorf("MinConnections = %d, want %d", cfg.MinConnections, defaultMinConnections)
	}
	if cfg.ConnectTimeout != defaultConnectTimeout {
		t.Errorf("ConnectTimeout = %s, want %s", cfg.ConnectTimeout, defaultConnectTimeout)
	}
}

func TestPoolConfigFromEnvOverrides(t *testing.T) {
	setDatabaseEnv(t)
	t.Setenv("CALLSTACK_EMAIL_DATABASE_URL", "postgres://localhost/email_service")
	t.Setenv("CALLSTACK_EMAIL_DB_MAX_CONNECTIONS", "12")
	t.Setenv("CALLSTACK_EMAIL_DB_MIN_CONNECTIONS", "4")
	t.Setenv("CALLSTACK_EMAIL_DB_MAX_CONN_LIFETIME", "2h")
	t.Setenv("CALLSTACK_EMAIL_DB_MAX_CONN_IDLE_TIME", "15m")
	t.Setenv("CALLSTACK_EMAIL_DB_CONNECT_TIMEOUT", "8s")
	t.Setenv("CALLSTACK_EMAIL_DB_HEALTH_CHECK_PERIOD", "45s")

	cfg, err := PoolConfigFromEnv()
	if err != nil {
		t.Fatalf("PoolConfigFromEnv() error = %v", err)
	}
	if cfg.MaxConnections != 12 || cfg.MinConnections != 4 {
		t.Errorf("connections = (%d, %d), want (12, 4)", cfg.MaxConnections, cfg.MinConnections)
	}
	if cfg.MaxConnLifetime != 2*time.Hour ||
		cfg.MaxConnIdleTime != 15*time.Minute ||
		cfg.ConnectTimeout != 8*time.Second ||
		cfg.HealthCheckPeriod != 45*time.Second {
		t.Errorf("duration overrides were not applied: %+v", cfg)
	}
}

func TestPoolConfigFromEnvRejectsInvalidConnectionCount(t *testing.T) {
	setDatabaseEnv(t)
	t.Setenv("CALLSTACK_EMAIL_DATABASE_URL", "postgres://localhost/email_service")
	t.Setenv("CALLSTACK_EMAIL_DB_MAX_CONNECTIONS", "2")
	t.Setenv("CALLSTACK_EMAIL_DB_MIN_CONNECTIONS", "3")

	if _, err := PoolConfigFromEnv(); err == nil {
		t.Fatal("PoolConfigFromEnv() error = nil, want invalid connection count error")
	}
}

func TestNewPoolDoesNotExposeInvalidDatabaseURL(t *testing.T) {
	databaseURL := "postgres://user:sensitive-value@%"
	cfg := PoolConfig{
		DatabaseURL:       databaseURL,
		MaxConnections:    1,
		MinConnections:    0,
		MaxConnLifetime:   time.Hour,
		MaxConnIdleTime:   time.Hour,
		ConnectTimeout:    time.Second,
		HealthCheckPeriod: time.Minute,
	}

	_, err := NewPool(context.Background(), cfg)
	if err == nil {
		t.Fatal("NewPool() error = nil, want invalid URL error")
	}
	if strings.Contains(err.Error(), "sensitive-value") {
		t.Fatal("NewPool() error exposed the database URL")
	}
}

func setDatabaseEnv(t *testing.T) {
	t.Helper()
	for _, name := range []string{
		"CALLSTACK_EMAIL_DATABASE_URL",
		"CALLSTACK_EMAIL_DB_MAX_CONNECTIONS",
		"CALLSTACK_EMAIL_DB_MIN_CONNECTIONS",
		"CALLSTACK_EMAIL_DB_MAX_CONN_LIFETIME",
		"CALLSTACK_EMAIL_DB_MAX_CONN_IDLE_TIME",
		"CALLSTACK_EMAIL_DB_CONNECT_TIMEOUT",
		"CALLSTACK_EMAIL_DB_HEALTH_CHECK_PERIOD",
	} {
		t.Setenv(name, "")
	}
}
