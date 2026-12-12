package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	db "github.com/nyambogahezron/core-stack/services/email/database/sqlc"
	"github.com/nyambogahezron/core-stack/services/email/internal/validation"
)

func (s *Service) ResolveTemplate(
	ctx context.Context,
	applicationID ID,
	key string,
	variables map[string]any,
) (ResolvedTemplate, error) {
	if ctx == nil || validation.IsZeroID([16]byte(applicationID)) {
		return ResolvedTemplate{}, fmt.Errorf("resolve template: %w", ErrInvalidArgument)
	}
	if err := validation.ValidateTemplateRequest(key, variables); err != nil {
		return ResolvedTemplate{}, fmt.Errorf("resolve template: %w", err)
	}
	return s.resolveTemplate(ctx, applicationID, key, variables)
}

func (s *Service) resolveTemplate(
	ctx context.Context,
	applicationID ID,
	key string,
	variables map[string]any,
) (ResolvedTemplate, error) {
	templateRow, err := s.queries.GetEmailTemplateByKey(ctx, db.GetEmailTemplateByKeyParams{
		ApplicationID: dbID(applicationID), Key: key,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ResolvedTemplate{}, fmt.Errorf("%w: %w", ErrTemplateNotFound, persistenceError("get email template", err))
		}
		return ResolvedTemplate{}, fmt.Errorf("get email template: %w", persistenceError("get email template", err))
	}
	template := templateFromDB(templateRow)
	if template.ApplicationID != applicationID {
		return ResolvedTemplate{}, ErrApplicationMismatch
	}
	if !template.Active {
		return ResolvedTemplate{}, ErrTemplateInactive
	}
	if template.CurrentVersion < 1 {
		return ResolvedTemplate{}, fmt.Errorf("%w: current version must be positive", ErrInvalidTemplate)
	}

	versionRow, err := s.queries.GetEmailTemplateVersion(ctx, db.GetEmailTemplateVersionParams{
		TemplateID: dbID(template.ID), Version: template.CurrentVersion, ApplicationID: dbID(applicationID),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ResolvedTemplate{}, fmt.Errorf("%w: current template version is missing: %w", ErrInvalidTemplate, persistenceError("get email template version", err))
		}
		return ResolvedTemplate{}, fmt.Errorf("get email template version: %w", persistenceError("get email template version", err))
	}
	version := templateVersionFromDB(versionRow)
	if version.TemplateID != template.ID || version.Version != template.CurrentVersion {
		return ResolvedTemplate{}, ErrInvalidTemplate
	}
	if err := validation.ValidateTemplateVariables(version.VariableDefinitions, variables); err != nil {
		return ResolvedTemplate{}, err
	}
	if s.renderer == nil {
		return ResolvedTemplate{}, ErrTemplateRendererRequired
	}
	content, err := s.renderer.Render(ctx, version, variables)
	if err != nil {
		return ResolvedTemplate{}, fmt.Errorf("%w: %w", ErrTemplateRender, err)
	}
	content.HTMLBody, content.TextBody, err = validation.ValidateRenderedContent(
		content.Subject, content.HTMLBody, content.TextBody,
	)
	if err != nil {
		return ResolvedTemplate{}, err
	}
	return ResolvedTemplate{Template: template, Version: version, Content: content}, nil
}
