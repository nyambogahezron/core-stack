package validation

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"mime"
	"sort"
	"strings"
	"time"
)

type RecipientInput struct {
	Type         string
	EmailAddress string
	DisplayName  *string
}

type AttachmentInput struct {
	FileID        [16]byte
	Filename      string
	MIMEType      *string
	FileSizeBytes *int64
}

type CreateEmailInput struct {
	ApplicationID     [16]byte
	SenderName        *string
	SenderEmail       string
	Recipients        []RecipientInput
	Subject           string
	HTMLBody          *string
	TextBody          *string
	TemplateKey       *string
	TemplateVariables map[string]any
	Metadata          json.RawMessage
	Priority          int16
	IdempotencyKey    *string
	ScheduledAt       *time.Time
	Attachments       []AttachmentInput
}

type PreparedCreateEmail struct {
	Input       CreateEmailInput
	Priority    int16
	Metadata    json.RawMessage
	Fingerprint string
}

func PrepareCreateEmail(command CreateEmailInput) (PreparedCreateEmail, error) {
	command.Recipients = append([]RecipientInput(nil), command.Recipients...)
	command.Attachments = append([]AttachmentInput(nil), command.Attachments...)
	if IsZeroID(command.ApplicationID) {
		return PreparedCreateEmail{}, fmt.Errorf("application ID is required: %w", ErrInvalidArgument)
	}
	if !Address(command.SenderEmail) {
		return PreparedCreateEmail{}, fmt.Errorf("sender email: %w: malformed email address", ErrInvalidEmail)
	}
	if command.SenderName != nil && (strings.TrimSpace(*command.SenderName) == "" || HasHeaderBreak(*command.SenderName)) {
		return PreparedCreateEmail{}, InvalidEmail("sender name must be non-empty and contain no line breaks")
	}
	if len(command.Recipients) == 0 {
		return PreparedCreateEmail{}, fmt.Errorf("%w: at least one recipient is required", ErrInvalidRecipient)
	}
	if command.Priority < 0 || command.Priority > 5 {
		return PreparedCreateEmail{}, InvalidEmail("priority must be between 1 and 5, or zero for the default")
	}
	if command.Priority == 0 {
		command.Priority = 3
	}
	if command.IdempotencyKey != nil &&
		(strings.TrimSpace(*command.IdempotencyKey) == "" || strings.TrimSpace(*command.IdempotencyKey) != *command.IdempotencyKey) {
		return PreparedCreateEmail{}, InvalidEmail("idempotency key must be non-empty and trimmed")
	}
	if command.ScheduledAt != nil {
		if command.ScheduledAt.IsZero() {
			return PreparedCreateEmail{}, InvalidEmail("scheduled time must be a non-zero timestamp")
		}
		scheduledAt := command.ScheduledAt.Round(0).UTC()
		command.ScheduledAt = &scheduledAt
	}
	if command.TemplateKey == nil {
		if len(command.TemplateVariables) != 0 {
			return PreparedCreateEmail{}, InvalidEmail("template variables require a template key")
		}
		if strings.TrimSpace(command.Subject) == "" || HasHeaderBreak(command.Subject) {
			return PreparedCreateEmail{}, InvalidEmail("subject must be non-empty and contain no line breaks")
		}
		command.HTMLBody = NonEmptyBody(command.HTMLBody)
		command.TextBody = NonEmptyBody(command.TextBody)
		if command.HTMLBody == nil && command.TextBody == nil {
			return PreparedCreateEmail{}, InvalidEmail("at least one of HTML or text content is required")
		}
	} else {
		if strings.TrimSpace(*command.TemplateKey) == "" ||
			strings.TrimSpace(*command.TemplateKey) != *command.TemplateKey ||
			HasHeaderBreak(*command.TemplateKey) {
			return PreparedCreateEmail{}, InvalidEmail("template key must be non-empty, trimmed, and contain no line breaks")
		}
		if command.Subject != "" || command.HTMLBody != nil || command.TextBody != nil {
			return PreparedCreateEmail{}, InvalidEmail("template content cannot be combined with direct email content")
		}
	}
	if _, err := json.Marshal(command.TemplateVariables); err != nil {
		return PreparedCreateEmail{}, fmt.Errorf("%w: variables must contain JSON-compatible values: %w", ErrInvalidTemplateVariables, err)
	}

	seenRecipients := make(map[string]struct{}, len(command.Recipients))
	for i := range command.Recipients {
		recipient := &command.Recipients[i]
		if !Address(recipient.EmailAddress) {
			return PreparedCreateEmail{}, fmt.Errorf("%w: %w: malformed email address", ErrInvalidRecipient, ErrInvalidEmail)
		}
		switch recipient.Type {
		case "to", "cc", "bcc":
		default:
			return PreparedCreateEmail{}, fmt.Errorf("%w: unsupported recipient type %q", ErrInvalidRecipient, recipient.Type)
		}
		if recipient.DisplayName != nil &&
			(strings.TrimSpace(*recipient.DisplayName) == "" || HasHeaderBreak(*recipient.DisplayName)) {
			return PreparedCreateEmail{}, fmt.Errorf("%w: display name must be non-empty and contain no line breaks", ErrInvalidRecipient)
		}
		key := string(recipient.Type) + "\x00" + recipient.EmailAddress
		if _, exists := seenRecipients[key]; exists {
			return PreparedCreateEmail{}, fmt.Errorf("%w: duplicate %s recipient %q", ErrInvalidRecipient, recipient.Type, recipient.EmailAddress)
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
		if IsZeroID(attachment.FileID) {
			return PreparedCreateEmail{}, fmt.Errorf("%w: file ID is required", ErrInvalidAttachment)
		}
		if strings.TrimSpace(attachment.Filename) == "" || HasHeaderBreak(attachment.Filename) {
			return PreparedCreateEmail{}, fmt.Errorf("%w: filename must be non-empty and contain no line breaks", ErrInvalidAttachment)
		}
		if attachment.MIMEType != nil {
			if strings.TrimSpace(*attachment.MIMEType) == "" {
				return PreparedCreateEmail{}, fmt.Errorf("%w: MIME type must be non-empty when supplied", ErrInvalidAttachment)
			}
			if _, _, err := mime.ParseMediaType(*attachment.MIMEType); err != nil {
				return PreparedCreateEmail{}, fmt.Errorf("%w: invalid MIME type: %w", ErrInvalidAttachment, err)
			}
		}
		if attachment.FileSizeBytes != nil && *attachment.FileSizeBytes < 0 {
			return PreparedCreateEmail{}, fmt.Errorf("%w: file size cannot be negative", ErrInvalidAttachment)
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
	metadata, err := CanonicalJSON(command.Metadata, true)
	if err != nil {
		return PreparedCreateEmail{}, fmt.Errorf("%w: metadata must be valid JSON: %w", ErrInvalidEmail, err)
	}
	command.Metadata = metadata
	if command.TemplateVariables == nil {
		command.TemplateVariables = map[string]any{}
	}
	fingerprint, err := createFingerprint(command)
	if err != nil {
		return PreparedCreateEmail{}, fmt.Errorf("%w: cannot fingerprint request: %w", ErrInvalidEmail, err)
	}
	return PreparedCreateEmail{
		Input: command, Priority: command.Priority, Metadata: metadata, Fingerprint: fingerprint,
	}, nil
}

func createFingerprint(command CreateEmailInput) (string, error) {
	payload, err := json.Marshal(command)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(payload)
	return hex.EncodeToString(digest[:]), nil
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
