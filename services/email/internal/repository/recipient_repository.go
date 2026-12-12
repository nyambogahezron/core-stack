package repository

import (
	"context"

	"github.com/jackc/pgx/v5/pgtype"
	db "github.com/nyambogahezron/core-stack/services/email/database/sqlc"
	domain "github.com/nyambogahezron/core-stack/services/email/internal/model"
)

type recipientRepository struct {
	queries *db.Queries
}

func (r *recipientRepository) Add(
	ctx context.Context,
	applicationID domain.ID,
	recipient domain.Recipient,
) (domain.Recipient, error) {
	row, err := r.queries.AddEmailRecipientForApplication(ctx, db.AddEmailRecipientForApplicationParams{
		RecipientType: string(recipient.Type),
		EmailAddress:  recipient.EmailAddress,
		DisplayName:   nullableText(recipient.DisplayName),
		Status:        nullableStatus(string(recipient.Status)),
		EmailID:       toDBID(recipient.EmailID),
		ApplicationID: toDBID(applicationID),
	})
	if err != nil {
		return domain.Recipient{}, persistenceError("add email recipient", err)
	}
	return toRecipient(row), nil
}

func (r *recipientRepository) List(
	ctx context.Context,
	applicationID, emailID domain.ID,
) ([]domain.Recipient, error) {
	rows, err := r.queries.ListEmailRecipients(ctx, db.ListEmailRecipientsParams{
		EmailID:       toDBID(emailID),
		ApplicationID: toDBID(applicationID),
	})
	if err != nil {
		return nil, persistenceError("list email recipients", err)
	}
	recipients := make([]domain.Recipient, len(rows))
	for i := range rows {
		recipients[i] = toRecipient(rows[i])
	}
	return recipients, nil
}

func (r *recipientRepository) GetDeliveryDetails(
	ctx context.Context,
	applicationID, emailID, recipientID domain.ID,
) (domain.Recipient, error) {
	row, err := r.queries.GetRecipientDeliveryDetails(ctx, db.GetRecipientDeliveryDetailsParams{
		ID:            toDBID(recipientID),
		EmailID:       toDBID(emailID),
		ApplicationID: toDBID(applicationID),
	})
	if err != nil {
		return domain.Recipient{}, persistenceError("get recipient delivery details", err)
	}
	return toRecipient(row), nil
}

func (r *recipientRepository) UpdateStatus(
	ctx context.Context,
	applicationID, recipientID domain.ID,
	status domain.RecipientStatus,
	providerMessageID, errorMessage *string,
) error {
	affected, err := r.queries.UpdateRecipientDeliveryStatus(ctx, db.UpdateRecipientDeliveryStatusParams{
		Status:            string(status),
		ProviderMessageID: nullableText(providerMessageID),
		ErrorMessage:      nullableText(errorMessage),
		ID:                toDBID(recipientID),
		ApplicationID:     toDBID(applicationID),
	})
	return requireRowsAffected("update recipient status", affected, err)
}

func nullableStatus(value string) pgtype.Text {
	if value == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: value, Valid: true}
}
