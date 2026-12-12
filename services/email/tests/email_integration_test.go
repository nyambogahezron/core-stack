package tests

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	db "github.com/nyambogahezron/core-stack/services/email/database/sqlc"
	"github.com/nyambogahezron/core-stack/services/email/internal/service"
)

func TestEmailUseCasesAreApplicationScopedAndIdempotent(t *testing.T) {
	pool := newEmailPool(t)
	app, err := service.NewService(pool, db.New(pool), nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	applicationID, otherApplicationID := randomServiceID(t), randomServiceID(t)
	key := "integration-email-key"
	command := service.CreateEmailCommand{
		ApplicationID: applicationID,
		SenderEmail:   "sender@example.test",
		Recipients: []service.RecipientInput{{
			Type: service.RecipientTypeTo, EmailAddress: "recipient@example.test",
		}},
		Subject:        "Transactional email",
		TextBody:       stringPointer("message body"),
		IdempotencyKey: &key,
		Metadata:       []byte(`{"source":"test"}`),
		Attachments: []service.AttachmentInput{{
			FileID: randomServiceID(t), Filename: "report.txt",
		}},
	}
	created, err := app.CreateEmail(ctx, command)
	if err != nil {
		t.Fatalf("create email: %v", err)
	}
	if created.Email.Status != service.EmailStatusQueued || len(created.Recipients) != 1 ||
		created.Recipients[0].Status != service.RecipientStatusPending || len(created.Attachments) != 1 {
		t.Fatalf("unexpected create result: %+v", created)
	}
	if events, err := app.GetEmailEvents(ctx, applicationID, created.Email.ID); err != nil || len(events) != 2 {
		t.Fatalf("events = (%d, %v), want accepted and queued", len(events), err)
	}
	if _, err := app.GetEmail(ctx, otherApplicationID, created.Email.ID); !errors.Is(err, service.ErrEmailNotFound) {
		t.Fatalf("cross-application get error = %v, want ErrEmailNotFound", err)
	}
	replayed, err := app.CreateEmail(ctx, command)
	if err != nil {
		t.Fatalf("replay create: %v", err)
	}
	if !replayed.Replayed || replayed.Email.ID != created.Email.ID || len(replayed.Attachments) != 1 {
		t.Fatalf("idempotent replay = %+v", replayed)
	}
	command.Subject = "different content"
	if _, err := app.CreateEmail(ctx, command); !errors.Is(err, service.ErrIdempotencyConflict) {
		t.Fatalf("changed request error = %v, want ErrIdempotencyConflict", err)
	}
	status := service.EmailStatusQueued
	rows, err := app.ListEmails(ctx, service.ListEmailsCommand{
		ApplicationID: applicationID, Status: &status, Limit: 10,
	})
	if err != nil || len(rows) != 1 || rows[0].ID != created.Email.ID {
		t.Fatalf("list emails = (%+v, %v), want created email", rows, err)
	}
	if _, err := app.ListEmails(ctx, service.ListEmailsCommand{ApplicationID: otherApplicationID}); err != nil {
		t.Fatalf("cross-application list: %v", err)
	} else if rows, _ := app.ListEmails(ctx, service.ListEmailsCommand{ApplicationID: otherApplicationID}); len(rows) != 0 {
		t.Fatalf("cross-application list returned %d rows", len(rows))
	}
	cancelled, err := app.CancelEmail(ctx, applicationID, created.Email.ID)
	if err != nil || cancelled.Status != service.EmailStatusCancelled {
		t.Fatalf("cancel email = (%+v, %v)", cancelled, err)
	}
	if _, err := app.CancelEmail(ctx, applicationID, created.Email.ID); !errors.Is(err, service.ErrInvalidEmailStatus) {
		t.Fatalf("repeated cancellation error = %v, want ErrInvalidEmailStatus", err)
	}
}

func TestTemplateResolutionUsesScopedSQLCQueries(t *testing.T) {
	pool := newEmailPool(t)
	ctx := context.Background()
	applicationID := randomServiceID(t)
	queries := db.New(pool)
	template, err := queries.CreateEmailTemplate(ctx, db.CreateEmailTemplateParams{
		ApplicationID: serviceUUID(applicationID), Name: "Welcome", Key: "welcome", Active: true,
	})
	if err != nil {
		t.Fatalf("create template fixture: %v", err)
	}
	body := "hello"
	version, err := queries.CreateEmailTemplateVersion(ctx, db.CreateEmailTemplateVersionParams{
		Version: 1, SubjectTemplate: "Welcome", TextTemplate: pgtype.Text{String: body, Valid: true},
		VariableDefinitions: []byte(`{"name":{"required":true}}`),
		TemplateID:          template.ID, ApplicationID: serviceUUID(applicationID),
	})
	if err != nil {
		t.Fatalf("create template version fixture: %v", err)
	}
	renderer := templateRendererFunc(func(_ context.Context, got service.EmailTemplateVersion, vars map[string]any) (service.RenderedContent, error) {
		if got.ID != serviceID(version.ID) || vars["name"] != "Ada" {
			t.Fatalf("renderer received version=%v variables=%v", got.ID, vars)
		}
		rendered := "Hello Ada"
		return service.RenderedContent{Subject: "Welcome Ada", TextBody: &rendered}, nil
	})
	app, err := service.NewService(pool, db.New(pool), renderer)
	if err != nil {
		t.Fatal(err)
	}
	result, err := app.ResolveTemplate(ctx, applicationID, "welcome", map[string]any{"name": "Ada"})
	if err != nil {
		t.Fatalf("resolve template: %v", err)
	}
	if result.Template.ID != serviceID(template.ID) || result.Version.ID != serviceID(version.ID) ||
		result.Content.Subject != "Welcome Ada" {
		t.Fatalf("resolved template = %+v", result)
	}
}

type templateRendererFunc func(context.Context, service.EmailTemplateVersion, map[string]any) (service.RenderedContent, error)

func (f templateRendererFunc) Render(ctx context.Context, version service.EmailTemplateVersion, variables map[string]any) (service.RenderedContent, error) {
	return f(ctx, version, variables)
}

func newEmailPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	databaseURL := os.Getenv("CALLSTACK_EMAIL_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("set CALLSTACK_EMAIL_TEST_DATABASE_URL to a disposable PostgreSQL database to run email integration tests")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	adminPool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatalf("connect to test database: %v", err)
	}
	var random [12]byte
	if _, err := rand.Read(random[:]); err != nil {
		adminPool.Close()
		t.Fatalf("generate test schema name: %v", err)
	}
	schemaName := "email_service_test_" + hex.EncodeToString(random[:])
	if _, err := adminPool.Exec(ctx, "CREATE SCHEMA "+schemaName); err != nil {
		adminPool.Close()
		t.Fatalf("create isolated test schema: %v", err)
	}
	var testPool *pgxpool.Pool
	t.Cleanup(func() {
		if testPool != nil {
			testPool.Close()
		}
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cleanupCancel()
		if _, err := adminPool.Exec(cleanupCtx, "DROP SCHEMA IF EXISTS "+schemaName+" CASCADE"); err != nil {
			t.Errorf("drop isolated test schema: %v", err)
		}
		adminPool.Close()
	})
	config, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		t.Fatalf("parse test database URL: %v", err)
	}
	if config.ConnConfig.RuntimeParams == nil {
		config.ConnConfig.RuntimeParams = make(map[string]string)
	}
	config.ConnConfig.RuntimeParams["search_path"] = schemaName + ",public"
	testPool, err = pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatalf("create schema-scoped pool: %v", err)
	}
	if err := testPool.Ping(ctx); err != nil {
		t.Fatalf("ping test database: %v", err)
	}
	_, currentFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("resolve integration test source path")
	}
	schemaPath := filepath.Join(filepath.Dir(currentFile), "..", "database", "init_schema.sql")
	schemaSQL, err := os.ReadFile(schemaPath)
	if err != nil {
		t.Fatalf("read initial database schema: %v", err)
	}
	if _, err := testPool.Exec(ctx, string(schemaSQL), pgx.QueryExecModeSimpleProtocol); err != nil {
		t.Fatalf("apply schema to isolated test schema: %v", err)
	}
	return testPool
}

func randomServiceID(t *testing.T) service.ID {
	t.Helper()
	var id service.ID
	if _, err := rand.Read(id[:]); err != nil {
		t.Fatalf("generate ID: %v", err)
	}
	return id
}

func stringPointer(value string) *string { return &value }

func serviceUUID(id service.ID) pgtype.UUID {
	return pgtype.UUID{Bytes: [16]byte(id), Valid: true}
}

func serviceID(id pgtype.UUID) service.ID { return service.ID(id.Bytes) }
