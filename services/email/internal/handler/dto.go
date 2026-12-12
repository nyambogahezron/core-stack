package handler

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"

	domain "github.com/nyambogahezron/core-stack/services/email/internal/model"
	"github.com/nyambogahezron/core-stack/services/email/internal/service"
)

type createEmailRequest struct {
	SenderName        *string             `json:"sender_name,omitempty"`
	SenderEmail       string              `json:"sender_email"`
	Recipients        []recipientRequest  `json:"recipients"`
	Subject           string              `json:"subject,omitempty"`
	HTMLBody          *string             `json:"html_body,omitempty"`
	TextBody          *string             `json:"text_body,omitempty"`
	TemplateKey       *string             `json:"template_key,omitempty"`
	TemplateVariables map[string]any      `json:"template_variables,omitempty"`
	Metadata          json.RawMessage     `json:"metadata,omitempty"`
	Priority          int16               `json:"priority,omitempty"`
	ScheduledAt       *time.Time          `json:"scheduled_at,omitempty"`
	Attachments       []attachmentRequest `json:"attachments,omitempty"`
}

type recipientRequest struct {
	Type         string  `json:"type"`
	EmailAddress string  `json:"email"`
	DisplayName  *string `json:"name,omitempty"`
}

type attachmentRequest struct {
	FileID        string  `json:"file_id"`
	Filename      string  `json:"filename"`
	MIMEType      *string `json:"mime_type,omitempty"`
	FileSizeBytes *int64  `json:"file_size_bytes,omitempty"`
}

type emailResponse struct {
	ID                string          `json:"id"`
	TemplateID        *string         `json:"template_id,omitempty"`
	TemplateVersionID *string         `json:"template_version_id,omitempty"`
	SenderName        *string         `json:"sender_name,omitempty"`
	SenderEmail       string          `json:"sender_email"`
	Subject           string          `json:"subject"`
	HTMLBody          *string         `json:"html_body,omitempty"`
	TextBody          *string         `json:"text_body,omitempty"`
	Metadata          json.RawMessage `json:"metadata,omitempty"`
	Priority          int16           `json:"priority"`
	Status            string          `json:"status"`
	ScheduledAt       time.Time       `json:"scheduled_at"`
	CreatedAt         time.Time       `json:"created_at"`
	UpdatedAt         time.Time       `json:"updated_at"`
	SentAt            *time.Time      `json:"sent_at,omitempty"`
	CompletedAt       *time.Time      `json:"completed_at,omitempty"`
	RetryCount        int32           `json:"retry_count"`
}

type recipientResponse struct {
	ID           string     `json:"id"`
	Type         string     `json:"type"`
	EmailAddress string     `json:"email"`
	DisplayName  *string    `json:"name,omitempty"`
	Status       string     `json:"status"`
	DeliveredAt  *time.Time `json:"delivered_at,omitempty"`
}

type attachmentResponse struct {
	ID            string  `json:"id"`
	FileID        string  `json:"file_id"`
	Filename      string  `json:"filename"`
	MIMEType      *string `json:"mime_type,omitempty"`
	FileSizeBytes *int64  `json:"file_size_bytes,omitempty"`
}

type createEmailResponse struct {
	Email       emailResponse        `json:"email"`
	Recipients  []recipientResponse  `json:"recipients"`
	Attachments []attachmentResponse `json:"attachments"`
	Replayed    bool                 `json:"replayed"`
}

type emailDetailsResponse struct {
	Email      emailResponse       `json:"email"`
	Recipients []recipientResponse `json:"recipients"`
}

type emailListResponse struct {
	Items []emailResponse `json:"items"`
}

type emailEventResponse struct {
	ID         string          `json:"id"`
	EmailID    string          `json:"email_id"`
	Type       string          `json:"type"`
	Data       json.RawMessage `json:"data"`
	OccurredAt time.Time       `json:"occurred_at"`
}

type emailEventListResponse struct {
	Items []emailEventResponse `json:"items"`
}

type errorResponse struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func createCommandFromRequest(
	request createEmailRequest,
	applicationID domain.ID,
	idempotencyKey *string,
) (service.CreateEmailCommand, error) {
	recipients := make([]service.RecipientInput, len(request.Recipients))
	for i, recipient := range request.Recipients {
		recipients[i] = service.RecipientInput{
			Type:         domain.RecipientType(recipient.Type),
			EmailAddress: recipient.EmailAddress,
			DisplayName:  recipient.DisplayName,
		}
	}

	attachments := make([]service.AttachmentInput, len(request.Attachments))
	for i, attachment := range request.Attachments {
		fileID, err := parseID(attachment.FileID)
		if err != nil {
			return service.CreateEmailCommand{}, err
		}
		attachments[i] = service.AttachmentInput{
			FileID:        fileID,
			Filename:      attachment.Filename,
			MIMEType:      attachment.MIMEType,
			FileSizeBytes: attachment.FileSizeBytes,
		}
	}

	return service.CreateEmailCommand{
		ApplicationID:     applicationID,
		SenderName:        request.SenderName,
		SenderEmail:       request.SenderEmail,
		Recipients:        recipients,
		Subject:           request.Subject,
		HTMLBody:          request.HTMLBody,
		TextBody:          request.TextBody,
		TemplateKey:       request.TemplateKey,
		TemplateVariables: request.TemplateVariables,
		Metadata:          request.Metadata,
		Priority:          request.Priority,
		IdempotencyKey:    idempotencyKey,
		ScheduledAt:       request.ScheduledAt,
		Attachments:       attachments,
	}, nil
}

func emailResponseFromDomain(value domain.Email) emailResponse {
	return emailResponse{
		ID:                formatID(value.ID),
		TemplateID:        optionalID(value.TemplateID),
		TemplateVersionID: optionalID(value.TemplateVersionID),
		SenderName:        value.SenderName,
		SenderEmail:       value.SenderEmail,
		Subject:           value.Subject,
		HTMLBody:          value.HTMLBody,
		TextBody:          value.TextBody,
		Metadata:          value.Metadata,
		Priority:          value.Priority,
		Status:            string(value.Status),
		ScheduledAt:       value.ScheduledAt,
		CreatedAt:         value.CreatedAt,
		UpdatedAt:         value.UpdatedAt,
		SentAt:            value.SentAt,
		CompletedAt:       value.CompletedAt,
		RetryCount:        value.RetryCount,
	}
}

func recipientResponseFromDomain(value domain.Recipient) recipientResponse {
	return recipientResponse{
		ID:           formatID(value.ID),
		Type:         string(value.Type),
		EmailAddress: value.EmailAddress,
		DisplayName:  value.DisplayName,
		Status:       string(value.Status),
		DeliveredAt:  value.DeliveredAt,
	}
}

func attachmentResponseFromDomain(value domain.Attachment) attachmentResponse {
	return attachmentResponse{
		ID:            formatID(value.ID),
		FileID:        formatID(value.FileID),
		Filename:      value.Filename,
		MIMEType:      value.MIMEType,
		FileSizeBytes: value.FileSizeBytes,
	}
}

func emailEventResponseFromDomain(value domain.EmailEvent) emailEventResponse {
	return emailEventResponse{
		ID:         formatID(value.ID),
		EmailID:    formatID(value.EmailID),
		Type:       value.Type,
		Data:       value.Data,
		OccurredAt: value.OccurredAt,
	}
}

func formatID(id domain.ID) string {
	encoded := hex.EncodeToString(id[:])
	return encoded[:8] + "-" + encoded[8:12] + "-" + encoded[12:16] + "-" +
		encoded[16:20] + "-" + encoded[20:]
}

func optionalID(id *domain.ID) *string {
	if id == nil {
		return nil
	}
	value := formatID(*id)
	return &value
}

func parseID(value string) (domain.ID, error) {
	if len(value) != 36 ||
		value[8] != '-' ||
		value[13] != '-' ||
		value[18] != '-' ||
		value[23] != '-' {
		return domain.ID{}, errors.New("invalid UUID")
	}
	encoded := strings.ReplaceAll(value, "-", "")
	decoded, err := hex.DecodeString(encoded)
	if err != nil || len(decoded) != 16 {
		return domain.ID{}, errors.New("invalid UUID")
	}
	var id domain.ID
	copy(id[:], decoded)
	return id, nil
}
