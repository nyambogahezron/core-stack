package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	db "github.com/nyambogahezron/core-stack/services/email/database/sqlc"
)

func dbID(id ID) pgtype.UUID {
	return pgtype.UUID{Bytes: [16]byte(id), Valid: true}
}

func nullableDBID(id *ID) pgtype.UUID {
	if id == nil {
		return pgtype.UUID{}
	}
	return dbID(*id)
}

func idFromDB(id pgtype.UUID) ID { return ID(id.Bytes) }

func nullableText(value *string) pgtype.Text {
	if value == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *value, Valid: true}
}

func textValue(value string) pgtype.Text { return pgtype.Text{String: value, Valid: true} }

func textFromStatus(value *EmailStatus) pgtype.Text {
	if value == nil {
		return pgtype.Text{}
	}
	return textValue(string(*value))
}

func textFromDB(value pgtype.Text) *string {
	if !value.Valid {
		return nil
	}
	result := value.String
	return &result
}

func nullableInt64(value *int64) pgtype.Int8 {
	if value == nil {
		return pgtype.Int8{}
	}
	return pgtype.Int8{Int64: *value, Valid: true}
}

func int64FromDB(value pgtype.Int8) *int64 {
	if !value.Valid {
		return nil
	}
	result := value.Int64
	return &result
}

func nullableTime(value *time.Time) pgtype.Timestamptz {
	if value == nil {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: *value, Valid: true}
}

func timeFromDB(value pgtype.Timestamptz) *time.Time {
	if !value.Valid {
		return nil
	}
	result := value.Time
	return &result
}

func emailToCreateParams(email Email) db.CreateEmailParams {
	var metadata, priority, status, scheduledAt interface{}
	if email.Metadata != nil {
		metadata = []byte(email.Metadata)
	}
	if email.Priority != 0 {
		priority = email.Priority
	}
	if email.Status != "" {
		status = string(email.Status)
	}
	if !email.ScheduledAt.IsZero() {
		scheduledAt = email.ScheduledAt
	}
	return db.CreateEmailParams{
		ApplicationID: dbID(email.ApplicationID), TemplateID: nullableDBID(email.TemplateID),
		TemplateVersionID: nullableDBID(email.TemplateVersionID), SenderName: nullableText(email.SenderName),
		SenderEmail: email.SenderEmail, Subject: email.Subject, HtmlBody: nullableText(email.HTMLBody),
		TextBody: nullableText(email.TextBody), MessageMetadata: metadata, Priority: priority,
		Status: status, ScheduledAt: scheduledAt, IdempotencyKey: nullableText(email.IdempotencyKey),
	}
}

func emailFromDB(row db.EmailMessage) Email {
	return Email{
		ID: idFromDB(row.ID), ApplicationID: idFromDB(row.ApplicationID),
		TemplateID: idPointerFromDB(row.TemplateID), TemplateVersionID: idPointerFromDB(row.TemplateVersionID),
		SenderName: textFromDB(row.SenderName), SenderEmail: row.SenderEmail, Subject: row.Subject,
		HTMLBody: textFromDB(row.HtmlBody), TextBody: textFromDB(row.TextBody),
		Metadata: json.RawMessage(row.MessageMetadata), Priority: row.Priority,
		Status: EmailStatus(row.Status), ScheduledAt: row.ScheduledAt.Time,
		IdempotencyKey: textFromDB(row.IdempotencyKey), CreatedAt: row.CreatedAt.Time,
		UpdatedAt: row.UpdatedAt.Time, SentAt: timeFromDB(row.SentAt),
		CompletedAt: timeFromDB(row.CompletedAt), ProcessingStartedAt: timeFromDB(row.ProcessingStartedAt),
		LeaseOwner: textFromDB(row.LeaseOwner), LeaseExpiresAt: timeFromDB(row.LeaseExpiresAt),
		NextRetryAt: timeFromDB(row.NextRetryAt), RetryCount: row.RetryCount,
	}
}

func idPointerFromDB(value pgtype.UUID) *ID {
	if !value.Valid {
		return nil
	}
	result := idFromDB(value)
	return &result
}

func recipientFromDB(row db.EmailRecipient) Recipient {
	return Recipient{
		ID: idFromDB(row.ID), EmailID: idFromDB(row.EmailID), Type: RecipientType(row.RecipientType),
		EmailAddress: row.EmailAddress, DisplayName: textFromDB(row.DisplayName),
		Status: RecipientStatus(row.Status), ProviderMessageID: textFromDB(row.ProviderMessageID),
		ErrorMessage: textFromDB(row.ErrorMessage), DeliveredAt: timeFromDB(row.DeliveredAt),
		CreatedAt: row.CreatedAt.Time, UpdatedAt: row.UpdatedAt.Time,
	}
}

func attachmentFromDB(row db.EmailAttachment) Attachment {
	return Attachment{
		ID: idFromDB(row.ID), EmailID: idFromDB(row.EmailID), FileID: idFromDB(row.FileID),
		Filename: row.Filename, MIMEType: textFromDB(row.MimeType),
		FileSizeBytes: int64FromDB(row.FileSizeBytes), CreatedAt: row.CreatedAt.Time,
	}
}

func eventFromDB(row db.EmailEvent) EmailEvent {
	return EmailEvent{
		ID: idFromDB(row.ID), EmailID: idFromDB(row.EmailID),
		ApplicationID: idFromDB(row.ApplicationID), Type: row.EventType,
		Data: json.RawMessage(row.EventData), OccurredAt: row.OccurredAt.Time,
	}
}

func templateFromDB(row db.EmailTemplate) EmailTemplate {
	return EmailTemplate{
		ID: idFromDB(row.ID), ApplicationID: idFromDB(row.ApplicationID),
		Name: row.Name, Key: row.Key, Active: row.Active,
		CurrentVersion: row.CurrentVersion, CreatedAt: row.CreatedAt.Time, UpdatedAt: row.UpdatedAt.Time,
	}
}

func templateVersionFromDB(row db.EmailTemplateVersion) EmailTemplateVersion {
	return EmailTemplateVersion{
		ID: idFromDB(row.ID), TemplateID: idFromDB(row.TemplateID), Version: row.Version,
		SubjectTemplate: row.SubjectTemplate, HTMLTemplate: textFromDB(row.HtmlTemplate),
		TextTemplate: textFromDB(row.TextTemplate), VariableDefinitions: json.RawMessage(row.VariableDefinitions),
		CreatedAt: row.CreatedAt.Time,
	}
}

func (s *Service) getEmail(ctx context.Context, queries *db.Queries, applicationID, emailID ID) (Email, error) {
	row, err := queries.GetEmailByID(ctx, db.GetEmailByIDParams{ID: dbID(emailID), ApplicationID: dbID(applicationID)})
	if err != nil {
		return Email{}, persistenceError("get email", err)
	}
	return emailFromDB(row), nil
}

func (s *Service) listRecipients(ctx context.Context, queries *db.Queries, applicationID, emailID ID) ([]Recipient, error) {
	rows, err := queries.ListEmailRecipients(ctx, db.ListEmailRecipientsParams{
		EmailID: dbID(emailID), ApplicationID: dbID(applicationID),
	})
	if err != nil {
		return nil, persistenceError("list email recipients", err)
	}
	recipients := make([]Recipient, len(rows))
	for i := range rows {
		recipients[i] = recipientFromDB(rows[i])
	}
	return recipients, nil
}

func persistenceError(operation string, err error) error {
	if err == nil {
		return nil
	}
	var pgError *pgconn.PgError
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return fmt.Errorf("%s: %w: %w", operation, ErrNotFound, err)
	case errors.As(err, &pgError) && pgError.Code == "23505":
		return fmt.Errorf("%s: %w: %w", operation, ErrConflict, err)
	case errors.As(err, &pgError) && (pgError.Code == "23502" || pgError.Code == "23503" ||
		pgError.Code == "23514" || strings.HasPrefix(pgError.Code, "22")):
		return fmt.Errorf("%s: %w: %w", operation, ErrInvalidData, err)
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return fmt.Errorf("%s: %w", operation, err)
	default:
		return fmt.Errorf("%s: %w: %w", operation, ErrPersistence, err)
	}
}
