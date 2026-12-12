package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	domain "github.com/nyambogahezron/core-stack/services/email/internal/model"
	applicationemail "github.com/nyambogahezron/core-stack/services/email/internal/service"
)

type authenticatorFunc func(context.Context, string) (Principal, error)

func (f authenticatorFunc) Authenticate(ctx context.Context, token string) (Principal, error) {
	return f(ctx, token)
}

type fakeEmailApplication struct {
	createResult applicationemail.CreateEmailResult
	createErr    error
	createCalls  int
	createCmd    applicationemail.CreateEmailCommand

	emailDetails domain.EmailDetails
	getErr       error
	getCalls     int
	getAppID     domain.ID
	getEmailID   domain.ID

	emailEvents      []domain.EmailEvent
	getEventsErr     error
	getEventsCalls   int
	getEventsAppID   domain.ID
	getEventsEmailID domain.ID

	emails    []domain.Email
	listErr   error
	listCalls int
	listCmd   applicationemail.ListEmailsCommand

	cancelEmail domain.Email
	cancelErr   error
	cancelCalls int
	cancelAppID domain.ID
	cancelID    domain.ID
}

func (f *fakeEmailApplication) CreateEmail(
	_ context.Context,
	command applicationemail.CreateEmailCommand,
) (applicationemail.CreateEmailResult, error) {
	f.createCalls++
	f.createCmd = command
	return f.createResult, f.createErr
}

func (f *fakeEmailApplication) GetEmail(
	_ context.Context,
	applicationID, emailID domain.ID,
) (domain.EmailDetails, error) {
	f.getCalls++
	f.getAppID = applicationID
	f.getEmailID = emailID
	return f.emailDetails, f.getErr
}

func (f *fakeEmailApplication) GetEmailEvents(
	_ context.Context,
	applicationID, emailID domain.ID,
) ([]domain.EmailEvent, error) {
	f.getEventsCalls++
	f.getEventsAppID = applicationID
	f.getEventsEmailID = emailID
	return f.emailEvents, f.getEventsErr
}

func (f *fakeEmailApplication) ListEmails(
	_ context.Context,
	command applicationemail.ListEmailsCommand,
) ([]domain.Email, error) {
	f.listCalls++
	f.listCmd = command
	return f.emails, f.listErr
}

func (f *fakeEmailApplication) CancelEmail(
	_ context.Context,
	applicationID, emailID domain.ID,
) (domain.Email, error) {
	f.cancelCalls++
	f.cancelAppID = applicationID
	f.cancelID = emailID
	return f.cancelEmail, f.cancelErr
}

func newTestHandler(t *testing.T, app *fakeEmailApplication, auth Authenticator) *Handler {
	t.Helper()
	handler, err := NewHandler(app, auth)
	if err != nil {
		t.Fatal(err)
	}
	return handler
}

func requestWithAuth(method, target, body string, principal Principal) (*httptest.ResponseRecorder, *fakeEmailApplication) {
	app := &fakeEmailApplication{}
	auth := authenticatorFunc(func(_ context.Context, token string) (Principal, error) {
		if token != "test-token" {
			return Principal{}, ErrUnauthenticated
		}
		return principal, nil
	})
	handler, _ := NewHandler(app, auth)
	request := httptest.NewRequest(method, target, strings.NewReader(body))
	request.Header.Set("Authorization", "Bearer test-token")
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response, app
}

func testHTTPID(value byte) domain.ID {
	var id domain.ID
	id[len(id)-1] = value
	return id
}

func TestAuthenticationAndPermissionsFailClosed(t *testing.T) {
	applicationID := testHTTPID(1)
	tests := []struct {
		name          string
		authorization string
		authError     error
		principal     Principal
		wantStatus    int
		wantMessage   string
	}{
		{
			name:        "missing credential",
			wantStatus:  http.StatusUnauthorized,
			wantMessage: "valid bearer credentials are required",
		},
		{
			name:          "invalid credential",
			authorization: "Bearer invalid",
			authError:     ErrUnauthenticated,
			wantStatus:    http.StatusUnauthorized,
			wantMessage:   "valid bearer credentials are required",
		},
		{
			name:          "authentication backend failure",
			authorization: "Bearer valid",
			authError:     errors.New("private key service connection details"),
			wantStatus:    http.StatusServiceUnavailable,
			wantMessage:   "authentication service unavailable",
		},
		{
			name:          "missing application principal",
			authorization: "Bearer valid",
			principal:     Principal{Permissions: []Permission{PermissionEmailRead}},
			wantStatus:    http.StatusUnauthorized,
			wantMessage:   "valid bearer credentials are required",
		},
		{
			name:          "tenant scope unsupported",
			authorization: "Bearer valid",
			principal: Principal{
				ApplicationID: applicationID,
				TenantID:      idPointer(testHTTPID(2)),
				Permissions:   []Permission{PermissionEmailRead},
			},
			wantStatus:  http.StatusForbidden,
			wantMessage: "tenant-scoped credentials are not supported by this service",
		},
		{
			name:          "insufficient permission",
			authorization: "Bearer valid",
			principal: Principal{
				ApplicationID: applicationID,
				Permissions:   []Permission{PermissionEmailSend},
			},
			wantStatus:  http.StatusForbidden,
			wantMessage: "permission denied",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			app := &fakeEmailApplication{}
			authCalls := 0
			auth := authenticatorFunc(func(_ context.Context, token string) (Principal, error) {
				authCalls++
				if test.authError != nil {
					return Principal{}, test.authError
				}
				if test.name == "invalid credential" || token == "invalid" {
					return Principal{}, ErrUnauthenticated
				}
				return test.principal, nil
			})
			handler := newTestHandler(t, app, auth)
			request := httptest.NewRequest(http.MethodGet, "/v1/emails", nil)
			if test.authorization != "" {
				request.Header.Set("Authorization", test.authorization)
			}
			response := httptest.NewRecorder()

			handler.ServeHTTP(response, request)

			if response.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d; body: %s", response.Code, test.wantStatus, response.Body)
			}
			if !strings.Contains(response.Body.String(), test.wantMessage) {
				t.Fatalf("body = %q, want message %q", response.Body.String(), test.wantMessage)
			}
			if strings.Contains(response.Body.String(), "private key service") {
				t.Fatalf("authentication details leaked: %s", response.Body)
			}
			if test.authorization == "" && authCalls != 0 {
				t.Fatalf("authenticator called %d times without credentials", authCalls)
			}
			if app.listCalls != 0 {
				t.Fatalf("service called without valid authorization")
			}
		})
	}
}

func TestCreateEmailUsesAuthenticatedApplicationAndDTO(t *testing.T) {
	applicationID := testHTTPID(10)
	emailID := testHTTPID(11)
	fileID := testHTTPID(12)
	recipientID := testHTTPID(13)
	app := &fakeEmailApplication{
		createResult: applicationemail.CreateEmailResult{
			Email: domain.Email{
				ID:            emailID,
				ApplicationID: applicationID,
				SenderEmail:   "sender@example.com",
				Subject:       "Hello",
				Status:        domain.EmailStatusQueued,
			},
			Recipients: []domain.Recipient{{
				ID: recipientID, Type: domain.RecipientTypeTo, EmailAddress: "to@example.com",
			}},
			Attachments: []domain.Attachment{{
				ID: testHTTPID(14), FileID: fileID, Filename: "file.txt",
			}},
		},
	}
	auth := authenticatorFunc(func(_ context.Context, token string) (Principal, error) {
		if token != "api-token" {
			return Principal{}, ErrUnauthenticated
		}
		return Principal{ApplicationID: applicationID, Permissions: []Permission{PermissionEmailSend}}, nil
	})
	handler := newTestHandler(t, app, auth)
	body := `{
		"sender_email":"sender@example.com",
		"recipients":[{"type":"to","email":"to@example.com"}],
		"subject":"Hello",
		"text_body":"Message",
		"attachments":[{"file_id":"` + formatID(fileID) + `","filename":"file.txt"}]
	}`
	request := httptest.NewRequest(http.MethodPost, "/v1/emails", strings.NewReader(body))
	request.Header.Set("Authorization", "Bearer api-token")
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Idempotency-Key", "req-42")
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body: %s", response.Code, response.Body)
	}
	if app.createCalls != 1 || app.createCmd.ApplicationID != applicationID {
		t.Fatalf("create command application = %v, calls = %d", app.createCmd.ApplicationID, app.createCalls)
	}
	if app.createCmd.IdempotencyKey == nil || *app.createCmd.IdempotencyKey != "req-42" {
		t.Fatalf("idempotency key = %v", app.createCmd.IdempotencyKey)
	}
	if len(app.createCmd.Attachments) != 1 || app.createCmd.Attachments[0].FileID != fileID {
		t.Fatalf("mapped attachments = %#v", app.createCmd.Attachments)
	}
	if got := response.Header().Get("Location"); got != "/v1/emails/"+formatID(emailID) {
		t.Fatalf("Location = %q", got)
	}
	var result createEmailResponse
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Email.ID != formatID(emailID) || len(result.Recipients) != 1 || len(result.Attachments) != 1 {
		t.Fatalf("response DTO = %#v", result)
	}
}

func TestCreateEmailRejectsCallerSuppliedApplicationID(t *testing.T) {
	response, app := requestWithAuth(
		http.MethodPost,
		"/v1/emails",
		`{"application_id":"00000000-0000-0000-0000-000000000001"}`,
		Principal{ApplicationID: testHTTPID(1), Permissions: []Permission{PermissionEmailSend}},
	)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body: %s", response.Code, response.Body)
	}
	if app.createCalls != 0 {
		t.Fatalf("application service called %d times", app.createCalls)
	}
}

func TestListEmailsUsesAuthenticatedScopeAndValidatesQuery(t *testing.T) {
	applicationID := testHTTPID(20)
	app := &fakeEmailApplication{emails: []domain.Email{{ID: testHTTPID(21), ApplicationID: applicationID}}}
	auth := authenticatorFunc(func(context.Context, string) (Principal, error) {
		return Principal{ApplicationID: applicationID, Permissions: []Permission{PermissionEmailRead}}, nil
	})
	handler := newTestHandler(t, app, auth)
	request := httptest.NewRequest(
		http.MethodGet,
		"/v1/emails?status=queued&limit=10&offset=2&recipient=to%40example.com",
		nil,
	)
	request.Header.Set("Authorization", "Bearer read-token")
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body: %s", response.Code, response.Body)
	}
	if app.listCmd.ApplicationID != applicationID ||
		app.listCmd.Status == nil ||
		*app.listCmd.Status != domain.EmailStatusQueued ||
		app.listCmd.Limit != 10 ||
		app.listCmd.Offset != 2 ||
		app.listCmd.Recipient == nil ||
		*app.listCmd.Recipient != "to@example.com" {
		t.Fatalf("list command = %#v", app.listCmd)
	}

	request = httptest.NewRequest(http.MethodGet, "/v1/emails?application_id=other", nil)
	request.Header.Set("Authorization", "Bearer read-token")
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("caller-supplied application query status = %d, want 400", response.Code)
	}
}

func TestGetAndCancelRoutesUsePrincipalApplication(t *testing.T) {
	applicationID := testHTTPID(30)
	emailID := testHTTPID(31)
	app := &fakeEmailApplication{
		emailDetails: domain.EmailDetails{
			Email: domain.Email{ID: emailID, ApplicationID: applicationID, Status: domain.EmailStatusQueued},
		},
		cancelEmail: domain.Email{ID: emailID, ApplicationID: applicationID, Status: domain.EmailStatusCancelled},
	}
	auth := authenticatorFunc(func(_ context.Context, token string) (Principal, error) {
		permission := PermissionEmailRead
		if strings.Contains(token, "cancel") {
			permission = PermissionEmailCancel
		}
		return Principal{ApplicationID: applicationID, Permissions: []Permission{permission}}, nil
	})
	handler := newTestHandler(t, app, auth)

	getRequest := httptest.NewRequest(http.MethodGet, "/v1/emails/"+formatID(emailID), nil)
	getRequest.Header.Set("Authorization", "Bearer read-token")
	getResponse := httptest.NewRecorder()
	handler.ServeHTTP(getResponse, getRequest)
	if getResponse.Code != http.StatusOK || app.getAppID != applicationID || app.getEmailID != emailID {
		t.Fatalf("GET status=%d app=%v email=%v body=%s", getResponse.Code, app.getAppID, app.getEmailID, getResponse.Body)
	}

	cancelRequest := httptest.NewRequest(http.MethodPost, "/v1/emails/"+formatID(emailID)+"/cancel", nil)
	cancelRequest.Header.Set("Authorization", "Bearer cancel-token")
	cancelResponse := httptest.NewRecorder()
	handler.ServeHTTP(cancelResponse, cancelRequest)
	if cancelResponse.Code != http.StatusOK || app.cancelAppID != applicationID || app.cancelID != emailID {
		t.Fatalf("cancel status=%d app=%v email=%v body=%s", cancelResponse.Code, app.cancelAppID, app.cancelID, cancelResponse.Body)
	}
}

func TestGetEmailEventsUsesAuthenticatedApplicationAndDTO(t *testing.T) {
	applicationID := testHTTPID(32)
	emailID := testHTTPID(33)
	eventID := testHTTPID(34)
	app := &fakeEmailApplication{
		emailEvents: []domain.EmailEvent{{
			ID: eventID, EmailID: emailID, ApplicationID: applicationID,
			Type: "queued", Data: json.RawMessage(`{"source":"api"}`),
		}},
	}
	auth := authenticatorFunc(func(context.Context, string) (Principal, error) {
		return Principal{ApplicationID: applicationID, Permissions: []Permission{PermissionEmailRead}}, nil
	})
	handler := newTestHandler(t, app, auth)
	request := httptest.NewRequest(http.MethodGet, "/v1/emails/"+formatID(emailID)+"/events", nil)
	request.Header.Set("Authorization", "Bearer read-token")
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK || app.getEventsCalls != 1 ||
		app.getEventsAppID != applicationID || app.getEventsEmailID != emailID {
		t.Fatalf("status=%d calls=%d app=%v email=%v body=%s",
			response.Code, app.getEventsCalls, app.getEventsAppID, app.getEventsEmailID, response.Body)
	}
	var result emailEventListResponse
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Items) != 1 || result.Items[0].ID != formatID(eventID) ||
		result.Items[0].EmailID != formatID(emailID) || result.Items[0].Type != "queued" ||
		string(result.Items[0].Data) != `{"source":"api"}` {
		t.Fatalf("event response = %#v", result)
	}
}

func TestDomainErrorsMapToSafeHTTPResponses(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   string
		notContain string
	}{
		{"invalid input", domain.ErrInvalidEmail, http.StatusBadRequest, "invalid_request", ""},
		{"not found", domain.ErrEmailNotFound, http.StatusNotFound, "not_found", ""},
		{"idempotency conflict", domain.ErrIdempotencyConflict, http.StatusConflict, "conflict", ""},
		{"persistence detail", fmt.Errorf("%w: password=secret", domain.ErrPersistence), http.StatusServiceUnavailable, "service_unavailable", "password=secret"},
		{"unexpected error", errors.New("database password=secret"), http.StatusInternalServerError, "internal_error", "password=secret"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			app := &fakeEmailApplication{getErr: test.err}
			auth := authenticatorFunc(func(context.Context, string) (Principal, error) {
				return Principal{ApplicationID: testHTTPID(40), Permissions: []Permission{PermissionEmailRead}}, nil
			})
			handler := newTestHandler(t, app, auth)
			request := httptest.NewRequest(http.MethodGet, "/v1/emails/"+formatID(testHTTPID(41)), nil)
			request.Header.Set("Authorization", "Bearer token")
			response := httptest.NewRecorder()

			handler.ServeHTTP(response, request)

			if response.Code != test.wantStatus || !strings.Contains(response.Body.String(), test.wantCode) {
				t.Fatalf("response = %d %s, want status %d and code %q", response.Code, response.Body, test.wantStatus, test.wantCode)
			}
			if test.notContain != "" && strings.Contains(response.Body.String(), test.notContain) {
				t.Fatalf("internal error leaked: %s", response.Body)
			}
		})
	}
}

func TestMalformedAndOversizedRequestsHaveStableResponses(t *testing.T) {
	applicationID := testHTTPID(50)
	auth := authenticatorFunc(func(context.Context, string) (Principal, error) {
		return Principal{ApplicationID: applicationID, Permissions: []Permission{PermissionEmailSend}}, nil
	})
	handler := newTestHandler(t, &fakeEmailApplication{}, auth)

	tests := []struct {
		name        string
		contentType string
		body        string
		wantStatus  int
	}{
		{"malformed JSON", "application/json", "{", http.StatusBadRequest},
		{"unsupported media type", "text/plain", "{}", http.StatusUnsupportedMediaType},
		{"body too large", "application/json", strings.Repeat(" ", maxRequestBodyBytes) + `{}`, http.StatusRequestEntityTooLarge},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "/v1/emails", bytes.NewBufferString(test.body))
			request.Header.Set("Authorization", "Bearer token")
			request.Header.Set("Content-Type", test.contentType)
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d; body: %s", response.Code, test.wantStatus, response.Body)
			}
		})
	}
}

func TestUUIDParsingAndFormatting(t *testing.T) {
	original := testHTTPID(0xab)
	formatted := formatID(original)
	parsed, err := parseID(formatted)
	if err != nil {
		t.Fatal(err)
	}
	if parsed != original {
		t.Fatalf("parsed ID = %v, want %v", parsed, original)
	}
	if _, err := parseID("not-a-uuid"); err == nil {
		t.Fatal("invalid UUID parsed without an error")
	}
}

func idPointer(value domain.ID) *domain.ID {
	return &value
}
