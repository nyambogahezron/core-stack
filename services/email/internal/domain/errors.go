package domain

import "errors"

var (
	ErrNotFound            = errors.New("record not found")
	ErrConflict            = errors.New("record conflict")
	ErrInvalidData         = errors.New("invalid persistence data")
	ErrInvalidArgument     = errors.New("invalid repository argument")
	ErrPersistence         = errors.New("persistence failure")
	ErrTransactionRequired = errors.New("operation requires a transaction")

	ErrInvalidEmail             = errors.New("invalid email")
	ErrInvalidRecipient         = errors.New("invalid recipient")
	ErrInvalidAttachment        = errors.New("invalid attachment")
	ErrInvalidTemplate          = errors.New("invalid email template")
	ErrInvalidTemplateVariables = errors.New("invalid template variables")
	ErrEmailNotFound            = errors.New("email not found")
	ErrTemplateNotFound         = errors.New("email template not found")
	ErrTemplateInactive         = errors.New("email template is inactive")
	ErrTemplateRendererRequired = errors.New("template renderer is required")
	ErrTemplateRender           = errors.New("template rendering failed")
	ErrIdempotencyConflict      = errors.New("idempotency key was reused with different request data")
	ErrApplicationMismatch      = errors.New("application ownership mismatch")
	ErrInvalidEmailStatus       = errors.New("invalid email status transition")
	ErrEmailStateConflict       = errors.New("email status changed concurrently")
)
