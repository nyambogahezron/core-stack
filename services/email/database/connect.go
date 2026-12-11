package database

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	defaultMaxConnections  int32 = 20
	defaultMinConnections  int32 = 2
	defaultConnectTimeout        = 5 * time.Second
	defaultMaxConnLifetime       = time.Hour
	defaultMaxConnIdleTime       = 30 * time.Minute
)

var errInvalidDatabaseURL = errors.New("invalid database URL")

// PoolConfig contains connection settings shared by the API and worker processes.
type PoolConfig struct {
	DatabaseURL       string
	MaxConnections    int32
	MinConnections    int32
	MaxConnLifetime   time.Duration
	MaxConnIdleTime   time.Duration
	ConnectTimeout    time.Duration
	HealthCheckPeriod time.Duration
}

// PoolConfigFromEnv loads database settings using the Email Service environment
// variable prefix. Values are parsed once during process startup.
func PoolConfigFromEnv() (PoolConfig, error) {
	cfg := PoolConfig{
		DatabaseURL:       os.Getenv("CALLSTACK_EMAIL_DATABASE_URL"),
		MaxConnections:    defaultMaxConnections,
		MinConnections:    defaultMinConnections,
		MaxConnLifetime:   defaultMaxConnLifetime,
		MaxConnIdleTime:   defaultMaxConnIdleTime,
		ConnectTimeout:    defaultConnectTimeout,
		HealthCheckPeriod: time.Minute,
	}

	if value := os.Getenv("CALLSTACK_EMAIL_DB_MAX_CONNECTIONS"); value != "" {
		parsed, err := strconv.ParseInt(value, 10, 32)
		if err != nil {
			return PoolConfig{}, fmt.Errorf("parse CALLSTACK_EMAIL_DB_MAX_CONNECTIONS: %w", err)
		}
		cfg.MaxConnections = int32(parsed)
	}
	if value := os.Getenv("CALLSTACK_EMAIL_DB_MIN_CONNECTIONS"); value != "" {
		parsed, err := strconv.ParseInt(value, 10, 32)
		if err != nil {
			return PoolConfig{}, fmt.Errorf("parse CALLSTACK_EMAIL_DB_MIN_CONNECTIONS: %w", err)
		}
		cfg.MinConnections = int32(parsed)
	}

	var err error
	if cfg.MaxConnLifetime, err = durationFromEnv(
		"CALLSTACK_EMAIL_DB_MAX_CONN_LIFETIME",
		cfg.MaxConnLifetime,
	); err != nil {
		return PoolConfig{}, err
	}
	if cfg.MaxConnIdleTime, err = durationFromEnv(
		"CALLSTACK_EMAIL_DB_MAX_CONN_IDLE_TIME",
		cfg.MaxConnIdleTime,
	); err != nil {
		return PoolConfig{}, err
	}
	if cfg.ConnectTimeout, err = durationFromEnv(
		"CALLSTACK_EMAIL_DB_CONNECT_TIMEOUT",
		cfg.ConnectTimeout,
	); err != nil {
		return PoolConfig{}, err
	}
	if cfg.HealthCheckPeriod, err = durationFromEnv(
		"CALLSTACK_EMAIL_DB_HEALTH_CHECK_PERIOD",
		cfg.HealthCheckPeriod,
	); err != nil {
		return PoolConfig{}, err
	}
	if err := cfg.validate(); err != nil {
		return PoolConfig{}, err
	}
	return cfg, nil
}

// NewPoolFromEnv creates and verifies a PostgreSQL pool using process settings.
func NewPoolFromEnv(ctx context.Context) (*pgxpool.Pool, error) {
	cfg, err := PoolConfigFromEnv()
	if err != nil {
		return nil, err
	}
	return NewPool(ctx, cfg)
}

// NewPool creates a pgx pool and pings PostgreSQL before returning it. The caller
// owns the returned pool and must call Close during graceful shutdown.
func NewPool(ctx context.Context, cfg PoolConfig) (*pgxpool.Pool, error) {
	if ctx == nil {
		return nil, fmt.Errorf("database pool context must not be nil")
	}
	if err := cfg.validate(); err != nil {
		return nil, err
	}

	poolConfig, err := pgxpool.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse PostgreSQL connection configuration: %w", errInvalidDatabaseURL)
	}
	poolConfig.MaxConns = cfg.MaxConnections
	poolConfig.MinConns = cfg.MinConnections
	poolConfig.MaxConnLifetime = cfg.MaxConnLifetime
	poolConfig.MaxConnIdleTime = cfg.MaxConnIdleTime
	poolConfig.HealthCheckPeriod = cfg.HealthCheckPeriod
	poolConfig.ConnConfig.ConnectTimeout = cfg.ConnectTimeout

	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		return nil, fmt.Errorf("create PostgreSQL connection pool: %w", err)
	}

	pingCtx, cancel := context.WithTimeout(ctx, cfg.ConnectTimeout)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("verify PostgreSQL connection: %w", err)
	}

	return pool, nil
}

func (cfg PoolConfig) validate() error {
	if cfg.DatabaseURL == "" {
		return fmt.Errorf("CALLSTACK_EMAIL_DATABASE_URL is required")
	}
	if cfg.MaxConnections < 1 {
		return fmt.Errorf("maximum database connections must be at least 1")
	}
	if cfg.MinConnections < 0 || cfg.MinConnections > cfg.MaxConnections {
		return fmt.Errorf("minimum database connections must be between 0 and maximum connections")
	}
	if cfg.MaxConnLifetime <= 0 {
		return fmt.Errorf("maximum database connection lifetime must be positive")
	}
	if cfg.MaxConnIdleTime <= 0 {
		return fmt.Errorf("maximum database connection idle time must be positive")
	}
	if cfg.ConnectTimeout <= 0 {
		return fmt.Errorf("database connection timeout must be positive")
	}
	if cfg.HealthCheckPeriod <= 0 {
		return fmt.Errorf("database health check period must be positive")
	}
	return nil
}

func durationFromEnv(name string, fallback time.Duration) (time.Duration, error) {
	value := os.Getenv(name)
	if value == "" {
		return fallback, nil
	}
	parsed, err := time.ParseDuration(value)
	if err != nil {
		return 0, fmt.Errorf("parse %s: %w", name, err)
	}
	return parsed, nil
}
