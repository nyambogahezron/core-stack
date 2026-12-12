package tests

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	db "github.com/nyambogahezron/core-stack/services/email/database/sqlc"
	"github.com/nyambogahezron/core-stack/services/email/internal/service"
)

func TestEmailStatusTransitionRules(t *testing.T) {
	tests := []struct {
		from  service.EmailStatus
		to    service.EmailStatus
		allow bool
	}{
		{service.EmailStatusDraft, service.EmailStatusQueued, true},
		{service.EmailStatusDraft, service.EmailStatusCancelled, true},
		{service.EmailStatusQueued, service.EmailStatusProcessing, true},
		{service.EmailStatusQueued, service.EmailStatusCancelled, true},
		{service.EmailStatusProcessing, service.EmailStatusSent, true},
		{service.EmailStatusProcessing, service.EmailStatusFailed, true},
		{service.EmailStatusProcessing, service.EmailStatusRetryScheduled, true},
		{service.EmailStatusSent, service.EmailStatusDelivered, true},
		{service.EmailStatusRetryScheduled, service.EmailStatusCancelled, true},
		{service.EmailStatusSent, service.EmailStatusCancelled, false},
		{service.EmailStatusDelivered, service.EmailStatusFailed, false},
		{service.EmailStatusCancelled, service.EmailStatusProcessing, false},
	}
	for _, test := range tests {
		email := service.Email{Status: test.from}
		err := email.TransitionTo(test.to)
		if test.allow {
			if err != nil || email.Status != test.to {
				t.Errorf("%s -> %s: status=%s error=%v", test.from, test.to, email.Status, err)
			}
			continue
		}
		if !errors.Is(err, service.ErrInvalidEmailStatus) || email.Status != test.from {
			t.Errorf("rejected %s -> %s: status=%s error=%v", test.from, test.to, email.Status, err)
		}
	}
}

func TestCreateEmailValidatesBeforeDatabaseUse(t *testing.T) {
	pool, err := pgxpool.New(context.Background(), "postgres://test:test@localhost:5432/email_test")
	if err != nil {
		t.Fatalf("create lazy PostgreSQL pool: %v", err)
	}
	defer pool.Close()
	app, err := service.NewService(pool, db.New(pool), nil)
	if err != nil {
		t.Fatal(err)
	}
	id := service.ID{15: 1}
	valid := service.CreateEmailCommand{
		ApplicationID: id,
		SenderEmail:   "sender@example.test",
		Recipients: []service.RecipientInput{{
			Type: service.RecipientTypeTo, EmailAddress: "recipient@example.test",
		}},
		Subject:  "Hello",
		TextBody: stringPointer("body"),
	}
	tests := []struct {
		name string
		edit func(*service.CreateEmailCommand)
		want error
	}{
		{
			name: "invalid sender",
			edit: func(command *service.CreateEmailCommand) { command.SenderEmail = "not an address" },
			want: service.ErrInvalidEmail,
		},
		{
			name: "duplicate recipient",
			edit: func(command *service.CreateEmailCommand) {
				command.Recipients = append(command.Recipients, command.Recipients[0])
			},
			want: service.ErrInvalidRecipient,
		},
		{
			name: "missing content",
			edit: func(command *service.CreateEmailCommand) { command.TextBody = nil },
			want: service.ErrInvalidEmail,
		},
		{
			name: "negative attachment size",
			edit: func(command *service.CreateEmailCommand) {
				size := int64(-1)
				command.Attachments = []service.AttachmentInput{{FileID: service.ID{15: 2}, Filename: "file.bin", FileSizeBytes: &size}}
			},
			want: service.ErrInvalidAttachment,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			command := valid
			command.Recipients = append([]service.RecipientInput(nil), valid.Recipients...)
			test.edit(&command)
			if _, err := app.CreateEmail(context.Background(), command); !errors.Is(err, test.want) {
				t.Fatalf("CreateEmail() error=%v, want errors.Is(_, %v)", err, test.want)
			}
		})
	}
}
