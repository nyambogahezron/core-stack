package service

import (
	"encoding/json"
	"time"

	domain "github.com/nyambogahezron/core-stack/services/email/internal/model"
)

type RecipientInput struct {
	Type         domain.RecipientType
	EmailAddress string
	DisplayName  *string
}

type AttachmentInput struct {
	FileID        domain.ID
	Filename      string
	MIMEType      *string
	FileSizeBytes *int64
}

type CreateEmailCommand struct {
	ApplicationID     domain.ID
	SenderName        *string
	SenderEmail       string
	Recipients        []RecipientInput
	Subject           string
	HTMLBody          *string
	TextBody          *string
	TemplateKey       *string
	TemplateVariables map[string]any
	Metadata          json.RawMessage
	Priority          int16
	IdempotencyKey    *string
	ScheduledAt       *time.Time
	Attachments       []AttachmentInput
}

type ListEmailsCommand struct {
	ApplicationID domain.ID
	Status        *domain.EmailStatus
	CreatedFrom   *time.Time
	CreatedTo     *time.Time
	Recipient     *string
	Limit         int32
	Offset        int32
}
