package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	db "github.com/nyambogahezron/core-stack/services/email/database/sqlc"
	"github.com/nyambogahezron/core-stack/services/email/internal/validation"
)

const (
	defaultPageSize int32 = 50
	maxPageSize     int32 = 100
)

type Service struct {
	queries  *db.Queries
	pool     *pgxpool.Pool
	renderer TemplateRenderer
	clock    func() time.Time
}

type preparedCreate struct {
	command     CreateEmailCommand
	priority    int16
	metadata    json.RawMessage
	fingerprint string
}

func prepareCreateCommand(command CreateEmailCommand) (preparedCreate, error) {
	input := validation.CreateEmailInput{
		ApplicationID:     [16]byte(command.ApplicationID),
		SenderName:        command.SenderName,
		SenderEmail:       command.SenderEmail,
		Subject:           command.Subject,
		HTMLBody:          command.HTMLBody,
		TextBody:          command.TextBody,
		TemplateKey:       command.TemplateKey,
		TemplateVariables: command.TemplateVariables,
		Metadata:          command.Metadata,
		Priority:          command.Priority,
		IdempotencyKey:    command.IdempotencyKey,
		ScheduledAt:       command.ScheduledAt,
	}
	input.Recipients = make([]validation.RecipientInput, len(command.Recipients))
	for i, recipient := range command.Recipients {
		input.Recipients[i] = validation.RecipientInput{
			Type: string(recipient.Type), EmailAddress: recipient.EmailAddress, DisplayName: recipient.DisplayName,
		}
	}
	input.Attachments = make([]validation.AttachmentInput, len(command.Attachments))
	for i, attachment := range command.Attachments {
		input.Attachments[i] = validation.AttachmentInput{
			FileID: [16]byte(attachment.FileID), Filename: attachment.Filename,
			MIMEType: attachment.MIMEType, FileSizeBytes: attachment.FileSizeBytes,
		}
	}
	prepared, err := validation.PrepareCreateEmail(input)
	if err != nil {
		return preparedCreate{}, err
	}
	command.ApplicationID = ID(prepared.Input.ApplicationID)
	command.SenderName = prepared.Input.SenderName
	command.SenderEmail = prepared.Input.SenderEmail
	command.Subject = prepared.Input.Subject
	command.HTMLBody = prepared.Input.HTMLBody
	command.TextBody = prepared.Input.TextBody
	command.TemplateKey = prepared.Input.TemplateKey
	command.TemplateVariables = prepared.Input.TemplateVariables
	command.Metadata = prepared.Metadata
	command.Priority = prepared.Priority
	command.IdempotencyKey = prepared.Input.IdempotencyKey
	command.ScheduledAt = prepared.Input.ScheduledAt
	command.Recipients = make([]RecipientInput, len(prepared.Input.Recipients))
	for i, recipient := range prepared.Input.Recipients {
		command.Recipients[i] = RecipientInput{
			Type: RecipientType(recipient.Type), EmailAddress: recipient.EmailAddress, DisplayName: recipient.DisplayName,
		}
	}
	command.Attachments = make([]AttachmentInput, len(prepared.Input.Attachments))
	for i, attachment := range prepared.Input.Attachments {
		command.Attachments[i] = AttachmentInput{
			FileID: ID(attachment.FileID), Filename: attachment.Filename,
			MIMEType: attachment.MIMEType, FileSizeBytes: attachment.FileSizeBytes,
		}
	}
	return preparedCreate{
		command: command, priority: prepared.Priority,
		metadata: prepared.Metadata, fingerprint: prepared.Fingerprint,
	}, nil
}

func NewService(pool *pgxpool.Pool, queries *db.Queries, renderer TemplateRenderer) (*Service, error) {
	if pool == nil {
		return nil, errors.New("PostgreSQL pool is required")
	}
	if queries == nil {
		return nil, errors.New("SQLC queries are required")
	}
	return &Service{
		queries:  queries,
		pool:     pool,
		renderer: renderer,
		clock:    time.Now,
	}, nil
}

func (s *Service) CreateEmail(ctx context.Context, command CreateEmailCommand) (CreateEmailResult, error) {
	if ctx == nil {
		return CreateEmailResult{}, fmt.Errorf("create email: %w", ErrInvalidArgument)
	}
	prepared, err := prepareCreateCommand(command)
	if err != nil {
		return CreateEmailResult{}, err
	}
	command = prepared.command

	if command.IdempotencyKey != nil {
		existing, found, err := s.findIdempotentReplay(ctx, command.ApplicationID, *command.IdempotencyKey, prepared.fingerprint)
		if err != nil {
			return CreateEmailResult{}, err
		}
		if found {
			return existing, nil
		}
	}
	if command.ScheduledAt != nil && command.ScheduledAt.Before(s.clock()) {
		return CreateEmailResult{}, validation.InvalidEmail("scheduled time cannot be in the past")
	}

	var resolved *ResolvedTemplate
	if command.TemplateKey != nil {
		value, err := s.resolveTemplate(ctx, command.ApplicationID, *command.TemplateKey, command.TemplateVariables)
		if err != nil {
			return CreateEmailResult{}, err
		}
		resolved = &value
	}

	scheduledAt := s.clock().UTC()
	if command.ScheduledAt != nil {
		scheduledAt = *command.ScheduledAt
	}
	email := Email{
		ApplicationID:  command.ApplicationID,
		SenderName:     command.SenderName,
		SenderEmail:    command.SenderEmail,
		Metadata:       prepared.metadata,
		Priority:       prepared.priority,
		Status:         EmailStatusQueued,
		ScheduledAt:    scheduledAt,
		IdempotencyKey: command.IdempotencyKey,
	}
	if resolved != nil {
		templateID, versionID := resolved.Template.ID, resolved.Version.ID
		email.TemplateID, email.TemplateVersionID = &templateID, &versionID
		email.Subject = resolved.Content.Subject
		email.HTMLBody = resolved.Content.HTMLBody
		email.TextBody = resolved.Content.TextBody
	} else {
		email.Subject = command.Subject
		email.HTMLBody = command.HTMLBody
		email.TextBody = command.TextBody
	}

	var result CreateEmailResult
	err = s.withinTransaction(ctx, func(queries *db.Queries) error {
		row, err := queries.CreateEmail(ctx, emailToCreateParams(email))
		if err != nil {
			return persistenceError("create email", err)
		}
		created := emailFromDB(row)
		if created.ApplicationID != command.ApplicationID {
			return ErrApplicationMismatch
		}
		result.Email = created
		for _, input := range command.Recipients {
			row, err := queries.AddEmailRecipientForApplication(ctx, db.AddEmailRecipientForApplicationParams{
				RecipientType: string(input.Type),
				EmailAddress:  input.EmailAddress,
				DisplayName:   nullableText(input.DisplayName),
				Status:        textValue(string(RecipientStatusPending)),
				EmailID:       dbID(created.ID),
				ApplicationID: dbID(command.ApplicationID),
			})
			if err != nil {
				return persistenceError("add email recipient", err)
			}
			result.Recipients = append(result.Recipients, recipientFromDB(row))
		}
		for _, input := range command.Attachments {
			row, err := queries.AddEmailAttachmentForApplication(ctx, db.AddEmailAttachmentForApplicationParams{
				FileID:        dbID(input.FileID),
				Filename:      input.Filename,
				MimeType:      nullableText(input.MIMEType),
				FileSizeBytes: nullableInt64(input.FileSizeBytes),
				EmailID:       dbID(created.ID),
				ApplicationID: dbID(command.ApplicationID),
			})
			if err != nil {
				return persistenceError("add email attachment", err)
			}
			result.Attachments = append(result.Attachments, attachmentFromDB(row))
		}
		acceptedData := json.RawMessage("{}")
		if command.IdempotencyKey != nil {
			acceptedData, err = json.Marshal(struct {
				FingerprintVersion int    `json:"fingerprint_version"`
				RequestFingerprint string `json:"request_fingerprint"`
			}{FingerprintVersion: 1, RequestFingerprint: prepared.fingerprint})
			if err != nil {
				return fmt.Errorf("encode idempotency event data: %w", err)
			}
		}
		for _, event := range []struct {
			kind string
			data json.RawMessage
		}{{"accepted", acceptedData}, {"queued", json.RawMessage("{}")}} {
			if _, err := queries.RecordEmailEvent(ctx, db.RecordEmailEventParams{
				EventType:     event.kind,
				EventData:     []byte(event.data),
				EmailID:       dbID(created.ID),
				ApplicationID: dbID(command.ApplicationID),
			}); err != nil {
				return persistenceError("record email event", err)
			}
		}
		return nil
	})
	if err != nil {
		if command.IdempotencyKey != nil && errors.Is(err, ErrConflict) {
			existing, found, replayErr := s.findIdempotentReplay(ctx, command.ApplicationID, *command.IdempotencyKey, prepared.fingerprint)
			if replayErr != nil {
				return CreateEmailResult{}, replayErr
			}
			if found {
				return existing, nil
			}
		}
		return CreateEmailResult{}, fmt.Errorf("create email transaction: %w", err)
	}
	return result, nil
}

func (s *Service) GetEmail(ctx context.Context, applicationID, emailID ID) (EmailDetails, error) {
	if ctx == nil || validation.IsZeroID([16]byte(applicationID)) || validation.IsZeroID([16]byte(emailID)) {
		return EmailDetails{}, fmt.Errorf("get email: %w", ErrInvalidArgument)
	}
	email, err := s.getEmail(ctx, s.queries, applicationID, emailID)
	if err != nil {
		return EmailDetails{}, mapEmailNotFound("get email", err)
	}
	recipients, err := s.listRecipients(ctx, s.queries, applicationID, emailID)
	if err != nil {
		return EmailDetails{}, fmt.Errorf("get email recipients: %w", err)
	}
	return EmailDetails{Email: email, Recipients: recipients}, nil
}

func (s *Service) GetEmailEvents(ctx context.Context, applicationID, emailID ID) ([]EmailEvent, error) {
	if ctx == nil || validation.IsZeroID([16]byte(applicationID)) || validation.IsZeroID([16]byte(emailID)) {
		return nil, fmt.Errorf("get email events: %w", ErrInvalidArgument)
	}
	if _, err := s.getEmail(ctx, s.queries, applicationID, emailID); err != nil {
		return nil, mapEmailNotFound("get email for events", err)
	}
	rows, err := s.queries.ListEmailEvents(ctx, db.ListEmailEventsParams{
		EmailID: dbID(emailID), ApplicationID: dbID(applicationID),
	})
	if err != nil {
		return nil, persistenceError("list email events", err)
	}
	events := make([]EmailEvent, len(rows))
	for i := range rows {
		events[i] = eventFromDB(rows[i])
	}
	return events, nil
}

func (s *Service) ListEmails(ctx context.Context, command ListEmailsCommand) ([]Email, error) {
	if ctx == nil || validation.IsZeroID([16]byte(command.ApplicationID)) {
		return nil, fmt.Errorf("list emails: %w", ErrInvalidArgument)
	}
	if command.Limit == 0 {
		command.Limit = defaultPageSize
	}
	if err := validation.ValidateListEmailFilters(
		command.CreatedFrom, command.CreatedTo, command.Recipient,
		command.Limit, command.Offset, maxPageSize,
	); err != nil {
		return nil, fmt.Errorf("list emails: %w", err)
	}
	if command.Status != nil && !command.Status.IsValid() {
		return nil, fmt.Errorf("list emails: invalid status: %w", ErrInvalidArgument)
	}
	rows, err := s.queries.ListEmailsByFilters(ctx, db.ListEmailsByFiltersParams{
		ApplicationID:  dbID(command.ApplicationID),
		Status:         textFromStatus(command.Status),
		CreatedFrom:    nullableTime(command.CreatedFrom),
		CreatedTo:      nullableTime(command.CreatedTo),
		RecipientEmail: nullableText(command.Recipient),
		LimitCount:     command.Limit,
		OffsetCount:    command.Offset,
	})
	if err != nil {
		return nil, persistenceError("list emails", err)
	}
	emails := make([]Email, len(rows))
	for i := range rows {
		emails[i] = emailFromDB(rows[i])
	}
	return emails, nil
}

func (s *Service) CancelEmail(ctx context.Context, applicationID, emailID ID) (Email, error) {
	if ctx == nil || validation.IsZeroID([16]byte(applicationID)) || validation.IsZeroID([16]byte(emailID)) {
		return Email{}, fmt.Errorf("cancel email: %w", ErrInvalidArgument)
	}
	var updated Email
	err := s.withinTransaction(ctx, func(queries *db.Queries) error {
		current, err := s.getEmail(ctx, queries, applicationID, emailID)
		if err != nil {
			return mapEmailNotFound("get email for cancellation", err)
		}
		from := current.Status
		if err := current.TransitionTo(EmailStatusCancelled); err != nil {
			return fmt.Errorf("%w: %s to %s", ErrInvalidEmailStatus, from, EmailStatusCancelled)
		}
		affected, err := queries.CancelEmailIfStatus(ctx, db.CancelEmailIfStatusParams{
			ID: dbID(emailID), ApplicationID: dbID(applicationID), ExpectedStatus: string(from),
		})
		if err != nil {
			return persistenceError("cancel email", err)
		}
		if affected == 0 {
			latest, readErr := s.getEmail(ctx, queries, applicationID, emailID)
			if errors.Is(readErr, ErrNotFound) {
				return mapEmailNotFound("get email after cancellation race", readErr)
			}
			if readErr != nil {
				return readErr
			}
			if latest.ApplicationID != applicationID {
				return ErrApplicationMismatch
			}
			return ErrEmailStateConflict
		}
		if _, err := queries.RecordEmailEvent(ctx, db.RecordEmailEventParams{
			EventType: "cancelled", EventData: []byte("{}"), EmailID: dbID(emailID), ApplicationID: dbID(applicationID),
		}); err != nil {
			return persistenceError("record cancellation event", err)
		}
		updated, err = s.getEmail(ctx, queries, applicationID, emailID)
		return mapEmailNotFound("get cancelled email", err)
	})
	if err != nil {
		return Email{}, fmt.Errorf("cancel email: %w", err)
	}
	return updated, nil
}

func (s *Service) findIdempotentReplay(ctx context.Context, applicationID ID, key, fingerprint string) (CreateEmailResult, bool, error) {
	row, err := s.queries.GetEmailByIdempotencyKey(ctx, db.GetEmailByIdempotencyKeyParams{
		ApplicationID: dbID(applicationID), IdempotencyKey: textValue(key),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return CreateEmailResult{}, false, nil
	}
	if err != nil {
		return CreateEmailResult{}, false, persistenceError("check email idempotency key", err)
	}
	existing := emailFromDB(row)
	if existing.ApplicationID != applicationID {
		return CreateEmailResult{}, false, ErrApplicationMismatch
	}
	eventRows, err := s.queries.ListEmailEvents(ctx, db.ListEmailEventsParams{
		EmailID: dbID(existing.ID), ApplicationID: dbID(applicationID),
	})
	if err != nil {
		return CreateEmailResult{}, false, persistenceError("read idempotency event", err)
	}
	events := make([]EmailEvent, len(eventRows))
	for i := range eventRows {
		events[i] = eventFromDB(eventRows[i])
	}
	if !hasFingerprint(events, fingerprint) {
		return CreateEmailResult{}, false, ErrIdempotencyConflict
	}
	recipients, err := s.listRecipients(ctx, s.queries, applicationID, existing.ID)
	if err != nil {
		return CreateEmailResult{}, false, fmt.Errorf("read idempotent email recipients: %w", err)
	}
	attachmentRows, err := s.queries.ListEmailAttachments(ctx, db.ListEmailAttachmentsParams{
		EmailID: dbID(existing.ID), ApplicationID: dbID(applicationID),
	})
	if err != nil {
		return CreateEmailResult{}, false, persistenceError("read idempotent email attachments", err)
	}
	attachments := make([]Attachment, len(attachmentRows))
	for i := range attachmentRows {
		attachments[i] = attachmentFromDB(attachmentRows[i])
	}
	return CreateEmailResult{Email: existing, Recipients: recipients, Attachments: attachments, Replayed: true}, true, nil
}

func hasFingerprint(events []EmailEvent, fingerprint string) bool {
	for _, event := range events {
		if event.Type != "accepted" {
			continue
		}
		var data struct {
			FingerprintVersion int    `json:"fingerprint_version"`
			RequestFingerprint string `json:"request_fingerprint"`
		}
		if json.Unmarshal(event.Data, &data) == nil && data.FingerprintVersion == 1 && data.RequestFingerprint == fingerprint {
			return true
		}
	}
	return false
}

func mapEmailNotFound(operation string, err error) error {
	if errors.Is(err, ErrNotFound) {
		return fmt.Errorf("%s: %w: %w", operation, ErrEmailNotFound, err)
	}
	if err != nil {
		return fmt.Errorf("%s: %w", operation, err)
	}
	return nil
}

func (s *Service) withinTransaction(ctx context.Context, fn func(*db.Queries) error) (returnErr error) {
	if ctx == nil {
		return errors.New("transaction context is required")
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return persistenceError("begin transaction", err)
	}
	defer func() {
		if returnErr == nil {
			return
		}
		rollbackCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if rollbackErr := tx.Rollback(rollbackCtx); rollbackErr != nil && !errors.Is(rollbackErr, pgx.ErrTxClosed) {
			returnErr = errors.Join(returnErr, persistenceError("rollback transaction", rollbackErr))
		}
	}()
	if err := fn(s.queries.WithTx(tx)); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return persistenceError("commit transaction", err)
	}
	return nil
}
