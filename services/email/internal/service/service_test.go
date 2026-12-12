package service

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	domain "github.com/nyambogahezron/core-stack/services/email/internal/model"
)

type rendererFunc func(context.Context, domain.EmailTemplateVersion, map[string]any) (RenderedContent, error)

func (f rendererFunc) Render(
	ctx context.Context,
	version domain.EmailTemplateVersion,
	variables map[string]any,
) (RenderedContent, error) {
	return f(ctx, version, variables)
}

func newTestService(t *testing.T, renderer TemplateRenderer) (*Service, *memoryDB, domain.ID, *time.Time) {
	t.Helper()
	db := newMemoryDB()
	applicationID := testID(1)
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	service, err := NewService(Dependencies{
		Emails:       db,
		Templates:    db,
		Attachments:  memoryAttachmentReader{db: db},
		Events:       memoryEventReader{db: db},
		Transactions: memoryTransactionManager{db: db},
		Renderer:     renderer,
		Clock:        func() time.Time { return now },
	})
	if err != nil {
		t.Fatal(err)
	}
	return service, db, applicationID, &now
}

func validCreateCommand(applicationID domain.ID) CreateEmailCommand {
	key := "request-1"
	html := "<p>Hello</p>"
	return CreateEmailCommand{
		ApplicationID:  applicationID,
		SenderEmail:    "sender@example.com",
		Recipients:     []RecipientInput{{Type: domain.RecipientTypeTo, EmailAddress: "recipient@example.com"}},
		Subject:        "Hello",
		HTMLBody:       &html,
		IdempotencyKey: &key,
		Metadata:       []byte(`{"source":"test"}`),
	}
}

func testID(value byte) domain.ID {
	var id domain.ID
	id[len(id)-1] = value
	return id
}

func TestCreateEmailPersistsRelatedRecordsAtomically(t *testing.T) {
	service, db, applicationID, _ := newTestService(t, nil)
	command := validCreateCommand(applicationID)
	fileID := testID(40)
	filename := "report.pdf"
	mimeType := "application/pdf"
	size := int64(1024)
	command.Attachments = []AttachmentInput{{
		FileID:        fileID,
		Filename:      filename,
		MIMEType:      &mimeType,
		FileSizeBytes: &size,
	}}

	result, err := service.CreateEmail(context.Background(), command)
	if err != nil {
		t.Fatalf("CreateEmail() error = %v", err)
	}
	if result.Email.Status != domain.EmailStatusQueued {
		t.Fatalf("email status = %q, want queued", result.Email.Status)
	}
	if len(result.Recipients) != 1 || result.Recipients[0].Status != domain.RecipientStatusPending {
		t.Fatalf("recipients = %#v, want one pending recipient", result.Recipients)
	}
	if len(result.Attachments) != 1 || result.Attachments[0].FileID != fileID {
		t.Fatalf("attachments = %#v, want persisted file reference", result.Attachments)
	}
	if result.Replayed {
		t.Fatal("first create was marked as an idempotent replay")
	}

	state := db.memorySnapshot()
	if got := len(state.events[result.Email.ID]); got != 2 {
		t.Fatalf("event count = %d, want accepted and queued events", got)
	}
	if got := string(state.events[result.Email.ID][0].Data); got == "{}" {
		t.Fatal("accepted event does not contain the idempotency fingerprint")
	}
}

func TestCreateEmailRollsBackWhenRelatedRecordFails(t *testing.T) {
	service, db, applicationID, _ := newTestService(t, nil)
	failure := errors.New("attachment repository unavailable")
	db.attachmentFail = failure
	command := validCreateCommand(applicationID)
	command.Attachments = []AttachmentInput{{FileID: testID(41), Filename: "file.bin"}}

	_, err := service.CreateEmail(context.Background(), command)
	if !errors.Is(err, failure) {
		t.Fatalf("CreateEmail() error = %v, want wrapped attachment failure", err)
	}
	if got := db.countEmails(); got != 0 {
		t.Fatalf("email count after rollback = %d, want 0", got)
	}
}

func TestCreateEmailValidatesCommand(t *testing.T) {
	empty := ""
	past := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		name string
		edit func(*CreateEmailCommand)
		want error
	}{
		{
			name: "missing application",
			edit: func(command *CreateEmailCommand) { command.ApplicationID = domain.ID{} },
			want: domain.ErrInvalidArgument,
		},
		{
			name: "invalid sender",
			edit: func(command *CreateEmailCommand) { command.SenderEmail = "not-an-address" },
			want: domain.ErrInvalidEmail,
		},
		{
			name: "duplicate recipient",
			edit: func(command *CreateEmailCommand) {
				command.Recipients = append(command.Recipients, command.Recipients[0])
			},
			want: domain.ErrInvalidRecipient,
		},
		{
			name: "unsupported recipient type",
			edit: func(command *CreateEmailCommand) { command.Recipients[0].Type = "reply_to" },
			want: domain.ErrInvalidRecipient,
		},
		{
			name: "no content",
			edit: func(command *CreateEmailCommand) {
				command.Subject = " "
				command.HTMLBody = nil
			},
			want: domain.ErrInvalidEmail,
		},
		{
			name: "template mixed with direct content",
			edit: func(command *CreateEmailCommand) {
				key := "welcome"
				command.TemplateKey = &key
				command.Subject = "direct subject"
			},
			want: domain.ErrInvalidEmail,
		},
		{
			name: "invalid attachment size",
			edit: func(command *CreateEmailCommand) {
				size := int64(-1)
				command.Attachments = []AttachmentInput{{FileID: testID(42), Filename: "file.bin", FileSizeBytes: &size}}
			},
			want: domain.ErrInvalidAttachment,
		},
		{
			name: "invalid MIME type",
			edit: func(command *CreateEmailCommand) {
				mimeType := "not a mime type"
				command.Attachments = []AttachmentInput{{FileID: testID(42), Filename: "file.bin", MIMEType: &mimeType}}
			},
			want: domain.ErrInvalidAttachment,
		},
		{
			name: "past schedule",
			edit: func(command *CreateEmailCommand) { command.ScheduledAt = &past },
			want: domain.ErrInvalidEmail,
		},
		{
			name: "empty idempotency key",
			edit: func(command *CreateEmailCommand) { command.IdempotencyKey = &empty },
			want: domain.ErrInvalidEmail,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			service, _, applicationID, _ := newTestService(t, nil)
			command := validCreateCommand(applicationID)
			test.edit(&command)
			_, err := service.CreateEmail(context.Background(), command)
			if !errors.Is(err, test.want) {
				t.Fatalf("CreateEmail() error = %v, want errors.Is(_, %v)", err, test.want)
			}
		})
	}
}

func TestIdempotencyReturnsOriginalAndRejectsChangedRequest(t *testing.T) {
	service, db, applicationID, now := newTestService(t, nil)
	command := validCreateCommand(applicationID)
	command.Recipients = append(command.Recipients, RecipientInput{
		Type:         domain.RecipientTypeCC,
		EmailAddress: "copy@example.com",
	})
	command.Metadata = []byte(`{"source":"test","campaign":"launch"}`)
	scheduledAt := now.Add(time.Hour)
	command.ScheduledAt = &scheduledAt
	first, err := service.CreateEmail(context.Background(), command)
	if err != nil {
		t.Fatal(err)
	}

	*now = now.Add(2 * time.Hour)
	command.Recipients[0], command.Recipients[1] = command.Recipients[1], command.Recipients[0]
	command.Metadata = []byte(`{"campaign":"launch","source":"test"}`)
	replay, err := service.CreateEmail(context.Background(), command)
	if err != nil {
		t.Fatalf("replayed request after scheduled time: %v", err)
	}
	if !replay.Replayed || replay.Email.ID != first.Email.ID || len(replay.Recipients) != 2 {
		t.Fatalf("replay = %#v, want original email %v", replay, first.Email.ID)
	}

	command.Subject = "Different request"
	_, err = service.CreateEmail(context.Background(), command)
	if !errors.Is(err, domain.ErrIdempotencyConflict) {
		t.Fatalf("changed request error = %v, want ErrIdempotencyConflict", err)
	}
	if got := db.countEmails(); got != 1 {
		t.Fatalf("email count = %d, want 1", got)
	}
}

func TestConcurrentIdempotentCreateReturnsOneEmail(t *testing.T) {
	service, db, applicationID, _ := newTestService(t, nil)
	command := validCreateCommand(applicationID)
	const count = 12

	results := make([]CreateEmailResult, count)
	errorsByCall := make([]error, count)
	var wait sync.WaitGroup
	for i := 0; i < count; i++ {
		wait.Add(1)
		go func(index int) {
			defer wait.Done()
			results[index], errorsByCall[index] = service.CreateEmail(context.Background(), command)
		}(i)
	}
	wait.Wait()

	var emailID domain.ID
	for i, err := range errorsByCall {
		if err != nil {
			t.Fatalf("call %d error = %v", i, err)
		}
		if emailID == (domain.ID{}) {
			emailID = results[i].Email.ID
		}
		if results[i].Email.ID != emailID {
			t.Fatalf("call %d returned email %v, want %v", i, results[i].Email.ID, emailID)
		}
	}
	if got := db.countEmails(); got != 1 {
		t.Fatalf("email count = %d, want 1", got)
	}
}

func TestTemplateResolutionAndCreation(t *testing.T) {
	renderer := rendererFunc(func(
		_ context.Context,
		version domain.EmailTemplateVersion,
		variables map[string]any,
	) (RenderedContent, error) {
		name, _ := variables["name"].(string)
		html := "<h1>Hello " + name + "</h1>"
		return RenderedContent{
			Subject:  "Welcome " + name,
			HTMLBody: &html,
		}, nil
	})
	service, db, applicationID, _ := newTestService(t, renderer)
	templateID, versionID := testID(20), testID(21)
	db.addTemplate(
		domain.EmailTemplate{
			ID:             templateID,
			ApplicationID:  applicationID,
			Key:            "welcome",
			Active:         true,
			CurrentVersion: 2,
		},
		domain.EmailTemplateVersion{
			ID:                  versionID,
			TemplateID:          templateID,
			Version:             2,
			VariableDefinitions: []byte(`{"name":{"required":true}}`),
		},
	)

	resolved, err := service.ResolveTemplate(context.Background(), applicationID, "welcome", map[string]any{"name": "Ada"})
	if err != nil {
		t.Fatalf("ResolveTemplate() error = %v", err)
	}
	if resolved.Version.ID != versionID || resolved.Content.Subject != "Welcome Ada" {
		t.Fatalf("resolved template = %#v", resolved)
	}

	command := validCreateCommand(applicationID)
	command.Subject = ""
	command.HTMLBody = nil
	key := "welcome"
	command.TemplateKey = &key
	command.TemplateVariables = map[string]any{"name": "Ada"}
	result, err := service.CreateEmail(context.Background(), command)
	if err != nil {
		t.Fatalf("CreateEmail(template) error = %v", err)
	}
	if result.Email.TemplateID == nil || *result.Email.TemplateID != templateID ||
		result.Email.TemplateVersionID == nil || *result.Email.TemplateVersionID != versionID {
		t.Fatalf("template references = (%v, %v)", result.Email.TemplateID, result.Email.TemplateVersionID)
	}
	if result.Email.Subject != "Welcome Ada" {
		t.Fatalf("created subject = %q, want rendered subject", result.Email.Subject)
	}
}

func TestTemplateErrorsAndApplicationIsolation(t *testing.T) {
	service, db, applicationID, _ := newTestService(t, rendererFunc(func(
		context.Context,
		domain.EmailTemplateVersion,
		map[string]any,
	) (RenderedContent, error) {
		body := "body"
		return RenderedContent{Subject: "subject", TextBody: &body}, nil
	}))
	templateID, versionID := testID(30), testID(31)
	template := domain.EmailTemplate{
		ID:             templateID,
		ApplicationID:  applicationID,
		Key:            "welcome",
		Active:         true,
		CurrentVersion: 1,
	}
	db.addTemplate(template, domain.EmailTemplateVersion{
		ID:                  versionID,
		TemplateID:          templateID,
		Version:             1,
		VariableDefinitions: []byte(`{"name":{"required":true}}`),
	})

	_, err := service.ResolveTemplate(context.Background(), applicationID, "welcome", nil)
	if !errors.Is(err, domain.ErrInvalidTemplateVariables) {
		t.Fatalf("missing variable error = %v, want ErrInvalidTemplateVariables", err)
	}
	template.Active = false
	db.addTemplate(template, domain.EmailTemplateVersion{
		ID: versionID, TemplateID: templateID, Version: 1, VariableDefinitions: []byte(`{}`),
	})
	_, err = service.ResolveTemplate(context.Background(), applicationID, "welcome", map[string]any{})
	if !errors.Is(err, domain.ErrTemplateInactive) {
		t.Fatalf("inactive template error = %v, want ErrTemplateInactive", err)
	}
	_, err = service.ResolveTemplate(context.Background(), testID(99), "welcome", map[string]any{})
	if !errors.Is(err, domain.ErrTemplateNotFound) {
		t.Fatalf("cross-application template error = %v, want ErrTemplateNotFound", err)
	}
}

func TestGetListCancelAndStatusTransitionsAreApplicationScoped(t *testing.T) {
	service, _, applicationID, _ := newTestService(t, nil)
	created, err := service.CreateEmail(context.Background(), validCreateCommand(applicationID))
	if err != nil {
		t.Fatal(err)
	}

	events, err := service.GetEmailEvents(context.Background(), applicationID, created.Email.ID)
	if err != nil || len(events) != 2 {
		t.Fatalf("GetEmailEvents() = (%d, %v), want the two lifecycle events", len(events), err)
	}
	for _, event := range events {
		if event.ApplicationID != applicationID || event.EmailID != created.Email.ID {
			t.Fatalf("event scope = (application %v, email %v)", event.ApplicationID, event.EmailID)
		}
	}
	if events, err := service.GetEmailEvents(context.Background(), testID(88), created.Email.ID); !errors.Is(err, domain.ErrEmailNotFound) || events != nil {
		t.Fatalf("cross-application GetEmailEvents() = (%v, %v), want not found", events, err)
	}

	if _, err := service.GetEmail(context.Background(), testID(88), created.Email.ID); !errors.Is(err, domain.ErrEmailNotFound) {
		t.Fatalf("cross-application GetEmail() error = %v, want ErrEmailNotFound", err)
	}
	if rows, err := service.ListEmails(context.Background(), ListEmailsCommand{ApplicationID: testID(88)}); err != nil || len(rows) != 0 {
		t.Fatalf("cross-application ListEmails() = (%d, %v), want empty result", len(rows), err)
	}
	rows, err := service.ListEmails(context.Background(), ListEmailsCommand{ApplicationID: applicationID})
	if err != nil || len(rows) != 1 {
		t.Fatalf("ListEmails() = (%d, %v), want one result", len(rows), err)
	}

	cancelled, err := service.CancelEmail(context.Background(), applicationID, created.Email.ID)
	if err != nil {
		t.Fatalf("CancelEmail() error = %v", err)
	}
	if cancelled.Status != domain.EmailStatusCancelled {
		t.Fatalf("cancelled status = %q", cancelled.Status)
	}
	if _, err := service.CancelEmail(context.Background(), applicationID, created.Email.ID); !errors.Is(err, domain.ErrInvalidEmailStatus) {
		t.Fatalf("repeated cancellation error = %v, want ErrInvalidEmailStatus", err)
	}
}

func TestListEmailsRejectsUnboundedOrInvalidFilters(t *testing.T) {
	service, _, applicationID, _ := newTestService(t, nil)
	tests := []ListEmailsCommand{
		{ApplicationID: applicationID, Limit: maxPageSize + 1},
		{ApplicationID: applicationID, Limit: 10, Offset: -1},
		{ApplicationID: applicationID, Limit: 10, Status: statusPointer("unknown")},
		{ApplicationID: applicationID, Limit: 10, Recipient: stringPointer("bad")},
	}
	for _, command := range tests {
		if _, err := service.ListEmails(context.Background(), command); !errors.Is(err, domain.ErrInvalidArgument) {
			t.Fatalf("ListEmails(%#v) error = %v, want ErrInvalidArgument", command, err)
		}
	}
}

func statusPointer(value domain.EmailStatus) *domain.EmailStatus {
	return &value
}

func stringPointer(value string) *string {
	return &value
}

func TestConcurrentCancellationAndWorkerClaimHaveOneWinner(t *testing.T) {
	service, db, applicationID, _ := newTestService(t, nil)
	created, err := service.CreateEmail(context.Background(), validCreateCommand(applicationID))
	if err != nil {
		t.Fatal(err)
	}
	outcomes := make(chan error, 2)
	var wait sync.WaitGroup
	wait.Add(2)
	go func() {
		defer wait.Done()
		_, err := service.CancelEmail(context.Background(), applicationID, created.Email.ID)
		outcomes <- err
	}()
	go func() {
		defer wait.Done()
		outcomes <- db.claimQueuedEmail(applicationID, created.Email.ID)
	}()
	wait.Wait()
	close(outcomes)

	successes := 0
	for err := range outcomes {
		if err == nil {
			successes++
		} else if !errors.Is(err, domain.ErrInvalidEmailStatus) &&
			!errors.Is(err, domain.ErrNotFound) &&
			!errors.Is(err, domain.ErrEmailStateConflict) {
			t.Fatalf("transition error = %v", err)
		}
	}
	if successes != 1 {
		t.Fatalf("successful cancellation/claim operations = %d, want exactly one", successes)
	}
}

func TestTemplateRendererErrorsArePreserved(t *testing.T) {
	renderFailure := errors.New("render failure")
	service, db, applicationID, _ := newTestService(t, rendererFunc(func(
		context.Context,
		domain.EmailTemplateVersion,
		map[string]any,
	) (RenderedContent, error) {
		return RenderedContent{}, renderFailure
	}))
	templateID, versionID := testID(50), testID(51)
	db.addTemplate(
		domain.EmailTemplate{ID: templateID, ApplicationID: applicationID, Key: "broken", Active: true, CurrentVersion: 1},
		domain.EmailTemplateVersion{ID: versionID, TemplateID: templateID, Version: 1, VariableDefinitions: []byte(`{}`)},
	)
	_, err := service.ResolveTemplate(context.Background(), applicationID, "broken", nil)
	if !errors.Is(err, domain.ErrTemplateRender) || !errors.Is(err, renderFailure) {
		t.Fatalf("render error = %v, want both template sentinel and original cause", err)
	}
}

func TestTransactionAdapterRejectsNil(t *testing.T) {
	if _, err := AdaptTransactor(nil); err == nil {
		t.Fatal("AdaptTransactor(nil) unexpectedly succeeded")
	}
}

func TestIdempotencyDigestChangesWithPayload(t *testing.T) {
	command := validCreateCommand(testID(1))
	first, err := prepareCreateCommand(command)
	if err != nil {
		t.Fatal(err)
	}
	command.Subject = "another subject"
	second, err := prepareCreateCommand(command)
	if err != nil {
		t.Fatal(err)
	}
	if first.fingerprint == second.fingerprint {
		t.Fatal("different payloads produced the same request fingerprint")
	}
}

func TestCreateEmailConflictWithoutCommittedKeyReturnsPersistenceConflict(t *testing.T) {
	service, db, applicationID, _ := newTestService(t, nil)
	db.attachmentFail = fmt.Errorf("%w: simulated conflict", domain.ErrConflict)
	command := validCreateCommand(applicationID)
	command.Attachments = []AttachmentInput{{FileID: testID(61), Filename: "duplicate.bin"}}

	_, err := service.CreateEmail(context.Background(), command)
	if !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("CreateEmail() error = %v, want original conflict", err)
	}
	if got := db.countEmails(); got != 0 {
		t.Fatalf("email count = %d, want 0", got)
	}
}
