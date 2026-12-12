package validation

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/mail"
	"strings"
	"time"
)

var (
	ErrInvalidArgument          = errors.New("invalid argument")
	ErrInvalidEmail             = errors.New("invalid email")
	ErrInvalidRecipient         = errors.New("invalid recipient")
	ErrInvalidAttachment        = errors.New("invalid attachment")
	ErrInvalidTemplate          = errors.New("invalid email template")
	ErrInvalidTemplateVariables = errors.New("invalid template variables")
)

func Address(address string) bool {
	parsed, err := mail.ParseAddress(address)
	return err == nil && parsed.Address == address && strings.TrimSpace(address) == address
}

func IsZeroID(id [16]byte) bool {
	return id == ([16]byte{})
}

func InvalidEmail(reason string) error {
	return fmt.Errorf("%w: %s", ErrInvalidEmail, reason)
}

func ValidateListEmailFilters(
	createdFrom, createdTo *time.Time,
	recipient *string,
	limit, offset, maximum int32,
) error {
	if limit < 1 || limit > maximum || offset < 0 {
		return fmt.Errorf("%w: invalid pagination", ErrInvalidArgument)
	}
	if createdFrom != nil && createdFrom.IsZero() || createdTo != nil && createdTo.IsZero() {
		return fmt.Errorf("%w: date filters must be non-zero", ErrInvalidArgument)
	}
	if createdFrom != nil && createdTo != nil && !createdFrom.Before(*createdTo) {
		return fmt.Errorf("%w: created-from must be before created-to", ErrInvalidArgument)
	}
	if recipient != nil && !Address(*recipient) {
		return fmt.Errorf("%w: recipient must be a bare email address", ErrInvalidArgument)
	}
	return nil
}

func ValidateTemplateRequest(key string, variables map[string]any) error {
	if strings.TrimSpace(key) == "" || strings.TrimSpace(key) != key {
		return fmt.Errorf("%w: template key must be non-empty and trimmed", ErrInvalidArgument)
	}
	if _, err := json.Marshal(variables); err != nil {
		return fmt.Errorf("%w: variables must contain JSON-compatible values: %w", ErrInvalidTemplateVariables, err)
	}
	return nil
}

func HasHeaderBreak(value string) bool {
	return strings.ContainsAny(value, "\r\n")
}

func NonEmptyBody(body *string) *string {
	if body == nil || strings.TrimSpace(*body) == "" {
		return nil
	}
	return body
}

func CanonicalJSON(raw []byte, emptyAsObject bool) ([]byte, error) {
	if len(raw) == 0 && emptyAsObject {
		return []byte("{}"), nil
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, err
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err == nil {
			return nil, fmt.Errorf("unexpected trailing JSON value")
		}
		return nil, err
	}
	encoded, err := json.Marshal(value)
	return encoded, err
}
