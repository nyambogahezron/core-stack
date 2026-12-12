package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	db "github.com/nyambogahezron/core-stack/services/email/database/sqlc"
	domain "github.com/nyambogahezron/core-stack/services/email/internal/model"
)

type templateRepository struct {
	queries       *db.Queries
	transactional bool
}

func (r *templateRepository) Create(ctx context.Context, template domain.EmailTemplate) (domain.EmailTemplate, error) {
	row, err := r.queries.CreateEmailTemplate(ctx, db.CreateEmailTemplateParams{
		ApplicationID: toDBID(template.ApplicationID),
		Name:          template.Name,
		Key:           template.Key,
		Active:        template.Active,
	})
	if err != nil {
		return domain.EmailTemplate{}, persistenceError("create email template", err)
	}
	return toTemplate(row), nil
}

func (r *templateRepository) CreateVersion(
	ctx context.Context,
	applicationID, templateID domain.ID,
	version domain.EmailTemplateVersion,
) (domain.EmailTemplateVersion, error) {
	if !r.transactional {
		return domain.EmailTemplateVersion{}, fmt.Errorf("create template version: %w", domain.ErrTransactionRequired)
	}

	template, err := r.queries.GetEmailTemplateForUpdate(ctx, db.GetEmailTemplateForUpdateParams{
		ID:            toDBID(templateID),
		ApplicationID: toDBID(applicationID),
	})
	if err != nil {
		return domain.EmailTemplateVersion{}, persistenceError("lock email template for version creation", err)
	}

	versionNumber := template.CurrentVersion
	_, err = r.queries.GetEmailTemplateVersion(ctx, db.GetEmailTemplateVersionParams{
		TemplateID:    toDBID(templateID),
		Version:       template.CurrentVersion,
		ApplicationID: toDBID(applicationID),
	})
	switch {
	case err == nil:
		versionNumber++
	case errors.Is(err, pgx.ErrNoRows):
		// New templates start at version 1 but have no version row yet.
	case err != nil:
		return domain.EmailTemplateVersion{}, persistenceError("check current email template version", err)
	}

	row, err := r.queries.CreateEmailTemplateVersion(ctx, db.CreateEmailTemplateVersionParams{
		Version:             versionNumber,
		SubjectTemplate:     version.SubjectTemplate,
		HtmlTemplate:        nullableText(version.HTMLTemplate),
		TextTemplate:        nullableText(version.TextTemplate),
		VariableDefinitions: rawJSONOrEmpty(version.VariableDefinitions),
		TemplateID:          toDBID(templateID),
		ApplicationID:       toDBID(applicationID),
	})
	if err != nil {
		return domain.EmailTemplateVersion{}, persistenceError("create email template version", err)
	}

	affected, err := r.queries.UpdateEmailTemplate(ctx, db.UpdateEmailTemplateParams{
		CurrentVersion: pgtype.Int4{Int32: row.Version, Valid: true},
		ID:             toDBID(templateID),
		ApplicationID:  toDBID(applicationID),
	})
	if err := requireRowsAffected("update current email template version", affected, err); err != nil {
		return domain.EmailTemplateVersion{}, err
	}
	return toTemplateVersion(row), nil
}

func (r *templateRepository) Get(
	ctx context.Context,
	applicationID, templateID domain.ID,
) (domain.EmailTemplate, error) {
	row, err := r.queries.GetEmailTemplateByID(ctx, db.GetEmailTemplateByIDParams{
		ID:            toDBID(templateID),
		ApplicationID: toDBID(applicationID),
	})
	if err != nil {
		return domain.EmailTemplate{}, persistenceError("get email template", err)
	}
	return toTemplate(row), nil
}

func (r *templateRepository) GetByKey(
	ctx context.Context,
	applicationID domain.ID,
	key string,
) (domain.EmailTemplate, error) {
	row, err := r.queries.GetEmailTemplateByKey(ctx, db.GetEmailTemplateByKeyParams{
		ApplicationID: toDBID(applicationID),
		Key:           key,
	})
	if err != nil {
		return domain.EmailTemplate{}, persistenceError("get email template by key", err)
	}
	return toTemplate(row), nil
}

func (r *templateRepository) List(ctx context.Context, applicationID domain.ID) ([]domain.EmailTemplate, error) {
	rows, err := r.queries.ListEmailTemplates(ctx, toDBID(applicationID))
	if err != nil {
		return nil, persistenceError("list email templates", err)
	}
	templates := make([]domain.EmailTemplate, len(rows))
	for i := range rows {
		templates[i] = toTemplate(rows[i])
	}
	return templates, nil
}

func (r *templateRepository) GetVersion(
	ctx context.Context,
	applicationID, templateID domain.ID,
	version int32,
) (domain.EmailTemplateVersion, error) {
	row, err := r.queries.GetEmailTemplateVersion(ctx, db.GetEmailTemplateVersionParams{
		TemplateID:    toDBID(templateID),
		Version:       version,
		ApplicationID: toDBID(applicationID),
	})
	if err != nil {
		return domain.EmailTemplateVersion{}, persistenceError("get email template version", err)
	}
	return toTemplateVersion(row), nil
}

func (r *templateRepository) UpdateName(
	ctx context.Context,
	applicationID, templateID domain.ID,
	name string,
) error {
	affected, err := r.queries.UpdateEmailTemplate(ctx, db.UpdateEmailTemplateParams{
		Name:          pgtype.Text{String: name, Valid: true},
		ID:            toDBID(templateID),
		ApplicationID: toDBID(applicationID),
	})
	return requireRowsAffected("update email template name", affected, err)
}

func (r *templateRepository) SetActive(
	ctx context.Context,
	applicationID, templateID domain.ID,
	active bool,
) error {
	affected, err := r.queries.SetEmailTemplateActive(ctx, db.SetEmailTemplateActiveParams{
		Active:        active,
		ID:            toDBID(templateID),
		ApplicationID: toDBID(applicationID),
	})
	return requireRowsAffected("set email template active state", affected, err)
}
