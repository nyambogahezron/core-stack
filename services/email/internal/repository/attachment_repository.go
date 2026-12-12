package repository

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	db "github.com/nyambogahezron/core-stack/services/email/database/sqlc"
	domain "github.com/nyambogahezron/core-stack/services/email/internal/model"
)

type attachmentRepository struct {
	queries *db.Queries
}

func (r *attachmentRepository) Add(
	ctx context.Context,
	applicationID domain.ID,
	attachment domain.Attachment,
) (domain.Attachment, error) {
	row, err := r.queries.AddEmailAttachmentForApplication(ctx, db.AddEmailAttachmentForApplicationParams{
		FileID:        toDBID(attachment.FileID),
		Filename:      attachment.Filename,
		MimeType:      nullableText(attachment.MIMEType),
		FileSizeBytes: nullableInt64Param(attachment.FileSizeBytes),
		EmailID:       toDBID(attachment.EmailID),
		ApplicationID: toDBID(applicationID),
	})
	if err != nil {
		return domain.Attachment{}, persistenceError("add email attachment", err)
	}
	return toAttachment(row), nil
}

func (r *attachmentRepository) List(
	ctx context.Context,
	applicationID, emailID domain.ID,
) ([]domain.Attachment, error) {
	rows, err := r.queries.ListEmailAttachments(ctx, db.ListEmailAttachmentsParams{
		EmailID:       toDBID(emailID),
		ApplicationID: toDBID(applicationID),
	})
	if err != nil {
		return nil, persistenceError("list email attachments", err)
	}
	attachments := make([]domain.Attachment, len(rows))
	for i := range rows {
		attachments[i] = toAttachment(rows[i])
	}
	return attachments, nil
}

func (r *attachmentRepository) Remove(
	ctx context.Context,
	applicationID, emailID, attachmentID domain.ID,
) error {
	affected, err := r.queries.RemoveEmailAttachment(ctx, db.RemoveEmailAttachmentParams{
		ID:            toDBID(attachmentID),
		EmailID:       toDBID(emailID),
		ApplicationID: toDBID(applicationID),
	})
	if err != nil {
		return persistenceError("remove email attachment", err)
	}
	if affected == 0 {
		return persistenceError("remove email attachment", pgx.ErrNoRows)
	}
	return nil
}

func nullableInt64Param(value *int64) pgtype.Int8 {
	if value == nil {
		return pgtype.Int8{}
	}
	return pgtype.Int8{Int64: *value, Valid: true}
}
