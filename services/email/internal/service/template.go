package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	domain "github.com/nyambogahezron/core-stack/services/email/internal/model"
)

type templateVariableDefinition struct {
	Required bool `json:"required"`
}

func (s *Service) ResolveTemplate(
	ctx context.Context,
	applicationID domain.ID,
	key string,
	variables map[string]any,
) (ResolvedTemplate, error) {
	if ctx == nil || isZeroID(applicationID) || strings.TrimSpace(key) == "" || strings.TrimSpace(key) != key {
		return ResolvedTemplate{}, fmt.Errorf("resolve template: %w", domain.ErrInvalidArgument)
	}
	if _, err := json.Marshal(variables); err != nil {
		return ResolvedTemplate{}, fmt.Errorf("%w: variables must contain JSON-compatible values: %w", domain.ErrInvalidTemplateVariables, err)
	}
	return s.resolveTemplate(ctx, applicationID, key, variables)
}

func (s *Service) resolveTemplate(
	ctx context.Context,
	applicationID domain.ID,
	key string,
	variables map[string]any,
) (ResolvedTemplate, error) {
	template, err := s.templates.GetByKey(ctx, applicationID, key)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return ResolvedTemplate{}, fmt.Errorf("%w: %w", domain.ErrTemplateNotFound, err)
		}
		return ResolvedTemplate{}, fmt.Errorf("get email template: %w", err)
	}
	if template.ApplicationID != applicationID {
		return ResolvedTemplate{}, domain.ErrApplicationMismatch
	}
	if !template.Active {
		return ResolvedTemplate{}, domain.ErrTemplateInactive
	}
	if template.CurrentVersion < 1 {
		return ResolvedTemplate{}, fmt.Errorf("%w: current version must be positive", domain.ErrInvalidTemplate)
	}

	version, err := s.templates.GetVersion(ctx, applicationID, template.ID, template.CurrentVersion)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return ResolvedTemplate{}, fmt.Errorf("%w: current template version is missing: %w", domain.ErrInvalidTemplate, err)
		}
		return ResolvedTemplate{}, fmt.Errorf("get email template version: %w", err)
	}
	if version.TemplateID != template.ID || version.Version != template.CurrentVersion {
		return ResolvedTemplate{}, domain.ErrInvalidTemplate
	}
	if err := validateTemplateVariables(version.VariableDefinitions, variables); err != nil {
		return ResolvedTemplate{}, err
	}
	if s.renderer == nil {
		return ResolvedTemplate{}, domain.ErrTemplateRendererRequired
	}
	content, err := s.renderer.Render(ctx, version, variables)
	if err != nil {
		return ResolvedTemplate{}, fmt.Errorf("%w: %w", domain.ErrTemplateRender, err)
	}
	content, err = validateRenderedContent(content)
	if err != nil {
		return ResolvedTemplate{}, err
	}
	return ResolvedTemplate{Template: template, Version: version, Content: content}, nil
}

func validateTemplateVariables(raw json.RawMessage, variables map[string]any) error {
	if len(raw) == 0 {
		raw = json.RawMessage("{}")
	}
	var definitions map[string]templateVariableDefinition
	if err := json.Unmarshal(raw, &definitions); err != nil || definitions == nil {
		if err == nil {
			err = errors.New("variable definitions must be a JSON object")
		}
		return fmt.Errorf("%w: %w", domain.ErrInvalidTemplate, err)
	}
	for name, definition := range definitions {
		if strings.TrimSpace(name) == "" {
			return fmt.Errorf("%w: variable names must be non-empty", domain.ErrInvalidTemplate)
		}
		if definition.Required {
			value, exists := variables[name]
			if !exists || value == nil {
				return fmt.Errorf("%w: required variable %q is missing", domain.ErrInvalidTemplateVariables, name)
			}
		}
	}
	return nil
}

func validateRenderedContent(content RenderedContent) (RenderedContent, error) {
	if strings.TrimSpace(content.Subject) == "" || hasHeaderBreak(content.Subject) {
		return RenderedContent{}, fmt.Errorf("%w: rendered subject must be non-empty and contain no line breaks", domain.ErrInvalidTemplate)
	}
	content.HTMLBody = nonEmptyBody(content.HTMLBody)
	content.TextBody = nonEmptyBody(content.TextBody)
	if content.HTMLBody == nil && content.TextBody == nil {
		return RenderedContent{}, fmt.Errorf("%w: rendered body is empty", domain.ErrInvalidTemplate)
	}
	return content, nil
}
