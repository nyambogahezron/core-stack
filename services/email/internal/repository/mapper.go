package repository

import (
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	db "github.com/nyambogahezron/core-stack/services/email/database/sqlc"
	domain "github.com/nyambogahezron/core-stack/services/email/internal/model"
)

func toDBID(id domain.ID) pgtype.UUID {
	return pgtype.UUID{Bytes: [16]byte(id), Valid: true}
}

func fromDBID(id pgtype.UUID) domain.ID {
	return domain.ID(id.Bytes)
}

func nullableDBID(id *domain.ID) pgtype.UUID {
	if id == nil {
		return pgtype.UUID{}
	}
	return toDBID(*id)
}

func fromNullableDBID(id pgtype.UUID) *domain.ID {
	if !id.Valid {
		return nil
	}
	value := fromDBID(id)
	return &value
}

func nullableText(value *string) pgtype.Text {
	if value == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *value, Valid: true}
}

func fromNullableText(value pgtype.Text) *string {
	if !value.Valid {
		return nil
	}
	result := value.String
	return &result
}

func nullableTime(value *time.Time) pgtype.Timestamptz {
	if value == nil {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: *value, Valid: true}
}

func fromNullableTime(value pgtype.Timestamptz) *time.Time {
	if !value.Valid {
		return nil
	}
	result := value.Time
	return &result
}

func fromNullableInt64(value pgtype.Int8) *int64 {
	if !value.Valid {
		return nil
	}
	result := value.Int64
	return &result
}

func toEmail(row db.EmailMessage) domain.Email {
	return domain.Email{
		ID:                  fromDBID(row.ID),
		ApplicationID:       fromDBID(row.ApplicationID),
		TemplateID:          fromNullableDBID(row.TemplateID),
		TemplateVersionID:   fromNullableDBID(row.TemplateVersionID),
		SenderName:          fromNullableText(row.SenderName),
		SenderEmail:         row.SenderEmail,
		Subject:             row.Subject,
		HTMLBody:            fromNullableText(row.HtmlBody),
		TextBody:            fromNullableText(row.TextBody),
		Metadata:            json.RawMessage(row.MessageMetadata),
		Priority:            row.Priority,
		Status:              domain.EmailStatus(row.Status),
		ScheduledAt:         row.ScheduledAt.Time,
		IdempotencyKey:      fromNullableText(row.IdempotencyKey),
		CreatedAt:           row.CreatedAt.Time,
		UpdatedAt:           row.UpdatedAt.Time,
		SentAt:              fromNullableTime(row.SentAt),
		CompletedAt:         fromNullableTime(row.CompletedAt),
		ProcessingStartedAt: fromNullableTime(row.ProcessingStartedAt),
		LeaseOwner:          fromNullableText(row.LeaseOwner),
		LeaseExpiresAt:      fromNullableTime(row.LeaseExpiresAt),
		NextRetryAt:         fromNullableTime(row.NextRetryAt),
		RetryCount:          row.RetryCount,
	}
}

func toRecipient(row db.EmailRecipient) domain.Recipient {
	return domain.Recipient{
		ID:                fromDBID(row.ID),
		EmailID:           fromDBID(row.EmailID),
		Type:              domain.RecipientType(row.RecipientType),
		EmailAddress:      row.EmailAddress,
		DisplayName:       fromNullableText(row.DisplayName),
		Status:            domain.RecipientStatus(row.Status),
		ProviderMessageID: fromNullableText(row.ProviderMessageID),
		ErrorMessage:      fromNullableText(row.ErrorMessage),
		DeliveredAt:       fromNullableTime(row.DeliveredAt),
		CreatedAt:         row.CreatedAt.Time,
		UpdatedAt:         row.UpdatedAt.Time,
	}
}

func toTemplate(row db.EmailTemplate) domain.EmailTemplate {
	return domain.EmailTemplate{
		ID:             fromDBID(row.ID),
		ApplicationID:  fromDBID(row.ApplicationID),
		Name:           row.Name,
		Key:            row.Key,
		Active:         row.Active,
		CurrentVersion: row.CurrentVersion,
		CreatedAt:      row.CreatedAt.Time,
		UpdatedAt:      row.UpdatedAt.Time,
	}
}

func toTemplateVersion(row db.EmailTemplateVersion) domain.EmailTemplateVersion {
	return domain.EmailTemplateVersion{
		ID:                  fromDBID(row.ID),
		TemplateID:          fromDBID(row.TemplateID),
		Version:             row.Version,
		SubjectTemplate:     row.SubjectTemplate,
		HTMLTemplate:        fromNullableText(row.HtmlTemplate),
		TextTemplate:        fromNullableText(row.TextTemplate),
		VariableDefinitions: json.RawMessage(row.VariableDefinitions),
		CreatedAt:           row.CreatedAt.Time,
	}
}

func toProvider(row db.ProviderConfig) domain.ProviderConfig {
	return domain.ProviderConfig{
		ID:              fromDBID(row.ID),
		ApplicationID:   fromNullableDBID(row.ApplicationID),
		Name:            row.Name,
		ProviderType:    row.ProviderType,
		Metadata:        json.RawMessage(row.ConfigMetadata),
		SecretReference: fromNullableText(row.SecretReference),
		Active:          row.Active,
		Default:         row.IsDefault,
		CreatedAt:       row.CreatedAt.Time,
		UpdatedAt:       row.UpdatedAt.Time,
	}
}

func toDeliveryAttempt(row db.DeliveryAttempt) domain.DeliveryAttempt {
	return domain.DeliveryAttempt{
		ID:                      fromDBID(row.ID),
		EmailID:                 fromDBID(row.EmailID),
		ProviderConfigID:        fromNullableDBID(row.ProviderConfigID),
		AttemptNumber:           row.AttemptNumber,
		Status:                  domain.DeliveryAttemptStatus(row.Status),
		ProviderMessageID:       fromNullableText(row.ProviderMessageID),
		ProviderResponseCode:    fromNullableText(row.ProviderResponseCode),
		ProviderResponseDetails: json.RawMessage(row.ProviderResponseDetails),
		ErrorClassification:     fromNullableText(row.ErrorClassification),
		ErrorMessage:            fromNullableText(row.ErrorMessage),
		AttemptAt:               row.AttemptAt.Time,
		CompletedAt:             fromNullableTime(row.CompletedAt),
		NextRetryAt:             fromNullableTime(row.NextRetryAt),
	}
}

func toAttachment(row db.EmailAttachment) domain.Attachment {
	return domain.Attachment{
		ID:            fromDBID(row.ID),
		EmailID:       fromDBID(row.EmailID),
		FileID:        fromDBID(row.FileID),
		Filename:      row.Filename,
		MIMEType:      fromNullableText(row.MimeType),
		FileSizeBytes: fromNullableInt64(row.FileSizeBytes),
		CreatedAt:     row.CreatedAt.Time,
	}
}

func toEvent(row db.EmailEvent) domain.EmailEvent {
	return domain.EmailEvent{
		ID:            fromDBID(row.ID),
		EmailID:       fromDBID(row.EmailID),
		ApplicationID: fromDBID(row.ApplicationID),
		Type:          row.EventType,
		Data:          json.RawMessage(row.EventData),
		OccurredAt:    row.OccurredAt.Time,
	}
}

func rawJSONOrEmpty(value json.RawMessage) []byte {
	if len(value) == 0 {
		return []byte("{}")
	}
	return []byte(value)
}
