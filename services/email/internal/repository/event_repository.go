package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	db "github.com/nyambogahezron/core-stack/services/email/database/sqlc"
	domain "github.com/nyambogahezron/core-stack/services/email/internal/model"
)

type eventRepository struct {
	queries *db.Queries
}

func (r *eventRepository) Record(ctx context.Context, event domain.EmailEvent) (domain.EmailEvent, error) {
	occurredAt := nullableTime(&event.OccurredAt)
	if event.OccurredAt.IsZero() {
		occurredAt = pgtype.Timestamptz{}
	}
	row, err := r.queries.RecordEmailEvent(ctx, db.RecordEmailEventParams{
		EventType:     event.Type,
		EventData:     rawJSONOrEmpty(event.Data),
		OccurredAt:    occurredAt,
		EmailID:       toDBID(event.EmailID),
		ApplicationID: toDBID(event.ApplicationID),
	})
	if err != nil {
		return domain.EmailEvent{}, persistenceError("record email event", err)
	}
	return toEvent(row), nil
}

func (r *eventRepository) List(
	ctx context.Context,
	applicationID, emailID domain.ID,
) ([]domain.EmailEvent, error) {
	rows, err := r.queries.ListEmailEvents(ctx, db.ListEmailEventsParams{
		EmailID:       toDBID(emailID),
		ApplicationID: toDBID(applicationID),
	})
	if err != nil {
		return nil, persistenceError("list email events", err)
	}
	events := make([]domain.EmailEvent, len(rows))
	for i := range rows {
		events[i] = toEvent(rows[i])
	}
	return events, nil
}

func (r *eventRepository) ListRecent(
	ctx context.Context,
	applicationID domain.ID,
	since time.Time,
	limit int32,
) ([]domain.EmailEvent, error) {
	if limit < 1 || limit > 1000 {
		return nil, fmt.Errorf("list recent email events: %w", domain.ErrInvalidArgument)
	}
	rows, err := r.queries.ListRecentApplicationEmailEvents(ctx, db.ListRecentApplicationEmailEventsParams{
		ApplicationID: toDBID(applicationID),
		Since:         pgtype.Timestamptz{Time: since, Valid: true},
		LimitCount:    limit,
	})
	if err != nil {
		return nil, persistenceError("list recent email events", err)
	}
	events := make([]domain.EmailEvent, len(rows))
	for i := range rows {
		events[i] = toEvent(rows[i])
	}
	return events, nil
}
