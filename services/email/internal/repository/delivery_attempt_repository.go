package repository

import (
	"context"

	"github.com/jackc/pgx/v5/pgtype"
	db "github.com/nyambogahezron/core-stack/services/email/database/sqlc"
	domain "github.com/nyambogahezron/core-stack/services/email/internal/model"
)

type deliveryAttemptRepository struct {
	queries *db.Queries
}

func (r *deliveryAttemptRepository) Create(
	ctx context.Context,
	applicationID domain.ID,
	attempt domain.DeliveryAttempt,
) (domain.DeliveryAttempt, error) {
	var attemptAt pgtype.Timestamptz
	if !attempt.AttemptAt.IsZero() {
		attemptAt = pgtype.Timestamptz{Time: attempt.AttemptAt, Valid: true}
	}
	row, err := r.queries.CreateDeliveryAttemptForApplication(ctx, db.CreateDeliveryAttemptForApplicationParams{
		ProviderConfigID:        nullableDBID(attempt.ProviderConfigID),
		AttemptNumber:           attempt.AttemptNumber,
		Status:                  nullableStatus(string(attempt.Status)),
		ProviderMessageID:       nullableText(attempt.ProviderMessageID),
		ProviderResponseCode:    nullableText(attempt.ProviderResponseCode),
		ProviderResponseDetails: rawJSONOrEmpty(attempt.ProviderResponseDetails),
		ErrorClassification:     nullableText(attempt.ErrorClassification),
		ErrorMessage:            nullableText(attempt.ErrorMessage),
		AttemptAt:               attemptAt,
		NextRetryAt:             nullableTime(attempt.NextRetryAt),
		EmailID:                 toDBID(attempt.EmailID),
		ApplicationID:           toDBID(applicationID),
	})
	if err != nil {
		return domain.DeliveryAttempt{}, persistenceError("create delivery attempt", err)
	}
	return toDeliveryAttempt(row), nil
}

func (r *deliveryAttemptRepository) List(
	ctx context.Context,
	applicationID, emailID domain.ID,
) ([]domain.DeliveryAttempt, error) {
	rows, err := r.queries.ListDeliveryAttempts(ctx, db.ListDeliveryAttemptsParams{
		EmailID:       toDBID(emailID),
		ApplicationID: toDBID(applicationID),
	})
	if err != nil {
		return nil, persistenceError("list delivery attempts", err)
	}
	attempts := make([]domain.DeliveryAttempt, len(rows))
	for i := range rows {
		attempts[i] = toDeliveryAttempt(rows[i])
	}
	return attempts, nil
}

func (r *deliveryAttemptRepository) GetLatest(
	ctx context.Context,
	applicationID, emailID domain.ID,
) (domain.DeliveryAttempt, error) {
	row, err := r.queries.GetLatestDeliveryAttempt(ctx, db.GetLatestDeliveryAttemptParams{
		EmailID:       toDBID(emailID),
		ApplicationID: toDBID(applicationID),
	})
	if err != nil {
		return domain.DeliveryAttempt{}, persistenceError("get latest delivery attempt", err)
	}
	return toDeliveryAttempt(row), nil
}

func (r *deliveryAttemptRepository) UpdateResult(
	ctx context.Context,
	applicationID domain.ID,
	attempt domain.DeliveryAttempt,
) error {
	affected, err := r.queries.UpdateDeliveryAttemptResult(ctx, db.UpdateDeliveryAttemptResultParams{
		Status:                  string(attempt.Status),
		ProviderMessageID:       nullableText(attempt.ProviderMessageID),
		ProviderResponseCode:    nullableText(attempt.ProviderResponseCode),
		ProviderResponseDetails: attempt.ProviderResponseDetails,
		ErrorClassification:     nullableText(attempt.ErrorClassification),
		ErrorMessage:            nullableText(attempt.ErrorMessage),
		CompletedAt:             nullableTime(attempt.CompletedAt),
		NextRetryAt:             nullableTime(attempt.NextRetryAt),
		ID:                      toDBID(attempt.ID),
		ApplicationID:           toDBID(applicationID),
	})
	return requireRowsAffected("update delivery attempt result", affected, err)
}
