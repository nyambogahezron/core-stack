package domain

import (
	"encoding/json"
	"time"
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
