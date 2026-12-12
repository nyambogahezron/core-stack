package domain

import (
	"context"
	"encoding/json"
	"time"
)

type EmailRepository interface {
	Create(context.Context, Email) (Email, error)
	Get(context.Context, ID, ID) (Email, error)
	GetByIdempotencyKey(context.Context, ID, string) (Email, error)
	List(context.Context, EmailListFilter) ([]Email, error)
	ListRetryEligible(context.Context, ID, int32) ([]Email, error)
	GetDetails(context.Context, ID, ID) (EmailDetails, error)
	UpdateStatus(context.Context, ID, ID, EmailStatus) error
	CancelIfStatus(context.Context, ID, ID, EmailStatus) error
	UpdateSchedule(context.Context, ID, ID, time.Time) error
	CountByStatus(context.Context, ID) (map[EmailStatus]int64, error)
}

type RecipientRepository interface {
	Add(context.Context, ID, Recipient) (Recipient, error)
	List(context.Context, ID, ID) ([]Recipient, error)
	GetDeliveryDetails(context.Context, ID, ID, ID) (Recipient, error)
	UpdateStatus(context.Context, ID, ID, RecipientStatus, *string, *string) error
}

type TemplateRepository interface {
	Create(context.Context, EmailTemplate) (EmailTemplate, error)
	CreateVersion(context.Context, ID, ID, EmailTemplateVersion) (EmailTemplateVersion, error)
	Get(context.Context, ID, ID) (EmailTemplate, error)
	GetByKey(context.Context, ID, string) (EmailTemplate, error)
	List(context.Context, ID) ([]EmailTemplate, error)
	GetVersion(context.Context, ID, ID, int32) (EmailTemplateVersion, error)
	UpdateName(context.Context, ID, ID, string) error
	SetActive(context.Context, ID, ID, bool) error
}

type ProviderRepository interface {
	Create(context.Context, ProviderConfig) (ProviderConfig, error)
	Get(context.Context, ID, ID) (ProviderConfig, error)
	ListActive(context.Context, ID) ([]ProviderConfig, error)
	GetDefault(context.Context, ID) (ProviderConfig, error)
	UpdateMetadata(context.Context, ID, ID, json.RawMessage, *string) error
	SetActive(context.Context, ID, ID, bool) error
}

type DeliveryAttemptRepository interface {
	Create(context.Context, ID, DeliveryAttempt) (DeliveryAttempt, error)
	List(context.Context, ID, ID) ([]DeliveryAttempt, error)
	GetLatest(context.Context, ID, ID) (DeliveryAttempt, error)
	UpdateResult(context.Context, ID, DeliveryAttempt) error
}

type AttachmentRepository interface {
	Add(context.Context, ID, Attachment) (Attachment, error)
	List(context.Context, ID, ID) ([]Attachment, error)
	Remove(context.Context, ID, ID, ID) error
}

type EventRepository interface {
	Record(context.Context, EmailEvent) (EmailEvent, error)
	List(context.Context, ID, ID) ([]EmailEvent, error)
	ListRecent(context.Context, ID, time.Time, int32) ([]EmailEvent, error)
}

type UnitOfWork interface {
	Emails() EmailRepository
	Recipients() RecipientRepository
	Templates() TemplateRepository
	Providers() ProviderRepository
	DeliveryAttempts() DeliveryAttemptRepository
	Attachments() AttachmentRepository
	Events() EventRepository
}

type Transactor interface {
	WithinTransaction(context.Context, func(UnitOfWork) error) error
}
