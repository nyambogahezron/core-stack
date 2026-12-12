package service

import (
	"context"
	"sort"
	"sync"
	"time"

	domain "github.com/nyambogahezron/core-stack/services/email/internal/model"
)

type templateKey struct {
	applicationID domain.ID
	key           string
}

type versionKey struct {
	templateID domain.ID
	version    int32
}

type memoryState struct {
	nextID      byte
	emails      map[domain.ID]domain.Email
	recipients  map[domain.ID][]domain.Recipient
	attachments map[domain.ID][]domain.Attachment
	events      map[domain.ID][]domain.EmailEvent
	templates   map[templateKey]domain.EmailTemplate
	versions    map[versionKey]domain.EmailTemplateVersion
}

func newMemoryState() *memoryState {
	return &memoryState{
		emails:      make(map[domain.ID]domain.Email),
		recipients:  make(map[domain.ID][]domain.Recipient),
		attachments: make(map[domain.ID][]domain.Attachment),
		events:      make(map[domain.ID][]domain.EmailEvent),
		templates:   make(map[templateKey]domain.EmailTemplate),
		versions:    make(map[versionKey]domain.EmailTemplateVersion),
	}
}

func (s *memoryState) clone() *memoryState {
	clone := newMemoryState()
	clone.nextID = s.nextID
	for id, email := range s.emails {
		clone.emails[id] = email
	}
	for id, recipients := range s.recipients {
		clone.recipients[id] = append([]domain.Recipient(nil), recipients...)
	}
	for id, attachments := range s.attachments {
		clone.attachments[id] = append([]domain.Attachment(nil), attachments...)
	}
	for id, events := range s.events {
		clone.events[id] = append([]domain.EmailEvent(nil), events...)
	}
	for key, template := range s.templates {
		clone.templates[key] = template
	}
	for key, version := range s.versions {
		clone.versions[key] = version
	}
	return clone
}

func (s *memoryState) newID() domain.ID {
	s.nextID++
	var id domain.ID
	id[len(id)-1] = s.nextID
	return id
}

type memoryDB struct {
	mu             sync.Mutex
	state          *memoryState
	attachmentFail error
}

func newMemoryDB() *memoryDB {
	return &memoryDB{state: newMemoryState()}
}

func (db *memoryDB) GetByIdempotencyKey(
	_ context.Context,
	applicationID domain.ID,
	key string,
) (domain.Email, error) {
	db.mu.Lock()
	defer db.mu.Unlock()
	for _, email := range db.state.emails {
		if email.ApplicationID == applicationID && email.IdempotencyKey != nil && *email.IdempotencyKey == key {
			return email, nil
		}
	}
	return domain.Email{}, domain.ErrNotFound
}

func (db *memoryDB) GetDetails(
	_ context.Context,
	applicationID, emailID domain.ID,
) (domain.EmailDetails, error) {
	db.mu.Lock()
	defer db.mu.Unlock()
	email, ok := db.state.emails[emailID]
	if !ok || email.ApplicationID != applicationID {
		return domain.EmailDetails{}, domain.ErrNotFound
	}
	return domain.EmailDetails{
		Email:      email,
		Recipients: append([]domain.Recipient(nil), db.state.recipients[emailID]...),
	}, nil
}

func (db *memoryDB) List(_ context.Context, filter domain.EmailListFilter) ([]domain.Email, error) {
	db.mu.Lock()
	defer db.mu.Unlock()
	emails := make([]domain.Email, 0)
	for id, email := range db.state.emails {
		if email.ApplicationID != filter.ApplicationID {
			continue
		}
		if filter.Status != nil && email.Status != *filter.Status {
			continue
		}
		if filter.CreatedFrom != nil && email.CreatedAt.Before(*filter.CreatedFrom) {
			continue
		}
		if filter.CreatedTo != nil && !email.CreatedAt.Before(*filter.CreatedTo) {
			continue
		}
		if filter.Recipient != nil && !hasRecipient(db.state.recipients[id], *filter.Recipient) {
			continue
		}
		emails = append(emails, email)
	}
	sort.Slice(emails, func(i, j int) bool {
		if emails[i].CreatedAt.Equal(emails[j].CreatedAt) {
			return string(emails[i].ID[:]) > string(emails[j].ID[:])
		}
		return emails[i].CreatedAt.After(emails[j].CreatedAt)
	})
	start := int(filter.Offset)
	if start >= len(emails) {
		return []domain.Email{}, nil
	}
	end := start + int(filter.Limit)
	if end > len(emails) {
		end = len(emails)
	}
	return emails[start:end], nil
}

func (db *memoryDB) ListAttachments(
	_ context.Context,
	applicationID, emailID domain.ID,
) ([]domain.Attachment, error) {
	db.mu.Lock()
	defer db.mu.Unlock()
	email, ok := db.state.emails[emailID]
	if !ok || email.ApplicationID != applicationID {
		return nil, domain.ErrNotFound
	}
	return append([]domain.Attachment(nil), db.state.attachments[emailID]...), nil
}

type memoryAttachmentReader struct {
	db *memoryDB
}

func (r memoryAttachmentReader) List(
	ctx context.Context,
	applicationID, emailID domain.ID,
) ([]domain.Attachment, error) {
	return r.db.ListAttachments(ctx, applicationID, emailID)
}

func (db *memoryDB) ListEvents(
	_ context.Context,
	applicationID, emailID domain.ID,
) ([]domain.EmailEvent, error) {
	db.mu.Lock()
	defer db.mu.Unlock()
	email, ok := db.state.emails[emailID]
	if !ok || email.ApplicationID != applicationID {
		return nil, domain.ErrNotFound
	}
	return append([]domain.EmailEvent(nil), db.state.events[emailID]...), nil
}

type memoryEventReader struct {
	db *memoryDB
}

func (r memoryEventReader) List(
	ctx context.Context,
	applicationID, emailID domain.ID,
) ([]domain.EmailEvent, error) {
	return r.db.ListEvents(ctx, applicationID, emailID)
}

func (db *memoryDB) GetByKey(
	_ context.Context,
	applicationID domain.ID,
	key string,
) (domain.EmailTemplate, error) {
	db.mu.Lock()
	defer db.mu.Unlock()
	template, ok := db.state.templates[templateKey{applicationID: applicationID, key: key}]
	if !ok {
		return domain.EmailTemplate{}, domain.ErrNotFound
	}
	return template, nil
}

func (db *memoryDB) GetVersion(
	_ context.Context,
	applicationID, templateID domain.ID,
	version int32,
) (domain.EmailTemplateVersion, error) {
	db.mu.Lock()
	defer db.mu.Unlock()
	templateFound := false
	for key, template := range db.state.templates {
		if key.applicationID == applicationID && template.ID == templateID {
			templateFound = true
			break
		}
	}
	if !templateFound {
		return domain.EmailTemplateVersion{}, domain.ErrNotFound
	}
	value, ok := db.state.versions[versionKey{templateID: templateID, version: version}]
	if !ok {
		return domain.EmailTemplateVersion{}, domain.ErrNotFound
	}
	return value, nil
}

func (db *memoryDB) addTemplate(template domain.EmailTemplate, version domain.EmailTemplateVersion) {
	db.mu.Lock()
	defer db.mu.Unlock()
	db.state.templates[templateKey{applicationID: template.ApplicationID, key: template.Key}] = template
	db.state.versions[versionKey{templateID: version.TemplateID, version: version.Version}] = version
}

func (db *memoryDB) countEmails() int {
	db.mu.Lock()
	defer db.mu.Unlock()
	return len(db.state.emails)
}

func (db *memoryDB) memorySnapshot() *memoryState {
	db.mu.Lock()
	defer db.mu.Unlock()
	return db.state.clone()
}

type memoryTransactionManager struct {
	db *memoryDB
}

func (m memoryTransactionManager) WithinTransaction(
	ctx context.Context,
	fn func(UnitOfWork) error,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	m.db.mu.Lock()
	defer m.db.mu.Unlock()
	working := m.db.state.clone()
	err := fn(memoryUnitOfWork{db: m.db, state: working})
	if err != nil {
		return err
	}
	m.db.state = working
	return nil
}

type memoryUnitOfWork struct {
	db    *memoryDB
	state *memoryState
}

func (u memoryUnitOfWork) Emails() EmailWriter {
	return memoryEmailWriter{state: u.state}
}

func (u memoryUnitOfWork) Recipients() RecipientWriter {
	return memoryRecipientWriter{state: u.state}
}

func (u memoryUnitOfWork) Attachments() AttachmentWriter {
	return memoryAttachmentWriter{db: u.db, state: u.state}
}

func (u memoryUnitOfWork) Events() EventWriter {
	return memoryEventWriter{state: u.state}
}

type memoryEmailWriter struct {
	state *memoryState
}

func (r memoryEmailWriter) Create(_ context.Context, email domain.Email) (domain.Email, error) {
	if email.IdempotencyKey != nil {
		for _, existing := range r.state.emails {
			if existing.ApplicationID == email.ApplicationID &&
				existing.IdempotencyKey != nil &&
				*existing.IdempotencyKey == *email.IdempotencyKey {
				return domain.Email{}, domain.ErrConflict
			}
		}
	}
	email.ID = r.state.newID()
	email.CreatedAt = time.Now()
	email.UpdatedAt = email.CreatedAt
	r.state.emails[email.ID] = email
	return email, nil
}

func (r memoryEmailWriter) Get(
	_ context.Context,
	applicationID, emailID domain.ID,
) (domain.Email, error) {
	email, ok := r.state.emails[emailID]
	if !ok || email.ApplicationID != applicationID {
		return domain.Email{}, domain.ErrNotFound
	}
	return email, nil
}

func (r memoryEmailWriter) CancelIfStatus(
	_ context.Context,
	applicationID, emailID domain.ID,
	expected domain.EmailStatus,
) error {
	email, ok := r.state.emails[emailID]
	if !ok ||
		email.ApplicationID != applicationID ||
		email.Status != expected ||
		(expected != domain.EmailStatusDraft &&
			expected != domain.EmailStatusQueued &&
			expected != domain.EmailStatusRetryScheduled) {
		return domain.ErrNotFound
	}
	email.Status = domain.EmailStatusCancelled
	email.UpdatedAt = time.Now()
	if email.CompletedAt == nil {
		value := email.UpdatedAt
		email.CompletedAt = &value
	}
	email.ProcessingStartedAt = nil
	email.LeaseOwner = nil
	email.LeaseExpiresAt = nil
	email.NextRetryAt = nil
	r.state.emails[emailID] = email
	return nil
}

func (db *memoryDB) claimQueuedEmail(applicationID, emailID domain.ID) error {
	db.mu.Lock()
	defer db.mu.Unlock()
	email, ok := db.state.emails[emailID]
	if !ok || email.ApplicationID != applicationID || email.Status != domain.EmailStatusQueued {
		return domain.ErrNotFound
	}
	email.Status = domain.EmailStatusProcessing
	db.state.emails[emailID] = email
	return nil
}

type memoryRecipientWriter struct {
	state *memoryState
}

func (r memoryRecipientWriter) Add(
	_ context.Context,
	applicationID domain.ID,
	recipient domain.Recipient,
) (domain.Recipient, error) {
	email, ok := r.state.emails[recipient.EmailID]
	if !ok || email.ApplicationID != applicationID {
		return domain.Recipient{}, domain.ErrNotFound
	}
	for _, existing := range r.state.recipients[recipient.EmailID] {
		if existing.Type == recipient.Type && existing.EmailAddress == recipient.EmailAddress {
			return domain.Recipient{}, domain.ErrConflict
		}
	}
	recipient.ID = r.state.newID()
	recipient.CreatedAt = time.Now()
	recipient.UpdatedAt = recipient.CreatedAt
	r.state.recipients[recipient.EmailID] = append(r.state.recipients[recipient.EmailID], recipient)
	return recipient, nil
}

type memoryAttachmentWriter struct {
	db    *memoryDB
	state *memoryState
}

func (r memoryAttachmentWriter) Add(
	_ context.Context,
	applicationID domain.ID,
	attachment domain.Attachment,
) (domain.Attachment, error) {
	if r.db.attachmentFail != nil {
		return domain.Attachment{}, r.db.attachmentFail
	}
	email, ok := r.state.emails[attachment.EmailID]
	if !ok || email.ApplicationID != applicationID {
		return domain.Attachment{}, domain.ErrNotFound
	}
	attachment.ID = r.state.newID()
	attachment.CreatedAt = time.Now()
	r.state.attachments[attachment.EmailID] = append(r.state.attachments[attachment.EmailID], attachment)
	return attachment, nil
}

type memoryEventWriter struct {
	state *memoryState
}

func (r memoryEventWriter) Record(
	_ context.Context,
	event domain.EmailEvent,
) (domain.EmailEvent, error) {
	email, ok := r.state.emails[event.EmailID]
	if !ok || email.ApplicationID != event.ApplicationID {
		return domain.EmailEvent{}, domain.ErrNotFound
	}
	event.ID = r.state.newID()
	event.OccurredAt = time.Now()
	r.state.events[event.EmailID] = append(r.state.events[event.EmailID], event)
	return event, nil
}

func hasRecipient(recipients []domain.Recipient, address string) bool {
	for _, recipient := range recipients {
		if recipient.EmailAddress == address {
			return true
		}
	}
	return false
}
