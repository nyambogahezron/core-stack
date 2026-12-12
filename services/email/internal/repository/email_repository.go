package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	db "github.com/nyambogahezron/core-stack/services/email/database/sqlc"
	domain "github.com/nyambogahezron/core-stack/services/email/internal/model"
)

type emailRepository struct {
	queries *db.Queries
}

func (r *emailRepository) Create(ctx context.Context, email domain.Email) (domain.Email, error) {
	var metadata, priority, status, scheduledAt interface{}
	if email.Metadata != nil {
		metadata = []byte(email.Metadata)
	}
	if email.Priority != 0 {
		priority = email.Priority
	}
	if email.Status != "" {
		status = string(email.Status)
	}
	if !email.ScheduledAt.IsZero() {
		scheduledAt = email.ScheduledAt
	}

	row, err := r.queries.CreateEmail(ctx, db.CreateEmailParams{
		ApplicationID:     toDBID(email.ApplicationID),
		TemplateID:        nullableDBID(email.TemplateID),
		TemplateVersionID: nullableDBID(email.TemplateVersionID),
		SenderName:        nullableText(email.SenderName),
		SenderEmail:       email.SenderEmail,
		Subject:           email.Subject,
		HtmlBody:          nullableText(email.HTMLBody),
		TextBody:          nullableText(email.TextBody),
		MessageMetadata:   metadata,
		Priority:          priority,
		Status:            status,
		ScheduledAt:       scheduledAt,
		IdempotencyKey:    nullableText(email.IdempotencyKey),
	})
	if err != nil {
		return domain.Email{}, persistenceError("create email", err)
	}
	return toEmail(row), nil
}

func (r *emailRepository) Get(ctx context.Context, applicationID, emailID domain.ID) (domain.Email, error) {
	row, err := r.queries.GetEmailByID(ctx, db.GetEmailByIDParams{
		ID:            toDBID(emailID),
		ApplicationID: toDBID(applicationID),
	})
	if err != nil {
		return domain.Email{}, persistenceError("get email", err)
	}
	return toEmail(row), nil
}

func (r *emailRepository) GetByIdempotencyKey(
	ctx context.Context,
	applicationID domain.ID,
	key string,
) (domain.Email, error) {
	row, err := r.queries.GetEmailByIdempotencyKey(ctx, db.GetEmailByIdempotencyKeyParams{
		ApplicationID:  toDBID(applicationID),
		IdempotencyKey: pgtype.Text{String: key, Valid: true},
	})
	if err != nil {
		return domain.Email{}, persistenceError("get email by idempotency key", err)
	}
	return toEmail(row), nil
}

func (r *emailRepository) List(ctx context.Context, filter domain.EmailListFilter) ([]domain.Email, error) {
	if filter.Limit < 1 || filter.Limit > 1000 || filter.Offset < 0 {
		return nil, fmt.Errorf("list emails: %w", domain.ErrInvalidArgument)
	}
	if filter.CreatedFrom != nil && filter.CreatedTo != nil &&
		!filter.CreatedFrom.Before(*filter.CreatedTo) {
		return nil, fmt.Errorf("list emails: created-from must be before created-to: %w", domain.ErrInvalidArgument)
	}

	var status pgtype.Text
	if filter.Status != nil {
		status = pgtype.Text{String: string(*filter.Status), Valid: true}
	}
	var recipient pgtype.Text
	if filter.Recipient != nil {
		recipient = pgtype.Text{String: *filter.Recipient, Valid: true}
	}
	rows, err := r.queries.ListEmailsByFilters(ctx, db.ListEmailsByFiltersParams{
		ApplicationID:  toDBID(filter.ApplicationID),
		Status:         status,
		CreatedFrom:    nullableTime(filter.CreatedFrom),
		CreatedTo:      nullableTime(filter.CreatedTo),
		RecipientEmail: recipient,
		LimitCount:     filter.Limit,
		OffsetCount:    filter.Offset,
	})
	if err != nil {
		return nil, persistenceError("list emails", err)
	}
	emails := make([]domain.Email, len(rows))
	for i := range rows {
		emails[i] = toEmail(rows[i])
	}
	return emails, nil
}

func (r *emailRepository) ListRetryEligible(
	ctx context.Context,
	applicationID domain.ID,
	limit int32,
) ([]domain.Email, error) {
	if limit < 1 || limit > 1000 {
		return nil, fmt.Errorf("list retry-eligible emails: %w", domain.ErrInvalidArgument)
	}
	rows, err := r.queries.ListEmailsEligibleForRetryByApplication(ctx, db.ListEmailsEligibleForRetryByApplicationParams{
		ApplicationID: toDBID(applicationID),
		LimitCount:    limit,
	})
	if err != nil {
		return nil, persistenceError("list retry-eligible emails", err)
	}
	emails := make([]domain.Email, len(rows))
	for i := range rows {
		emails[i] = toEmail(rows[i])
	}
	return emails, nil
}

func (r *emailRepository) GetDetails(
	ctx context.Context,
	applicationID, emailID domain.ID,
) (domain.EmailDetails, error) {
	email, err := r.Get(ctx, applicationID, emailID)
	if err != nil {
		return domain.EmailDetails{}, err
	}
	rows, err := r.queries.ListEmailRecipients(ctx, db.ListEmailRecipientsParams{
		EmailID:       toDBID(emailID),
		ApplicationID: toDBID(applicationID),
	})
	if err != nil {
		return domain.EmailDetails{}, persistenceError("get email recipients", err)
	}
	recipients := make([]domain.Recipient, len(rows))
	for i := range rows {
		recipients[i] = toRecipient(rows[i])
	}
	return domain.EmailDetails{Email: email, Recipients: recipients}, nil
}

func (r *emailRepository) UpdateStatus(
	ctx context.Context,
	applicationID, emailID domain.ID,
	status domain.EmailStatus,
) error {
	affected, err := r.queries.UpdateEmailStatus(ctx, db.UpdateEmailStatusParams{
		Status:        string(status),
		ID:            toDBID(emailID),
		ApplicationID: toDBID(applicationID),
	})
	return requireRowsAffected("update email status", affected, err)
}

func (r *emailRepository) CancelIfStatus(
	ctx context.Context,
	applicationID, emailID domain.ID,
	expected domain.EmailStatus,
) error {
	affected, err := r.queries.CancelEmailIfStatus(ctx, db.CancelEmailIfStatusParams{
		ID:             toDBID(emailID),
		ApplicationID:  toDBID(applicationID),
		ExpectedStatus: string(expected),
	})
	return requireRowsAffected("cancel email from expected status", affected, err)
}

func (r *emailRepository) UpdateSchedule(
	ctx context.Context,
	applicationID, emailID domain.ID,
	scheduledAt time.Time,
) error {
	affected, err := r.queries.UpdateEmailScheduledAt(ctx, db.UpdateEmailScheduledAtParams{
		ScheduledAt:   pgtype.Timestamptz{Time: scheduledAt, Valid: true},
		ID:            toDBID(emailID),
		ApplicationID: toDBID(applicationID),
	})
	return requireRowsAffected("update email schedule", affected, err)
}

func (r *emailRepository) CountByStatus(
	ctx context.Context,
	applicationID domain.ID,
) (map[domain.EmailStatus]int64, error) {
	rows, err := r.queries.CountEmailsByStatus(ctx, toDBID(applicationID))
	if err != nil {
		return nil, persistenceError("count emails by status", err)
	}
	counts := make(map[domain.EmailStatus]int64, len(rows))
	for _, row := range rows {
		counts[domain.EmailStatus(row.Status)] = row.EmailCount
	}
	return counts, nil
}
