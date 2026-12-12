package repository

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	db "github.com/nyambogahezron/core-stack/services/email/database/sqlc"
	domain "github.com/nyambogahezron/core-stack/services/email/internal/model"
)

type Transactor struct {
	pool *pgxpool.Pool
}

func NewTransactor(pool *pgxpool.Pool) (*Transactor, error) {
	if pool == nil {
		return nil, errors.New("PostgreSQL pool is required")
	}
	return &Transactor{pool: pool}, nil
}

func (t *Transactor) WithinTransaction(ctx context.Context, fn func(domain.UnitOfWork) error) (returnErr error) {
	if ctx == nil {
		return errors.New("transaction context is required")
	}
	if fn == nil {
		return errors.New("transaction callback is required")
	}

	tx, err := t.pool.Begin(ctx)
	if err != nil {
		return persistenceError("begin transaction", err)
	}

	committed := false
	defer func() {
		if committed {
			return
		}
		rollbackCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := tx.Rollback(rollbackCtx); err != nil && !errors.Is(err, pgx.ErrTxClosed) {
			rollbackErr := persistenceError("rollback transaction", err)
			if returnErr == nil {
				returnErr = rollbackErr
			} else {
				returnErr = errors.Join(returnErr, rollbackErr)
			}
		}
	}()

	if err := fn(newRepositories(db.New(tx), true)); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return persistenceError("commit transaction", err)
	}
	committed = true
	return nil
}

var _ domain.Transactor = (*Transactor)(nil)
