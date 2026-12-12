package repository

import (
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
	db "github.com/nyambogahezron/core-stack/services/email/database/sqlc"
	domain "github.com/nyambogahezron/core-stack/services/email/internal/model"
)

type Repositories struct {
	emails           *emailRepository
	recipients       *recipientRepository
	templates        *templateRepository
	providers        *providerRepository
	deliveryAttempts *deliveryAttemptRepository
	attachments      *attachmentRepository
	events           *eventRepository
}

func NewRepositories(pool *pgxpool.Pool) (*Repositories, error) {
	if pool == nil {
		return nil, errors.New("PostgreSQL pool is required")
	}
	return newRepositories(db.New(pool), false), nil
}

func newRepositories(queries *db.Queries, transactional bool) *Repositories {
	return &Repositories{
		emails:           &emailRepository{queries: queries},
		recipients:       &recipientRepository{queries: queries},
		templates:        &templateRepository{queries: queries, transactional: transactional},
		providers:        &providerRepository{queries: queries},
		deliveryAttempts: &deliveryAttemptRepository{queries: queries},
		attachments:      &attachmentRepository{queries: queries},
		events:           &eventRepository{queries: queries},
	}
}

func (r *Repositories) Emails() domain.EmailRepository {
	return r.emails
}

func (r *Repositories) Recipients() domain.RecipientRepository {
	return r.recipients
}

func (r *Repositories) Templates() domain.TemplateRepository {
	return r.templates
}

func (r *Repositories) Providers() domain.ProviderRepository {
	return r.providers
}

func (r *Repositories) DeliveryAttempts() domain.DeliveryAttemptRepository {
	return r.deliveryAttempts
}

func (r *Repositories) Attachments() domain.AttachmentRepository {
	return r.attachments
}

func (r *Repositories) Events() domain.EventRepository {
	return r.events
}

var _ domain.UnitOfWork = (*Repositories)(nil)
var _ domain.EmailRepository = (*emailRepository)(nil)
var _ domain.RecipientRepository = (*recipientRepository)(nil)
var _ domain.TemplateRepository = (*templateRepository)(nil)
var _ domain.ProviderRepository = (*providerRepository)(nil)
var _ domain.DeliveryAttemptRepository = (*deliveryAttemptRepository)(nil)
var _ domain.AttachmentRepository = (*attachmentRepository)(nil)
var _ domain.EventRepository = (*eventRepository)(nil)

func requireRowsAffected(operation string, affected int64, err error) error {
	if err != nil {
		return persistenceError(operation, err)
	}
	if affected == 0 {
		return fmt.Errorf("%s: %w", operation, domain.ErrNotFound)
	}
	return nil
}
