package service

import (
	"context"
	"errors"
	"time"

	domain "github.com/nyambogahezron/core-stack/services/email/internal/model"
)

type EmailReader interface {
	GetByIdempotencyKey(context.Context, domain.ID, string) (domain.Email, error)
	GetDetails(context.Context, domain.ID, domain.ID) (domain.EmailDetails, error)
	List(context.Context, domain.EmailListFilter) ([]domain.Email, error)
}

type TemplateReader interface {
	GetByKey(context.Context, domain.ID, string) (domain.EmailTemplate, error)
	GetVersion(context.Context, domain.ID, domain.ID, int32) (domain.EmailTemplateVersion, error)
}

type AttachmentReader interface {
	List(context.Context, domain.ID, domain.ID) ([]domain.Attachment, error)
}

type EventReader interface {
	List(context.Context, domain.ID, domain.ID) ([]domain.EmailEvent, error)
}

type EmailWriter interface {
	Create(context.Context, domain.Email) (domain.Email, error)
	Get(context.Context, domain.ID, domain.ID) (domain.Email, error)
	CancelIfStatus(context.Context, domain.ID, domain.ID, domain.EmailStatus) error
}

type RecipientWriter interface {
	Add(context.Context, domain.ID, domain.Recipient) (domain.Recipient, error)
}

type AttachmentWriter interface {
	Add(context.Context, domain.ID, domain.Attachment) (domain.Attachment, error)
}

type EventWriter interface {
	Record(context.Context, domain.EmailEvent) (domain.EmailEvent, error)
}

type UnitOfWork interface {
	Emails() EmailWriter
	Recipients() RecipientWriter
	Attachments() AttachmentWriter
	Events() EventWriter
}

type TransactionManager interface {
	WithinTransaction(context.Context, func(UnitOfWork) error) error
}

type TemplateRenderer interface {
	Render(context.Context, domain.EmailTemplateVersion, map[string]any) (RenderedContent, error)
}

type RenderedContent struct {
	Subject  string
	HTMLBody *string
	TextBody *string
}

type domainTransactionManager struct {
	transactor domain.Transactor
}

type domainUnitOfWork struct {
	unitOfWork domain.UnitOfWork
}

func AdaptTransactor(transactor domain.Transactor) (TransactionManager, error) {
	if transactor == nil {
		return nil, errors.New("domain transactor is required")
	}
	return domainTransactionManager{transactor: transactor}, nil
}

func (t domainTransactionManager) WithinTransaction(
	ctx context.Context,
	fn func(UnitOfWork) error,
) error {
	if fn == nil {
		return errors.New("transaction callback is required")
	}
	return t.transactor.WithinTransaction(ctx, func(unitOfWork domain.UnitOfWork) error {
		return fn(domainUnitOfWork{unitOfWork: unitOfWork})
	})
}

func (u domainUnitOfWork) Emails() EmailWriter {
	return u.unitOfWork.Emails()
}

func (u domainUnitOfWork) Recipients() RecipientWriter {
	return u.unitOfWork.Recipients()
}

func (u domainUnitOfWork) Attachments() AttachmentWriter {
	return u.unitOfWork.Attachments()
}

func (u domainUnitOfWork) Events() EventWriter {
	return u.unitOfWork.Events()
}

type Clock func() time.Time

var _ EmailReader = domain.EmailRepository(nil)
var _ TemplateReader = domain.TemplateRepository(nil)
var _ AttachmentReader = domain.AttachmentRepository(nil)
var _ EventReader = domain.EventRepository(nil)
var _ EmailWriter = domain.EmailRepository(nil)
var _ RecipientWriter = domain.RecipientRepository(nil)
var _ AttachmentWriter = domain.AttachmentRepository(nil)
var _ EventWriter = domain.EventRepository(nil)
