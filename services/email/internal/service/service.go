package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	domain "github.com/nyambogahezron/core-stack/services/email/internal/model"
)

const (
	defaultPageSize int32 = 50
	maxPageSize     int32 = 100
)

type Dependencies struct {
	Emails       EmailReader
	Templates    TemplateReader
	Attachments  AttachmentReader
	Events       EventReader
	Transactions TransactionManager
	Renderer     TemplateRenderer
	Clock        Clock
}

type Service struct {
	emails       EmailReader
	templates    TemplateReader
	attachments  AttachmentReader
	events       EventReader
	transactions TransactionManager
	renderer     TemplateRenderer
	now          Clock
}

func NewService(dependencies Dependencies) (*Service, error) {
	if dependencies.Emails == nil {
		return nil, errors.New("email reader is required")
	}
	if dependencies.Templates == nil {
		return nil, errors.New("template reader is required")
	}
	if dependencies.Attachments == nil {
		return nil, errors.New("attachment reader is required")
	}
	if dependencies.Events == nil {
		return nil, errors.New("event reader is required")
	}
	if dependencies.Transactions == nil {
		return nil, errors.New("transaction manager is required")
	}
	if dependencies.Clock == nil {
		dependencies.Clock = time.Now
	}
	return &Service{
		emails:       dependencies.Emails,
		templates:    dependencies.Templates,
		attachments:  dependencies.Attachments,
		events:       dependencies.Events,
		transactions: dependencies.Transactions,
		renderer:     dependencies.Renderer,
		now:          dependencies.Clock,
	}, nil
}

func (s *Service) CreateEmail(
	ctx context.Context,
	command CreateEmailCommand,
) (CreateEmailResult, error) {
	if ctx == nil {
		return CreateEmailResult{}, fmt.Errorf("create email: %w", domain.ErrInvalidArgument)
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
	if err := validateSchedule(command, s.now()); err != nil {
		return CreateEmailResult{}, err
	}

	var resolved *ResolvedTemplate
	if command.TemplateKey != nil {
		value, err := s.resolveTemplate(
			ctx,
			command.ApplicationID,
			*command.TemplateKey,
			command.TemplateVariables,
		)
		if err != nil {
			return CreateEmailResult{}, err
		}
		resolved = &value
	}

	scheduledAt := s.now().UTC()
	if command.ScheduledAt != nil {
		scheduledAt = *command.ScheduledAt
	}
	email := domain.Email{
		ApplicationID:  command.ApplicationID,
		SenderName:     command.SenderName,
		SenderEmail:    command.SenderEmail,
		Metadata:       prepared.metadata,
		Priority:       prepared.priority,
		Status:         domain.EmailStatusQueued,
		ScheduledAt:    scheduledAt,
		IdempotencyKey: command.IdempotencyKey,
	}
	if resolved != nil {
		templateID := resolved.Template.ID
		versionID := resolved.Version.ID
		email.TemplateID = &templateID
		email.TemplateVersionID = &versionID
		email.Subject = resolved.Content.Subject
		email.HTMLBody = resolved.Content.HTMLBody
		email.TextBody = resolved.Content.TextBody
	} else {
		email.Subject = command.Subject
		email.HTMLBody = command.HTMLBody
		email.TextBody = command.TextBody
	}

	var result CreateEmailResult
	err = s.transactions.WithinTransaction(ctx, func(unitOfWork UnitOfWork) error {
		created, err := unitOfWork.Emails().Create(ctx, email)
		if err != nil {
			return err
		}
		if created.ApplicationID != command.ApplicationID {
			return domain.ErrApplicationMismatch
		}
		result.Email = created

		for _, input := range command.Recipients {
			recipient, err := unitOfWork.Recipients().Add(ctx, command.ApplicationID, domain.Recipient{
				EmailID:      created.ID,
				Type:         input.Type,
				EmailAddress: input.EmailAddress,
				DisplayName:  input.DisplayName,
				Status:       domain.RecipientStatusPending,
			})
			if err != nil {
				return err
			}
			result.Recipients = append(result.Recipients, recipient)
		}
		for _, input := range command.Attachments {
			attachment, err := unitOfWork.Attachments().Add(ctx, command.ApplicationID, domain.Attachment{
				EmailID:       created.ID,
				FileID:        input.FileID,
				Filename:      input.Filename,
				MIMEType:      input.MIMEType,
				FileSizeBytes: input.FileSizeBytes,
			})
			if err != nil {
				return err
			}
			result.Attachments = append(result.Attachments, attachment)
		}

		acceptedData := json.RawMessage("{}")
		if command.IdempotencyKey != nil {
			encoded, err := json.Marshal(struct {
				FingerprintVersion int    `json:"fingerprint_version"`
				RequestFingerprint string `json:"request_fingerprint"`
			}{
				FingerprintVersion: 1,
				RequestFingerprint: prepared.fingerprint,
			})
			if err != nil {
				return fmt.Errorf("encode idempotency event data: %w", err)
			}
			acceptedData = encoded
		}
		for i, eventType := range []string{"accepted", "queued"} {
			eventData := json.RawMessage("{}")
			if i == 0 {
				eventData = acceptedData
			}
			if _, err := unitOfWork.Events().Record(ctx, domain.EmailEvent{
				EmailID:       created.ID,
				ApplicationID: command.ApplicationID,
				Type:          eventType,
				Data:          eventData,
			}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		if command.IdempotencyKey != nil && errors.Is(err, domain.ErrConflict) {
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

func (s *Service) GetEmail(
	ctx context.Context,
	applicationID, emailID domain.ID,
) (domain.EmailDetails, error) {
	if ctx == nil || isZeroID(applicationID) || isZeroID(emailID) {
		return domain.EmailDetails{}, fmt.Errorf("get email: %w", domain.ErrInvalidArgument)
	}
	details, err := s.emails.GetDetails(ctx, applicationID, emailID)
	if err != nil {
		return domain.EmailDetails{}, mapEmailNotFound("get email", err)
	}
	if details.Email.ApplicationID != applicationID {
		return domain.EmailDetails{}, domain.ErrApplicationMismatch
	}
	return details, nil
}

func (s *Service) GetEmailEvents(
	ctx context.Context,
	applicationID, emailID domain.ID,
) ([]domain.EmailEvent, error) {
	if ctx == nil || isZeroID(applicationID) || isZeroID(emailID) {
		return nil, fmt.Errorf("get email events: %w", domain.ErrInvalidArgument)
	}
	details, err := s.emails.GetDetails(ctx, applicationID, emailID)
	if err != nil {
		return nil, mapEmailNotFound("get email for events", err)
	}
	if details.Email.ApplicationID != applicationID {
		return nil, domain.ErrApplicationMismatch
	}
	events, err := s.events.List(ctx, applicationID, emailID)
	if err != nil {
		return nil, fmt.Errorf("list email events: %w", err)
	}
	for _, event := range events {
		if event.ApplicationID != applicationID || event.EmailID != emailID {
			return nil, domain.ErrApplicationMismatch
		}
	}
	return events, nil
}

func (s *Service) ListEmails(
	ctx context.Context,
	command ListEmailsCommand,
) ([]domain.Email, error) {
	if ctx == nil || isZeroID(command.ApplicationID) {
		return nil, fmt.Errorf("list emails: %w", domain.ErrInvalidArgument)
	}
	if command.Limit == 0 {
		command.Limit = defaultPageSize
	}
	if command.Limit < 1 || command.Limit > maxPageSize || command.Offset < 0 {
		return nil, fmt.Errorf("list emails: %w", domain.ErrInvalidArgument)
	}
	if command.Status != nil && !command.Status.IsValid() {
		return nil, fmt.Errorf("list emails: invalid status: %w", domain.ErrInvalidArgument)
	}
	if command.CreatedFrom != nil && command.CreatedFrom.IsZero() ||
		command.CreatedTo != nil && command.CreatedTo.IsZero() {
		return nil, fmt.Errorf("list emails: date filters must be non-zero: %w", domain.ErrInvalidArgument)
	}
	if command.CreatedFrom != nil && command.CreatedTo != nil &&
		!command.CreatedFrom.Before(*command.CreatedTo) {
		return nil, fmt.Errorf("list emails: created-from must be before created-to: %w", domain.ErrInvalidArgument)
	}
	if command.Recipient != nil {
		if err := validateAddress(*command.Recipient); err != nil {
			return nil, fmt.Errorf("list emails: recipient: %w", domain.ErrInvalidArgument)
		}
	}

	emails, err := s.emails.List(ctx, domain.EmailListFilter{
		ApplicationID: command.ApplicationID,
		Status:        command.Status,
		CreatedFrom:   command.CreatedFrom,
		CreatedTo:     command.CreatedTo,
		Recipient:     command.Recipient,
		Limit:         command.Limit,
		Offset:        command.Offset,
	})
	if err != nil {
		return nil, fmt.Errorf("list emails: %w", err)
	}
	for _, email := range emails {
		if email.ApplicationID != command.ApplicationID {
			return nil, domain.ErrApplicationMismatch
		}
	}
	return emails, nil
}

func (s *Service) CancelEmail(
	ctx context.Context,
	applicationID, emailID domain.ID,
) (domain.Email, error) {
	if ctx == nil || isZeroID(applicationID) || isZeroID(emailID) {
		return domain.Email{}, fmt.Errorf("cancel email: %w", domain.ErrInvalidArgument)
	}
	var updated domain.Email
	err := s.transactions.WithinTransaction(ctx, func(unitOfWork UnitOfWork) error {
		emails := unitOfWork.Emails()
		current, err := emails.Get(ctx, applicationID, emailID)
		if err != nil {
			return mapEmailNotFound("get email for cancellation", err)
		}
		if current.ApplicationID != applicationID {
			return domain.ErrApplicationMismatch
		}
		from := current.Status
		if err := current.TransitionTo(domain.EmailStatusCancelled); err != nil {
			return fmt.Errorf("%w: %s to %s", domain.ErrInvalidEmailStatus, from, domain.EmailStatusCancelled)
		}
		if err := emails.CancelIfStatus(ctx, applicationID, emailID, from); err != nil {
			if !errors.Is(err, domain.ErrNotFound) {
				return err
			}
			latest, readErr := emails.Get(ctx, applicationID, emailID)
			if errors.Is(readErr, domain.ErrNotFound) {
				return mapEmailNotFound("get email after cancellation race", readErr)
			}
			if readErr != nil {
				return readErr
			}
			if latest.ApplicationID != applicationID {
				return domain.ErrApplicationMismatch
			}
			return domain.ErrEmailStateConflict
		}
		if _, err := unitOfWork.Events().Record(ctx, domain.EmailEvent{
			EmailID:       emailID,
			ApplicationID: applicationID,
			Type:          "cancelled",
			Data:          json.RawMessage("{}"),
		}); err != nil {
			return err
		}
		updated, err = emails.Get(ctx, applicationID, emailID)
		if err != nil {
			return mapEmailNotFound("get cancelled email", err)
		}
		return nil
	})
	if err != nil {
		return domain.Email{}, fmt.Errorf("cancel email: %w", err)
	}
	return updated, nil
}

func (s *Service) findIdempotentReplay(
	ctx context.Context,
	applicationID domain.ID,
	key, fingerprint string,
) (CreateEmailResult, bool, error) {
	existing, err := s.emails.GetByIdempotencyKey(ctx, applicationID, key)
	if errors.Is(err, domain.ErrNotFound) {
		return CreateEmailResult{}, false, nil
	}
	if err != nil {
		return CreateEmailResult{}, false, fmt.Errorf("check email idempotency key: %w", err)
	}
	if existing.ApplicationID != applicationID {
		return CreateEmailResult{}, false, domain.ErrApplicationMismatch
	}
	events, err := s.events.List(ctx, applicationID, existing.ID)
	if err != nil {
		return CreateEmailResult{}, false, fmt.Errorf("read idempotency event: %w", err)
	}
	if !hasFingerprint(events, fingerprint) {
		return CreateEmailResult{}, false, domain.ErrIdempotencyConflict
	}
	details, err := s.emails.GetDetails(ctx, applicationID, existing.ID)
	if err != nil {
		return CreateEmailResult{}, false, mapEmailNotFound("read idempotent email", err)
	}
	if details.Email.ApplicationID != applicationID {
		return CreateEmailResult{}, false, domain.ErrApplicationMismatch
	}
	attachments, err := s.attachments.List(ctx, applicationID, existing.ID)
	if err != nil {
		return CreateEmailResult{}, false, fmt.Errorf("read idempotent email attachments: %w", err)
	}
	return CreateEmailResult{
		Email:       details.Email,
		Recipients:  details.Recipients,
		Attachments: attachments,
		Replayed:    true,
	}, true, nil
}

func hasFingerprint(events []domain.EmailEvent, fingerprint string) bool {
	for _, event := range events {
		if event.Type != "accepted" {
			continue
		}
		var data struct {
			FingerprintVersion int    `json:"fingerprint_version"`
			RequestFingerprint string `json:"request_fingerprint"`
		}
		if json.Unmarshal(event.Data, &data) == nil &&
			data.FingerprintVersion == 1 &&
			data.RequestFingerprint == fingerprint {
			return true
		}
	}
	return false
}

func mapEmailNotFound(operation string, err error) error {
	if errors.Is(err, domain.ErrNotFound) {
		return fmt.Errorf("%s: %w: %w", operation, domain.ErrEmailNotFound, err)
	}
	return fmt.Errorf("%s: %w", operation, err)
}
