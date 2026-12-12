package service

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/nyambogahezron/core-stack/services/email/internal/validation"
)

type ID [16]byte

type EmailStatus string

const (
	EmailStatusDraft          EmailStatus = "draft"
	EmailStatusQueued         EmailStatus = "queued"
	EmailStatusProcessing     EmailStatus = "processing"
	EmailStatusSent           EmailStatus = "sent"
	EmailStatusDelivered      EmailStatus = "delivered"
	EmailStatusFailed         EmailStatus = "failed"
	EmailStatusRetryScheduled EmailStatus = "retry_scheduled"
	EmailStatusCancelled      EmailStatus = "cancelled"
)

func (s EmailStatus) IsValid() bool {
	switch s {
	case EmailStatusDraft, EmailStatusQueued, EmailStatusProcessing, EmailStatusSent,
		EmailStatusDelivered, EmailStatusFailed, EmailStatusRetryScheduled, EmailStatusCancelled:
		return true
	default:
		return false
	}
}

type RecipientType string

const (
	RecipientTypeTo  RecipientType = "to"
	RecipientTypeCC  RecipientType = "cc"
	RecipientTypeBCC RecipientType = "bcc"
)

type RecipientStatus string

const (
	RecipientStatusPending    RecipientStatus = "pending"
	RecipientStatusQueued     RecipientStatus = "queued"
	RecipientStatusProcessing RecipientStatus = "processing"
	RecipientStatusSent       RecipientStatus = "sent"
	RecipientStatusDelivered  RecipientStatus = "delivered"
	RecipientStatusBounced    RecipientStatus = "bounced"
	RecipientStatusFailed     RecipientStatus = "failed"
)

type DeliveryAttemptStatus string

const (
	DeliveryAttemptStatusQueued         DeliveryAttemptStatus = "queued"
	DeliveryAttemptStatusProcessing     DeliveryAttemptStatus = "processing"
	DeliveryAttemptStatusSucceeded      DeliveryAttemptStatus = "succeeded"
	DeliveryAttemptStatusFailed         DeliveryAttemptStatus = "failed"
	DeliveryAttemptStatusBounced        DeliveryAttemptStatus = "bounced"
	DeliveryAttemptStatusRetryScheduled DeliveryAttemptStatus = "retry_scheduled"
)

type Email struct {
	ID                  ID
	ApplicationID       ID
	TemplateID          *ID
	TemplateVersionID   *ID
	SenderName          *string
	SenderEmail         string
	Subject             string
	HTMLBody            *string
	TextBody            *string
	Metadata            json.RawMessage
	Priority            int16
	Status              EmailStatus
	ScheduledAt         time.Time
	IdempotencyKey      *string
	CreatedAt           time.Time
	UpdatedAt           time.Time
	SentAt              *time.Time
	CompletedAt         *time.Time
	ProcessingStartedAt *time.Time
	LeaseOwner          *string
	LeaseExpiresAt      *time.Time
	NextRetryAt         *time.Time
	RetryCount          int32
}

type EmailListFilter struct {
	ApplicationID ID
	Status        *EmailStatus
	CreatedFrom   *time.Time
	CreatedTo     *time.Time
	Recipient     *string
	Limit         int32
	Offset        int32
}

type EmailDetails struct {
	Email      Email
	Recipients []Recipient
}

type Recipient struct {
	ID                ID
	EmailID           ID
	Type              RecipientType
	EmailAddress      string
	DisplayName       *string
	Status            RecipientStatus
	ProviderMessageID *string
	ErrorMessage      *string
	DeliveredAt       *time.Time
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

type EmailTemplate struct {
	ID             ID
	ApplicationID  ID
	Name           string
	Key            string
	Active         bool
	CurrentVersion int32
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

type EmailTemplateVersion struct {
	ID                  ID
	TemplateID          ID
	Version             int32
	SubjectTemplate     string
	HTMLTemplate        *string
	TextTemplate        *string
	VariableDefinitions json.RawMessage
	CreatedAt           time.Time
}

type ProviderConfig struct {
	ID              ID
	ApplicationID   *ID
	Name            string
	ProviderType    string
	Metadata        json.RawMessage
	SecretReference *string
	Active          bool
	Default         bool
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

type DeliveryAttempt struct {
	ID                      ID
	EmailID                 ID
	ProviderConfigID        *ID
	AttemptNumber           int32
	Status                  DeliveryAttemptStatus
	ProviderMessageID       *string
	ProviderResponseCode    *string
	ProviderResponseDetails json.RawMessage
	ErrorClassification     *string
	ErrorMessage            *string
	AttemptAt               time.Time
	CompletedAt             *time.Time
	NextRetryAt             *time.Time
}

type Attachment struct {
	ID            ID
	EmailID       ID
	FileID        ID
	Filename      string
	MIMEType      *string
	FileSizeBytes *int64
	CreatedAt     time.Time
}

type EmailEvent struct {
	ID            ID
	EmailID       ID
	ApplicationID ID
	Type          string
	Data          json.RawMessage
	OccurredAt    time.Time
}

var (
	ErrNotFound                 = errors.New("record not found")
	ErrConflict                 = errors.New("record conflict")
	ErrInvalidData              = errors.New("invalid persistence data")
	ErrInvalidArgument          = validation.ErrInvalidArgument
	ErrPersistence              = errors.New("persistence failure")
	ErrInvalidEmail             = validation.ErrInvalidEmail
	ErrInvalidRecipient         = validation.ErrInvalidRecipient
	ErrInvalidAttachment        = validation.ErrInvalidAttachment
	ErrInvalidTemplate          = validation.ErrInvalidTemplate
	ErrInvalidTemplateVariables = validation.ErrInvalidTemplateVariables
	ErrEmailNotFound            = errors.New("email not found")
	ErrTemplateNotFound         = errors.New("email template not found")
	ErrTemplateInactive         = errors.New("email template is inactive")
	ErrTemplateRendererRequired = errors.New("template renderer is required")
	ErrTemplateRender           = errors.New("template rendering failed")
	ErrIdempotencyConflict      = errors.New("idempotency key was reused with different request data")
	ErrApplicationMismatch      = errors.New("application ownership mismatch")
	ErrInvalidEmailStatus       = errors.New("invalid email status transition")
	ErrEmailStateConflict       = errors.New("email status changed concurrently")
)

func (email Email) CanTransitionTo(next EmailStatus) bool {
	switch email.Status {
	case EmailStatusDraft:
		return next == EmailStatusQueued || next == EmailStatusCancelled
	case EmailStatusQueued:
		return next == EmailStatusProcessing || next == EmailStatusCancelled
	case EmailStatusProcessing:
		return next == EmailStatusSent || next == EmailStatusFailed || next == EmailStatusRetryScheduled
	case EmailStatusSent:
		return next == EmailStatusDelivered || next == EmailStatusFailed
	case EmailStatusRetryScheduled:
		return next == EmailStatusProcessing || next == EmailStatusCancelled
	default:
		return false
	}
}

func (email *Email) TransitionTo(next EmailStatus) error {
	if email == nil || !email.CanTransitionTo(next) {
		return ErrInvalidEmailStatus
	}
	email.Status = next
	return nil
}

type RecipientInput struct {
	Type         RecipientType
	EmailAddress string
	DisplayName  *string
}

type AttachmentInput struct {
	FileID        ID
	Filename      string
	MIMEType      *string
	FileSizeBytes *int64
}

type CreateEmailCommand struct {
	ApplicationID     ID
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
	ApplicationID ID
	Status        *EmailStatus
	CreatedFrom   *time.Time
	CreatedTo     *time.Time
	Recipient     *string
	Limit         int32
	Offset        int32
}

type CreateEmailResult struct {
	Email       Email
	Recipients  []Recipient
	Attachments []Attachment
	Replayed    bool
}

type RenderedContent struct {
	Subject  string
	HTMLBody *string
	TextBody *string
}

type ResolvedTemplate struct {
	Template EmailTemplate
	Version  EmailTemplateVersion
	Content  RenderedContent
}

type TemplateRenderer interface {
	Render(context.Context, EmailTemplateVersion, map[string]any) (RenderedContent, error)
}

type EmailApplication interface {
	CreateEmail(context.Context, CreateEmailCommand) (CreateEmailResult, error)
	GetEmail(context.Context, ID, ID) (EmailDetails, error)
	GetEmailEvents(context.Context, ID, ID) ([]EmailEvent, error)
	ListEmails(context.Context, ListEmailsCommand) ([]Email, error)
	CancelEmail(context.Context, ID, ID) (Email, error)
}
