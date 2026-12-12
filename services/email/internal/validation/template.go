package validation

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

type templateVariableDefinition struct {
	Required bool `json:"required"`
}

func ValidateTemplateVariables(raw json.RawMessage, variables map[string]any) error {
	if len(raw) == 0 {
		raw = json.RawMessage("{}")
	}
	var definitions map[string]templateVariableDefinition
	if err := json.Unmarshal(raw, &definitions); err != nil || definitions == nil {
		if err == nil {
			err = errors.New("variable definitions must be a JSON object")
		}
		return fmt.Errorf("%w: %w", ErrInvalidTemplate, err)
	}
	for name, definition := range definitions {
		if strings.TrimSpace(name) == "" {
			return fmt.Errorf("%w: variable names must be non-empty", ErrInvalidTemplate)
		}
		if definition.Required {
			value, exists := variables[name]
			if !exists || value == nil {
				return fmt.Errorf("%w: required variable %q is missing", ErrInvalidTemplateVariables, name)
			}
		}
	}
	return nil
}

func ValidateRenderedContent(subject string, htmlBody, textBody *string) (*string, *string, error) {
	if strings.TrimSpace(subject) == "" || HasHeaderBreak(subject) {
		return nil, nil, fmt.Errorf("%w: rendered subject must be non-empty and contain no line breaks", ErrInvalidTemplate)
	}
	htmlBody = NonEmptyBody(htmlBody)
	textBody = NonEmptyBody(textBody)
	if htmlBody == nil && textBody == nil {
		return nil, nil, fmt.Errorf("%w: rendered body is empty", ErrInvalidTemplate)
	}
	return htmlBody, textBody, nil
}
