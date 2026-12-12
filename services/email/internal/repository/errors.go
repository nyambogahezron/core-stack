package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	domain "github.com/nyambogahezron/core-stack/services/email/internal/model"
)

func persistenceError(operation string, err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return fmt.Errorf("%s: %w", operation, err)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("%s: %w: %w", operation, domain.ErrNotFound, err)
	}

	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch {
		case pgErr.Code == "23505":
			return fmt.Errorf("%s: %w: %w", operation, domain.ErrConflict, err)
		case pgErr.Code == "23502" || pgErr.Code == "23503" ||
			pgErr.Code == "23514" || strings.HasPrefix(pgErr.Code, "22"):
			return fmt.Errorf("%s: %w: %w", operation, domain.ErrInvalidData, err)
		}
	}
	return fmt.Errorf("%s: %w: %w", operation, domain.ErrPersistence, err)
}
