package database_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nyambogahezron/core-stack/services/email/internal/domain"
	"github.com/nyambogahezron/core-stack/services/email/internal/infrastructure/persistence/postgres"
)

func TestEmailRepositoryIsolationAndRelatedRecords(t *testing.T) {
	fixture := newRepositoryFixture(t)
	ctx := context.Background()
	applicationID := randomID(t)
	otherApplicationID := randomID(t)
	idempotencyKey := "integration-email-key"

	email, err := fixture.repositories.Emails().Create(ctx, domain.Email{
		ApplicationID:  applicationID,
		SenderEmail:    "sender@example.test",
		Subject:        "Repository integration",
		Priority:       2,
		Status:         domain.EmailStatusQueued,
		IdempotencyKey: &idempotencyKey,
	})
	if err != nil {
		t.Fatalf("create email: %v", err)
	}
	if _, err := fixture.repositories.Emails().Get(ctx, otherApplicationID, email.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("cross-application get error = %v, want ErrNotFound", err)
	}
	if _, err := fixture.repositories.Emails().Create(ctx, domain.Email{
		ApplicationID:  applicationID,
		SenderEmail:    "sender@example.test",
		Subject:        "Duplicate idempotency key",
		IdempotencyKey: &idempotencyKey,
	}); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("duplicate idempotency error = %v, want ErrConflict", err)
	}

	recipient, err := fixture.repositories.Recipients().Add(ctx, applicationID, domain.Recipient{
		EmailID:      email.ID,
		Type:         domain.RecipientTypeTo,
		EmailAddress: "recipient@example.test",
	})
	if err != nil {
		t.Fatalf("add recipient: %v", err)
	}
	if _, err := fixture.repositories.Recipients().Add(ctx, otherApplicationID, domain.Recipient{
		EmailID:      email.ID,
		Type:         domain.RecipientTypeCC,
		EmailAddress: "wrong-tenant@example.test",
	}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("cross-application recipient insert error = %v, want ErrNotFound", err)
	}

	status := domain.EmailStatusQueued
	recipientAddress := recipient.EmailAddress
	emails, err := fixture.repositories.Emails().List(ctx, domain.EmailListFilter{
		ApplicationID: applicationID,
		Status:        &status,
		Recipient:     &recipientAddress,
		Limit:         1,
	})
	if err != nil {
		t.Fatalf("list filtered emails: %v", err)
	}
	if len(emails) != 1 || emails[0].ID != email.ID {
		t.Fatalf("filtered emails = %+v, want one matching email", emails)
	}

	details, err := fixture.repositories.Emails().GetDetails(ctx, applicationID, email.ID)
	if err != nil {
		t.Fatalf("get email details: %v", err)
	}
	if len(details.Recipients) != 1 || details.Recipients[0].ID != recipient.ID {
		t.Fatalf("email detail recipients = %+v, want inserted recipient", details.Recipients)
	}

	event, err := fixture.repositories.Events().Record(ctx, domain.EmailEvent{
		EmailID:       email.ID,
		ApplicationID: applicationID,
		Type:          "queued",
	})
	if err != nil {
		t.Fatalf("record event: %v", err)
	}
	events, err := fixture.repositories.Events().List(ctx, applicationID, email.ID)
	if err != nil {
		t.Fatalf("list events: %v", err)
	}
	if len(events) != 1 || events[0].ID != event.ID {
		t.Fatalf("events = %+v, want recorded event", events)
	}
	if _, err := fixture.repositories.Events().Record(ctx, domain.EmailEvent{
		EmailID:       email.ID,
		ApplicationID: otherApplicationID,
		Type:          "queued",
	}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("cross-application event insert error = %v, want ErrNotFound", err)
	}

	fileID := randomID(t)
	attachment, err := fixture.repositories.Attachments().Add(ctx, applicationID, domain.Attachment{
		EmailID:  email.ID,
		FileID:   fileID,
		Filename: "report.txt",
	})
	if err != nil {
		t.Fatalf("add attachment: %v", err)
	}
	if err := fixture.repositories.Attachments().Remove(ctx, otherApplicationID, email.ID, attachment.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("cross-application attachment removal error = %v, want ErrNotFound", err)
	}
	if err := fixture.repositories.Attachments().Remove(ctx, applicationID, email.ID, attachment.ID); err != nil {
		t.Fatalf("remove attachment: %v", err)
	}
}

func TestConditionalEmailCancellation(t *testing.T) {
	fixture := newRepositoryFixture(t)
	ctx := context.Background()
	applicationID := randomID(t)
	otherApplicationID := randomID(t)
	email, err := fixture.repositories.Emails().Create(ctx, domain.Email{
		ApplicationID: applicationID,
		SenderEmail:   "sender@example.test",
		Subject:       "Conditional transition",
		Status:        domain.EmailStatusQueued,
	})
	if err != nil {
		t.Fatalf("create email: %v", err)
	}

	if err := fixture.repositories.Emails().CancelIfStatus(
		ctx,
		applicationID,
		email.ID,
		domain.EmailStatusQueued,
	); err != nil {
		t.Fatalf("queued to cancelled: %v", err)
	}
	if err := fixture.repositories.Emails().CancelIfStatus(
		ctx,
		applicationID,
		email.ID,
		domain.EmailStatusQueued,
	); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("stale transition error = %v, want ErrNotFound", err)
	}
	if err := fixture.repositories.Emails().CancelIfStatus(
		ctx,
		otherApplicationID,
		email.ID,
		domain.EmailStatusCancelled,
	); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("cross-application transition error = %v, want ErrNotFound", err)
	}
	updated, err := fixture.repositories.Emails().Get(ctx, applicationID, email.ID)
	if err != nil {
		t.Fatalf("get transitioned email: %v", err)
	}
	if updated.Status != domain.EmailStatusCancelled {
		t.Fatalf("email status = %q, want cancelled", updated.Status)
	}
}

func TestTemplateProviderAttemptsAndTransactionRollback(t *testing.T) {
	fixture := newRepositoryFixture(t)
	ctx := context.Background()
	applicationID := randomID(t)
	otherApplicationID := randomID(t)

	var template domain.EmailTemplate
	var firstVersion, secondVersion domain.EmailTemplateVersion
	templateText := "Welcome message"
	err := fixture.transactor.WithinTransaction(ctx, func(uow domain.UnitOfWork) error {
		var createErr error
		template, createErr = uow.Templates().Create(ctx, domain.EmailTemplate{
			ApplicationID: applicationID,
			Name:          "Welcome",
			Key:           "welcome",
			Active:        true,
		})
		if createErr != nil {
			return createErr
		}
		firstVersion, createErr = uow.Templates().CreateVersion(ctx, applicationID, template.ID, domain.EmailTemplateVersion{
			SubjectTemplate: "Welcome",
			TextTemplate:    &templateText,
		})
		if createErr != nil {
			return createErr
		}
		secondVersion, createErr = uow.Templates().CreateVersion(ctx, applicationID, template.ID, domain.EmailTemplateVersion{
			SubjectTemplate: "Welcome back",
			TextTemplate:    &templateText,
		})
		return createErr
	})
	if err != nil {
		t.Fatalf("create versioned template in transaction: %v", err)
	}
	if firstVersion.Version != 1 || secondVersion.Version != 2 {
		t.Fatalf("template versions = (%d, %d), want (1, 2)", firstVersion.Version, secondVersion.Version)
	}
	if _, err := fixture.repositories.Templates().Get(ctx, otherApplicationID, template.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("cross-application template get error = %v, want ErrNotFound", err)
	}
	if _, err := fixture.repositories.Templates().CreateVersion(ctx, applicationID, template.ID, domain.EmailTemplateVersion{
		SubjectTemplate: "Must be transactional",
	}); !errors.Is(err, domain.ErrTransactionRequired) {
		t.Fatalf("non-transactional version creation error = %v, want ErrTransactionRequired", err)
	}

	provider, err := fixture.repositories.Providers().Create(ctx, domain.ProviderConfig{
		ApplicationID: &applicationID,
		Name:          "transactional-test",
		ProviderType:  "smtp",
		Active:        true,
	})
	if err != nil {
		t.Fatalf("create provider: %v", err)
	}
	if _, err := fixture.repositories.Providers().Get(ctx, otherApplicationID, provider.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("cross-application provider get error = %v, want ErrNotFound", err)
	}
	sharedProvider, err := fixture.repositories.Providers().Create(ctx, domain.ProviderConfig{
		Name:         "shared-test",
		ProviderType: "smtp",
		Active:       true,
	})
	if err != nil {
		t.Fatalf("create shared provider: %v", err)
	}
	if _, err := fixture.repositories.Providers().Get(ctx, applicationID, sharedProvider.ID); err != nil {
		t.Fatalf("read shared provider: %v", err)
	}
	if err := fixture.repositories.Providers().SetActive(ctx, applicationID, sharedProvider.ID, false); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("application update of shared provider error = %v, want ErrNotFound", err)
	}
	email, err := fixture.repositories.Emails().Create(ctx, domain.Email{
		ApplicationID: applicationID,
		SenderEmail:   "sender@example.test",
		Subject:       "Attempt parent",
	})
	if err != nil {
		t.Fatalf("create attempt parent email: %v", err)
	}
	attempt, err := fixture.repositories.DeliveryAttempts().Create(ctx, applicationID, domain.DeliveryAttempt{
		EmailID:          email.ID,
		ProviderConfigID: &provider.ID,
		AttemptNumber:    1,
		Status:           domain.DeliveryAttemptStatusQueued,
	})
	if err != nil {
		t.Fatalf("create delivery attempt: %v", err)
	}
	if attempt.AttemptNumber != 1 {
		t.Fatalf("attempt number = %d, want 1", attempt.AttemptNumber)
	}
	if _, err := fixture.repositories.DeliveryAttempts().Create(ctx, otherApplicationID, domain.DeliveryAttempt{
		EmailID:          email.ID,
		ProviderConfigID: &provider.ID,
		AttemptNumber:    2,
	}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("cross-application attempt creation error = %v, want ErrNotFound", err)
	}

	rollbackErr := errors.New("force rollback")
	var rolledBackEmail domain.Email
	err = fixture.transactor.WithinTransaction(ctx, func(uow domain.UnitOfWork) error {
		var createErr error
		rolledBackEmail, createErr = uow.Emails().Create(ctx, domain.Email{
			ApplicationID: applicationID,
			SenderEmail:   "sender@example.test",
			Subject:       "Should roll back",
		})
		if createErr != nil {
			return createErr
		}
		return rollbackErr
	})
	if !errors.Is(err, rollbackErr) {
		t.Fatalf("transaction error = %v, want callback error", err)
	}
	if _, err := fixture.repositories.Emails().Get(ctx, applicationID, rolledBackEmail.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("rolled-back email lookup error = %v, want ErrNotFound", err)
	}
}

func TestConcurrentEmailIdempotency(t *testing.T) {
	fixture := newRepositoryFixture(t)
	applicationID := randomID(t)
	key := "concurrent-idempotency"

	const attempts = 8
	var waitGroup sync.WaitGroup
	var mutex sync.Mutex
	created, conflicted := 0, 0
	var unexpected error
	for range attempts {
		waitGroup.Add(1)
		go func() {
			defer waitGroup.Done()
			_, err := fixture.repositories.Emails().Create(context.Background(), domain.Email{
				ApplicationID:  applicationID,
				SenderEmail:    "sender@example.test",
				Subject:        "Concurrent creation",
				IdempotencyKey: &key,
			})
			mutex.Lock()
			defer mutex.Unlock()
			switch {
			case err == nil:
				created++
			case errors.Is(err, domain.ErrConflict):
				conflicted++
			default:
				unexpected = err
			}
		}()
	}
	waitGroup.Wait()
	if unexpected != nil {
		t.Fatalf("concurrent create error: %v", unexpected)
	}
	if created != 1 || conflicted != attempts-1 {
		t.Fatalf("created=%d conflicted=%d, want created=1 conflicted=%d", created, conflicted, attempts-1)
	}
}

type repositoryFixture struct {
	repositories *postgres.Repositories
	transactor   *postgres.Transactor
}

func newRepositoryFixture(t *testing.T) repositoryFixture {
	t.Helper()
	databaseURL := os.Getenv("CALLSTACK_EMAIL_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("set CALLSTACK_EMAIL_TEST_DATABASE_URL to a disposable PostgreSQL database to run repository integration tests")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	adminConfig, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		t.Fatalf("parse test database URL: %v", err)
	}
	adminPool, err := pgxpool.NewWithConfig(ctx, adminConfig)
	if err != nil {
		t.Fatalf("connect to test database: %v", err)
	}

	var random [12]byte
	if _, err := rand.Read(random[:]); err != nil {
		adminPool.Close()
		t.Fatalf("generate test schema name: %v", err)
	}
	schemaName := "email_repository_test_" + hex.EncodeToString(random[:])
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

	testConfig, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		t.Fatalf("parse test database URL for schema-scoped pool: %v", err)
	}
	if testConfig.ConnConfig.RuntimeParams == nil {
		testConfig.ConnConfig.RuntimeParams = make(map[string]string)
	}
	testConfig.ConnConfig.RuntimeParams["search_path"] = schemaName + ",public"
	testPool, err = pgxpool.NewWithConfig(ctx, testConfig)
	if err != nil {
		t.Fatalf("create schema-scoped test pool: %v", err)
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

	repositories, err := postgres.NewRepositories(testPool)
	if err != nil {
		t.Fatalf("create repositories: %v", err)
	}
	transactor, err := postgres.NewTransactor(testPool)
	if err != nil {
		t.Fatalf("create transactor: %v", err)
	}
	return repositoryFixture{repositories: repositories, transactor: transactor}
}

func randomID(t *testing.T) domain.ID {
	t.Helper()
	var id domain.ID
	if _, err := rand.Read(id[:]); err != nil {
		t.Fatalf("generate ID: %v", err)
	}
	return id
}
