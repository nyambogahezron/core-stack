package service

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/mail"
	"sort"
	"strings"
	"time"

	domain "github.com/nyambogahezron/core-stack/services/email/internal/model"
)

type preparedCreate struct {
	command     CreateEmailCommand
	priority    int16
	metadata    json.RawMessage
	fingerprint string
}

func prepareCreateCommand(command CreateEmailCommand) (preparedCreate, error) {
	command.Recipients = append([]RecipientInput(nil), command.Recipients...)
	command.Attachments = append([]AttachmentInput(nil), command.Attachments...)
	if isZeroID(command.ApplicationID) {
		return preparedCreate{}, fmt.Errorf("application ID is required: %w", domain.ErrInvalidArgument)
	}
	if err := validateAddress(command.SenderEmail); err != nil {
		return preparedCreate{}, fmt.Errorf("sender email: %w", err)
	}
	if command.SenderName != nil && (strings.TrimSpace(*command.SenderName) == "" || hasHeaderBreak(*command.SenderName)) {
		return preparedCreate{}, invalidEmail("sender name must be non-empty and contain no line breaks")
	}
	if len(command.Recipients) == 0 {
		return preparedCreate{}, fmt.Errorf("%w: at least one recipient is required", domain.ErrInvalidRecipient)
	}
	if command.Priority < 0 || command.Priority > 5 {
		return preparedCreate{}, invalidEmail("priority must be between 1 and 5, or zero for the default")
	}
	if command.Priority == 0 {
		command.Priority = 3
	}
	if command.IdempotencyKey != nil {
		if strings.TrimSpace(*command.IdempotencyKey) == "" || strings.TrimSpace(*command.IdempotencyKey) != *command.IdempotencyKey {
			return preparedCreate{}, invalidEmail("idempotency key must be non-empty and trimmed")
		}
	}
	if command.ScheduledAt != nil {
		if command.ScheduledAt.IsZero() {
			return preparedCreate{}, invalidEmail("scheduled time must be a non-zero timestamp")
		}
		scheduledAt := command.ScheduledAt.Round(0).UTC()
		command.ScheduledAt = &scheduledAt
	}

	if command.TemplateKey == nil {
		if len(command.TemplateVariables) != 0 {
			return preparedCreate{}, invalidEmail("template variables require a template key")
		}
		if strings.TrimSpace(command.Subject) == "" || hasHeaderBreak(command.Subject) {
			return preparedCreate{}, invalidEmail("subject must be non-empty and contain no line breaks")
		}
		command.HTMLBody = nonEmptyBody(command.HTMLBody)
		command.TextBody = nonEmptyBody(command.TextBody)
		if command.HTMLBody == nil && command.TextBody == nil {
			return preparedCreate{}, invalidEmail("at least one of HTML or text content is required")
		}
	} else {
		if strings.TrimSpace(*command.TemplateKey) == "" ||
			strings.TrimSpace(*command.TemplateKey) != *command.TemplateKey ||
			hasHeaderBreak(*command.TemplateKey) {
			return preparedCreate{}, invalidEmail("template key must be non-empty, trimmed, and contain no line breaks")
		}
		if command.Subject != "" || command.HTMLBody != nil || command.TextBody != nil {
			return preparedCreate{}, invalidEmail("template content cannot be combined with direct email content")
		}
	}
	if _, err := json.Marshal(command.TemplateVariables); err != nil {
		return preparedCreate{}, fmt.Errorf("%w: variables must contain JSON-compatible values: %w", domain.ErrInvalidTemplateVariables, err)
	}

	seenRecipients := make(map[string]struct{}, len(command.Recipients))
	for i := range command.Recipients {
		recipient := &command.Recipients[i]
		if err := validateAddress(recipient.EmailAddress); err != nil {
			return preparedCreate{}, fmt.Errorf("%w: %w", domain.ErrInvalidRecipient, err)
		}
		switch recipient.Type {
		case domain.RecipientTypeTo, domain.RecipientTypeCC, domain.RecipientTypeBCC:
		default:
			return preparedCreate{}, fmt.Errorf("%w: unsupported recipient type %q", domain.ErrInvalidRecipient, recipient.Type)
		}
		if recipient.DisplayName != nil &&
			(strings.TrimSpace(*recipient.DisplayName) == "" || hasHeaderBreak(*recipient.DisplayName)) {
			return preparedCreate{}, fmt.Errorf("%w: display name must be non-empty and contain no line breaks", domain.ErrInvalidRecipient)
		}
		key := string(recipient.Type) + "\x00" + recipient.EmailAddress
		if _, exists := seenRecipients[key]; exists {
			return preparedCreate{}, fmt.Errorf("%w: duplicate %s recipient %q", domain.ErrInvalidRecipient, recipient.Type, recipient.EmailAddress)
		}
		seenRecipients[key] = struct{}{}
	}
	sort.Slice(command.Recipients, func(i, j int) bool {
		left, right := command.Recipients[i], command.Recipients[j]
		if left.Type != right.Type {
			return left.Type < right.Type
		}
		if left.EmailAddress != right.EmailAddress {
			return left.EmailAddress < right.EmailAddress
		}
		return optionalString(left.DisplayName) < optionalString(right.DisplayName)
	})

	for _, attachment := range command.Attachments {
		if isZeroID(attachment.FileID) {
			return preparedCreate{}, fmt.Errorf("%w: file ID is required", domain.ErrInvalidAttachment)
		}
		if strings.TrimSpace(attachment.Filename) == "" || hasHeaderBreak(attachment.Filename) {
			return preparedCreate{}, fmt.Errorf("%w: filename must be non-empty and contain no line breaks", domain.ErrInvalidAttachment)
		}
		if attachment.MIMEType != nil {
			if strings.TrimSpace(*attachment.MIMEType) == "" {
				return preparedCreate{}, fmt.Errorf("%w: MIME type must be non-empty when supplied", domain.ErrInvalidAttachment)
			}
			if _, _, err := mime.ParseMediaType(*attachment.MIMEType); err != nil {
				return preparedCreate{}, fmt.Errorf("%w: invalid MIME type: %w", domain.ErrInvalidAttachment, err)
			}
		}
		if attachment.FileSizeBytes != nil && *attachment.FileSizeBytes < 0 {
			return preparedCreate{}, fmt.Errorf("%w: file size cannot be negative", domain.ErrInvalidAttachment)
		}
	}
	sort.Slice(command.Attachments, func(i, j int) bool {
		left, right := command.Attachments[i], command.Attachments[j]
		if left.FileID != right.FileID {
			return string(left.FileID[:]) < string(right.FileID[:])
		}
		if left.Filename != right.Filename {
			return left.Filename < right.Filename
		}
		if optionalString(left.MIMEType) != optionalString(right.MIMEType) {
			return optionalString(left.MIMEType) < optionalString(right.MIMEType)
		}
		return optionalInt64(left.FileSizeBytes) < optionalInt64(right.FileSizeBytes)
	})

	metadata, err := canonicalMetadata(command.Metadata)
	if err != nil {
		return preparedCreate{}, fmt.Errorf("%w: metadata must be valid JSON: %w", domain.ErrInvalidEmail, err)
	}
	command.Metadata = metadata
	if command.TemplateVariables == nil {
		command.TemplateVariables = map[string]any{}
	}

	fingerprint, err := createFingerprint(command)
	if err != nil {
		return preparedCreate{}, fmt.Errorf("%w: cannot fingerprint request: %w", domain.ErrInvalidEmail, err)
	}
	return preparedCreate{
		command:     command,
		priority:    command.Priority,
		metadata:    metadata,
		fingerprint: fingerprint,
	}, nil
}

func validateSchedule(command CreateEmailCommand, now time.Time) error {
	if command.ScheduledAt != nil && command.ScheduledAt.Before(now) {
		return invalidEmail("scheduled time cannot be in the past")
	}
	return nil
}

func canonicalMetadata(raw json.RawMessage) (json.RawMessage, error) {
	if len(raw) == 0 {
		return json.RawMessage("{}"), nil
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
	return json.RawMessage(encoded), err
}

func createFingerprint(command CreateEmailCommand) (string, error) {
	payload, err := json.Marshal(command)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(payload)
	return hex.EncodeToString(digest[:]), nil
}

func validateAddress(address string) error {
	parsed, err := mail.ParseAddress(address)
	if err != nil || parsed.Address != address || strings.TrimSpace(address) != address {
		return fmt.Errorf("%w: malformed email address", domain.ErrInvalidEmail)
	}
	return nil
}

func nonEmptyBody(body *string) *string {
	if body == nil || strings.TrimSpace(*body) == "" {
		return nil
	}
	return body
}

func invalidEmail(reason string) error {
	return fmt.Errorf("%w: %s", domain.ErrInvalidEmail, reason)
}

func hasHeaderBreak(value string) bool {
	return strings.ContainsAny(value, "\r\n")
}

func isZeroID(id domain.ID) bool {
	return id == (domain.ID{})
}

func optionalString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func optionalInt64(value *int64) int64 {
	if value == nil {
		return -1
	}
	return *value
}
