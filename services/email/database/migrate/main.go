package database

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/nyambogahezron/core-stack/services/email/database/migrations"
)

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Getenv("CALLSTACK_EMAIL_DATABASE_URL")); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string, output io.Writer, databaseURL string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: go run ./database/migrate <up|down-one|down-all|version|force-version VERSION>")
	}
	if databaseURL == "" {
		return fmt.Errorf("CALLSTACK_EMAIL_DATABASE_URL is required")
	}

	command := args[0]
	if command == "force-version" {
		if len(args) != 2 {
			return fmt.Errorf("usage: go run ./database/migrate force-version VERSION")
		}
		version, err := strconv.Atoi(args[1])
		if err != nil {
			return fmt.Errorf("parse migration version: %w", err)
		}
		return withMigrator(databaseURL, func(m *migrate.Migrate) error {
			if err := m.Force(version); err != nil {
				return fmt.Errorf("force migration version: %w", err)
			}
			_, err := fmt.Fprintf(output, "forced migration version to %d\n", version)
			return err
		})
	}
	if len(args) != 1 {
		return fmt.Errorf("command %q does not accept additional arguments", command)
	}

	return withMigrator(databaseURL, func(m *migrate.Migrate) error {
		switch command {
		case "up":
			if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
				return fmt.Errorf("apply migrations: %w", err)
			}
			_, err := fmt.Fprintln(output, "migrations applied")
			return err
		case "down-one":
			if err := m.Steps(-1); err != nil {
				return fmt.Errorf("roll back one migration: %w", err)
			}
			_, err := fmt.Fprintln(output, "rolled back one migration")
			return err
		case "down-all":
			if err := m.Down(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
				return fmt.Errorf("roll back all migrations: %w", err)
			}
			_, err := fmt.Fprintln(output, "all migrations rolled back")
			return err
		case "version":
			version, dirty, err := m.Version()
			if err != nil {
				if errors.Is(err, migrate.ErrNilVersion) {
					_, writeErr := fmt.Fprintln(output, "no migrations have been applied")
					return writeErr
				}
				return fmt.Errorf("read migration version: %w", err)
			}
			_, err = fmt.Fprintf(output, "version=%d dirty=%t\n", version, dirty)
			return err
		default:
			return fmt.Errorf("unknown migration command %q; expected up, down-one, down-all, version, or force-version", command)
		}
	})
}

func withMigrator(databaseURL string, operation func(*migrate.Migrate) error) error {
	source, err := iofs.New(migrations.FS, ".")
	if err != nil {
		return fmt.Errorf("open embedded migrations: %w", err)
	}
	m, err := migrate.NewWithSourceInstance("iofs", source, databaseURL)
	if err != nil {
		return fmt.Errorf("initialize migration runner: %w", err)
	}

	operationErr := operation(m)
	sourceErr, databaseErr := m.Close()
	if operationErr != nil {
		return operationErr
	}
	if sourceErr != nil {
		return fmt.Errorf("close migration source: %w", sourceErr)
	}
	if databaseErr != nil {
		return fmt.Errorf("close migration database: %w", databaseErr)
	}
	return nil
}
