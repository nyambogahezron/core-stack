package repository

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	domain "github.com/nyambogahezron/core-stack/services/email/internal/model"
)

func TestPersistenceErrorMapsAndPreservesCause(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want error
	}{
		{name: "not found", err: pgx.ErrNoRows, want: domain.ErrNotFound},
		{name: "unique constraint", err: &pgconn.PgError{Code: "23505"}, want: domain.ErrConflict},
		{name: "foreign key constraint", err: &pgconn.PgError{Code: "23503"}, want: domain.ErrInvalidData},
		{name: "other database error", err: errors.New("connection closed"), want: domain.ErrPersistence},
		{name: "context cancelled", err: context.Canceled, want: context.Canceled},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := persistenceError("test operation", tt.err)
			if !errors.Is(got, tt.want) {
				t.Fatalf("persistenceError() = %v, want errors.Is(_, %v)", got, tt.want)
			}
			if !errors.Is(got, tt.err) {
				t.Fatalf("persistenceError() = %v, original cause %v was not preserved", got, tt.err)
			}
		})
	}
}
