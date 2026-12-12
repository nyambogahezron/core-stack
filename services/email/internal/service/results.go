package service

import domain "github.com/nyambogahezron/core-stack/services/email/internal/model"

type CreateEmailResult struct {
	Email       domain.Email
	Recipients  []domain.Recipient
	Attachments []domain.Attachment
	Replayed    bool
}

type ResolvedTemplate struct {
	Template domain.EmailTemplate
	Version  domain.EmailTemplateVersion
	Content  RenderedContent
}
