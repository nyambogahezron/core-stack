package tests

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/nyambogahezron/core-stack/services/email/internal/handler"
	"github.com/nyambogahezron/core-stack/services/email/internal/service"
)

type authFunc func(context.Context, string) (handler.Principal, error)

func (f authFunc) Authenticate(ctx context.Context, token string) (handler.Principal, error) {
	return f(ctx, token)
}

type emailApplicationStub struct {
	called  bool
	command service.CreateEmailCommand
}

func (s *emailApplicationStub) CreateEmail(_ context.Context, command service.CreateEmailCommand) (service.CreateEmailResult, error) {
	s.called = true
	s.command = command
	return service.CreateEmailResult{
		Email: service.Email{
			ID: service.ID{15: 1}, ApplicationID: command.ApplicationID,
			SenderEmail: command.SenderEmail, Subject: command.Subject,
			Status: service.EmailStatusQueued,
		},
	}, nil
}

func (*emailApplicationStub) GetEmail(context.Context, service.ID, service.ID) (service.EmailDetails, error) {
	return service.EmailDetails{}, nil
}

func (*emailApplicationStub) GetEmailEvents(context.Context, service.ID, service.ID) ([]service.EmailEvent, error) {
	return nil, nil
}

func (*emailApplicationStub) ListEmails(context.Context, service.ListEmailsCommand) ([]service.Email, error) {
	return nil, nil
}

func (*emailApplicationStub) CancelEmail(context.Context, service.ID, service.ID) (service.Email, error) {
	return service.Email{}, nil
}

func TestHTTPUsesAuthenticatedApplicationAndFailsClosed(t *testing.T) {
	applicationID := service.ID{15: 42}
	stub := &emailApplicationStub{}
	authenticator := authFunc(func(_ context.Context, token string) (handler.Principal, error) {
		if token != "trusted-token" {
			return handler.Principal{}, handler.ErrUnauthenticated
		}
		return handler.Principal{
			ApplicationID: applicationID,
			Permissions:   []handler.Permission{handler.PermissionEmailSend},
		}, nil
	})
	api, err := handler.NewHandler(stub, authenticator)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/v1/emails", strings.NewReader(
		`{"sender_email":"sender@example.test","recipients":[{"type":"to","email":"to@example.test"}],"subject":"Hello","text_body":"body"}`,
	))
	request.Header.Set("Authorization", "Bearer trusted-token")
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	api.ServeHTTP(response, request)
	if response.Code != http.StatusCreated || !stub.called {
		t.Fatalf("create response status=%d called=%t body=%s", response.Code, stub.called, response.Body)
	}
	if stub.command.ApplicationID != applicationID {
		t.Fatalf("command application ID = %v, want authenticated scope %v", stub.command.ApplicationID, applicationID)
	}

	stub.called = false
	request = httptest.NewRequest(http.MethodPost, "/v1/emails", strings.NewReader(`{}`))
	request.Header.Set("Content-Type", "application/json")
	response = httptest.NewRecorder()
	api.ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized || stub.called {
		t.Fatalf("missing-auth response status=%d service-called=%t", response.Code, stub.called)
	}
}

func TestHTTPRejectsUnsupportedTenantAndAuthenticationFailures(t *testing.T) {
	applicationID := service.ID{15: 11}
	tests := []struct {
		name        string
		auth        authFunc
		wantStatus  int
		wantMessage string
	}{
		{
			name: "tenant principal",
			auth: authFunc(func(context.Context, string) (handler.Principal, error) {
				tenant := service.ID{15: 12}
				return handler.Principal{ApplicationID: applicationID, TenantID: &tenant}, nil
			}),
			wantStatus: http.StatusForbidden, wantMessage: "tenant-scoped credentials are not supported",
		},
		{
			name: "authentication backend error",
			auth: authFunc(func(context.Context, string) (handler.Principal, error) {
				return handler.Principal{}, errors.New("private authentication detail")
			}),
			wantStatus: http.StatusServiceUnavailable, wantMessage: "authentication service unavailable",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			stub := &emailApplicationStub{}
			api, err := handler.NewHandler(stub, test.auth)
			if err != nil {
				t.Fatal(err)
			}
			request := httptest.NewRequest(http.MethodGet, "/v1/emails", nil)
			request.Header.Set("Authorization", "Bearer token")
			response := httptest.NewRecorder()
			api.ServeHTTP(response, request)
			if response.Code != test.wantStatus || !strings.Contains(response.Body.String(), test.wantMessage) {
				t.Fatalf("response=%d %s, want status %d and message %q", response.Code, response.Body, test.wantStatus, test.wantMessage)
			}
			if strings.Contains(response.Body.String(), "private authentication detail") || stub.called {
				t.Fatalf("internal authentication detail exposed or application called: %s", response.Body)
			}
		})
	}
}
