package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	domain "github.com/nyambogahezron/core-stack/services/email/internal/model"
	applicationemail "github.com/nyambogahezron/core-stack/services/email/internal/service"
)

const maxRequestBodyBytes = 1 << 20

var (
	errInvalidRequest     = errors.New("invalid request")
	errPayloadTooLarge    = errors.New("request body too large")
	errUnsupportedContent = errors.New("unsupported content type")
)

type EmailApplication interface {
	CreateEmail(context.Context, applicationemail.CreateEmailCommand) (applicationemail.CreateEmailResult, error)
	GetEmail(context.Context, domain.ID, domain.ID) (domain.EmailDetails, error)
	GetEmailEvents(context.Context, domain.ID, domain.ID) ([]domain.EmailEvent, error)
	ListEmails(context.Context, applicationemail.ListEmailsCommand) ([]domain.Email, error)
	CancelEmail(context.Context, domain.ID, domain.ID) (domain.Email, error)
}

type Handler struct {
	service       EmailApplication
	authenticator Authenticator
}

func NewHandler(service EmailApplication, authenticator Authenticator) (*Handler, error) {
	if service == nil {
		return nil, errors.New("email application service is required")
	}
	if authenticator == nil {
		return nil, errors.New("email authenticator is required")
	}
	return &Handler{service: service, authenticator: authenticator}, nil
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	token, err := bearerToken(r)
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, errorResponse{
			Code:    "unauthorized",
			Message: "valid bearer credentials are required",
		})
		return
	}
	principal, err := h.authenticator.Authenticate(r.Context(), token)
	if err != nil {
		if errors.Is(err, ErrUnauthenticated) {
			writeJSON(w, http.StatusUnauthorized, errorResponse{
				Code:    "unauthorized",
				Message: "valid bearer credentials are required",
			})
			return
		}
		writeJSON(w, http.StatusServiceUnavailable, errorResponse{
			Code:    "authentication_unavailable",
			Message: "authentication service unavailable",
		})
		return
	}
	if isZeroID(principal.ApplicationID) {
		writeJSON(w, http.StatusUnauthorized, errorResponse{
			Code:    "unauthorized",
			Message: "valid bearer credentials are required",
		})
		return
	}
	if principal.TenantID != nil {
		writeJSON(w, http.StatusForbidden, errorResponse{
			Code:    "tenant_scope_unsupported",
			Message: "tenant-scoped credentials are not supported by this service",
		})
		return
	}

	ctx := context.WithValue(r.Context(), principalContextKey{}, principal)
	h.route(w, r.WithContext(ctx))
}

func (h *Handler) route(w http.ResponseWriter, r *http.Request) {
	principal, ok := principalFromContext(r.Context())
	if !ok {
		writeJSON(w, http.StatusUnauthorized, errorResponse{
			Code:    "unauthorized",
			Message: "valid bearer credentials are required",
		})
		return
	}

	if r.URL.Path == "/v1/emails" {
		switch r.Method {
		case http.MethodPost:
			if !h.requirePermission(w, principal, PermissionEmailSend) {
				return
			}
			h.createEmail(w, r, principal)
		case http.MethodGet:
			if !h.requirePermission(w, principal, PermissionEmailRead) {
				return
			}
			h.listEmails(w, r, principal)
		default:
			methodNotAllowed(w, "GET, POST")
		}
		return
	}

	const prefix = "/v1/emails/"
	if !strings.HasPrefix(r.URL.Path, prefix) {
		writeJSON(w, http.StatusNotFound, errorResponse{Code: "not_found", Message: "resource not found"})
		return
	}
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, prefix), "/")
	if len(parts) == 2 && parts[0] != "" && parts[1] == "events" {
		if r.Method != http.MethodGet {
			methodNotAllowed(w, http.MethodGet)
			return
		}
		if !h.requirePermission(w, principal, PermissionEmailRead) {
			return
		}
		h.getEmailEvents(w, r, principal, parts[0])
		return
	}
	if len(parts) == 1 && parts[0] != "" {
		if r.Method != http.MethodGet {
			methodNotAllowed(w, http.MethodGet)
			return
		}
		if !h.requirePermission(w, principal, PermissionEmailRead) {
			return
		}
		h.getEmail(w, r, principal, parts[0])
		return
	}
	if len(parts) == 2 && parts[0] != "" && parts[1] == "cancel" {
		if r.Method != http.MethodPost {
			methodNotAllowed(w, http.MethodPost)
			return
		}
		if !h.requirePermission(w, principal, PermissionEmailCancel) {
			return
		}
		h.cancelEmail(w, r, principal, parts[0])
		return
	}
	writeJSON(w, http.StatusNotFound, errorResponse{Code: "not_found", Message: "resource not found"})
}

func (h *Handler) requirePermission(
	w http.ResponseWriter,
	principal Principal,
	required Permission,
) bool {
	if principal.hasPermission(required) {
		return true
	}
	writeJSON(w, http.StatusForbidden, errorResponse{
		Code:    "forbidden",
		Message: "permission denied",
	})
	return false
}

func (h *Handler) createEmail(w http.ResponseWriter, r *http.Request, principal Principal) {
	var request createEmailRequest
	if err := decodeJSON(w, r, &request); err != nil {
		writeRequestError(w, err)
		return
	}
	idempotencyKey, err := requestIdempotencyKey(r)
	if err != nil {
		writeRequestError(w, err)
		return
	}
	command, err := createCommandFromRequest(request, principal.ApplicationID, idempotencyKey)
	if err != nil {
		writeRequestError(w, err)
		return
	}
	result, err := h.service.CreateEmail(r.Context(), command)
	if err != nil {
		writeApplicationError(w, err)
		return
	}
	status := http.StatusCreated
	if result.Replayed {
		status = http.StatusOK
	}
	w.Header().Set("Location", "/v1/emails/"+formatID(result.Email.ID))
	writeJSON(w, status, createResponseFromResult(result))
}

func (h *Handler) getEmail(
	w http.ResponseWriter,
	r *http.Request,
	principal Principal,
	rawID string,
) {
	emailID, err := parseID(rawID)
	if err != nil {
		writeRequestError(w, errInvalidRequest)
		return
	}
	details, err := h.service.GetEmail(r.Context(), principal.ApplicationID, emailID)
	if err != nil {
		writeApplicationError(w, err)
		return
	}
	recipients := make([]recipientResponse, len(details.Recipients))
	for i := range details.Recipients {
		recipients[i] = recipientResponseFromDomain(details.Recipients[i])
	}
	writeJSON(w, http.StatusOK, emailDetailsResponse{
		Email:      emailResponseFromDomain(details.Email),
		Recipients: recipients,
	})
}

func (h *Handler) getEmailEvents(
	w http.ResponseWriter,
	r *http.Request,
	principal Principal,
	rawID string,
) {
	emailID, err := parseID(rawID)
	if err != nil {
		writeRequestError(w, errInvalidRequest)
		return
	}
	events, err := h.service.GetEmailEvents(r.Context(), principal.ApplicationID, emailID)
	if err != nil {
		writeApplicationError(w, err)
		return
	}
	items := make([]emailEventResponse, len(events))
	for i := range events {
		items[i] = emailEventResponseFromDomain(events[i])
	}
	writeJSON(w, http.StatusOK, emailEventListResponse{Items: items})
}

func (h *Handler) listEmails(w http.ResponseWriter, r *http.Request, principal Principal) {
	command, err := listCommandFromRequest(r, principal.ApplicationID)
	if err != nil {
		writeRequestError(w, err)
		return
	}
	emails, err := h.service.ListEmails(r.Context(), command)
	if err != nil {
		writeApplicationError(w, err)
		return
	}
	items := make([]emailResponse, len(emails))
	for i := range emails {
		items[i] = emailResponseFromDomain(emails[i])
	}
	writeJSON(w, http.StatusOK, emailListResponse{Items: items})
}

func (h *Handler) cancelEmail(
	w http.ResponseWriter,
	r *http.Request,
	principal Principal,
	rawID string,
) {
	emailID, err := parseID(rawID)
	if err != nil {
		writeRequestError(w, errInvalidRequest)
		return
	}
	value, err := h.service.CancelEmail(r.Context(), principal.ApplicationID, emailID)
	if err != nil {
		writeApplicationError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, emailResponseFromDomain(value))
}

func listCommandFromRequest(r *http.Request, applicationID domain.ID) (applicationemail.ListEmailsCommand, error) {
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return applicationemail.ListEmailsCommand{}, errInvalidRequest
	}
	allowed := map[string]struct{}{
		"status": {}, "created_from": {}, "created_to": {},
		"recipient": {}, "limit": {}, "offset": {},
	}
	for key := range query {
		if _, ok := allowed[key]; !ok {
			return applicationemail.ListEmailsCommand{}, errInvalidRequest
		}
	}
	command := applicationemail.ListEmailsCommand{ApplicationID: applicationID}
	if value, ok, err := oneQueryValue(query, "status"); err != nil {
		return command, err
	} else if ok {
		status := domain.EmailStatus(value)
		command.Status = &status
	}
	if value, ok, err := oneQueryValue(query, "created_from"); err != nil {
		return command, err
	} else if ok {
		createdFrom, err := time.Parse(time.RFC3339Nano, value)
		if err != nil {
			return command, errInvalidRequest
		}
		command.CreatedFrom = &createdFrom
	}
	if value, ok, err := oneQueryValue(query, "created_to"); err != nil {
		return command, err
	} else if ok {
		createdTo, err := time.Parse(time.RFC3339Nano, value)
		if err != nil {
			return command, errInvalidRequest
		}
		command.CreatedTo = &createdTo
	}
	if value, ok, err := oneQueryValue(query, "recipient"); err != nil {
		return command, err
	} else if ok {
		command.Recipient = &value
	}
	for key, target := range map[string]*int32{"limit": &command.Limit, "offset": &command.Offset} {
		value, ok, err := oneQueryValue(query, key)
		if err != nil {
			return command, err
		}
		if !ok {
			continue
		}
		parsed, err := strconv.ParseInt(value, 10, 32)
		if err != nil {
			return command, errInvalidRequest
		}
		*target = int32(parsed)
	}
	return command, nil
}

func oneQueryValue(values url.Values, key string) (string, bool, error) {
	items, exists := values[key]
	if !exists {
		return "", false, nil
	}
	if len(items) != 1 {
		return "", false, errInvalidRequest
	}
	return items[0], true, nil
}

func requestIdempotencyKey(r *http.Request) (*string, error) {
	values := r.Header.Values("Idempotency-Key")
	if len(values) == 0 {
		return nil, nil
	}
	if len(values) != 1 {
		return nil, errInvalidRequest
	}
	value := values[0]
	return &value, nil
}

func bearerToken(r *http.Request) (string, error) {
	values := r.Header.Values("Authorization")
	if len(values) != 1 {
		return "", ErrUnauthenticated
	}
	parts := strings.Fields(values[0])
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || parts[1] == "" {
		return "", ErrUnauthenticated
	}
	return parts[1], nil
}

func decodeJSON(w http.ResponseWriter, r *http.Request, destination any) error {
	contentType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || contentType != "application/json" {
		return errUnsupportedContent
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		return requestDecodeError(err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err == nil {
			return errInvalidRequest
		}
		return requestDecodeError(err)
	}
	return nil
}

func requestDecodeError(err error) error {
	var maxBytesError *http.MaxBytesError
	if errors.As(err, &maxBytesError) {
		return errPayloadTooLarge
	}
	return errInvalidRequest
}

func writeRequestError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errPayloadTooLarge):
		writeJSON(w, http.StatusRequestEntityTooLarge, errorResponse{
			Code:    "payload_too_large",
			Message: "request body exceeds the allowed size",
		})
	case errors.Is(err, errUnsupportedContent):
		writeJSON(w, http.StatusUnsupportedMediaType, errorResponse{
			Code:    "unsupported_media_type",
			Message: "content type must be application/json",
		})
	default:
		writeJSON(w, http.StatusBadRequest, errorResponse{
			Code:    "invalid_request",
			Message: "request is invalid",
		})
	}
}

func writeApplicationError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, domain.ErrEmailNotFound),
		errors.Is(err, domain.ErrTemplateNotFound),
		errors.Is(err, domain.ErrApplicationMismatch),
		errors.Is(err, domain.ErrNotFound):
		writeJSON(w, http.StatusNotFound, errorResponse{Code: "not_found", Message: "resource not found"})
	case errors.Is(err, domain.ErrIdempotencyConflict),
		errors.Is(err, domain.ErrConflict),
		errors.Is(err, domain.ErrInvalidEmailStatus),
		errors.Is(err, domain.ErrEmailStateConflict),
		errors.Is(err, domain.ErrTemplateInactive):
		writeJSON(w, http.StatusConflict, errorResponse{Code: "conflict", Message: "request conflicts with current state"})
	case errors.Is(err, domain.ErrInvalidArgument),
		errors.Is(err, domain.ErrInvalidEmail),
		errors.Is(err, domain.ErrInvalidRecipient),
		errors.Is(err, domain.ErrInvalidAttachment),
		errors.Is(err, domain.ErrInvalidTemplate),
		errors.Is(err, domain.ErrInvalidTemplateVariables),
		errors.Is(err, domain.ErrInvalidData):
		writeJSON(w, http.StatusBadRequest, errorResponse{Code: "invalid_request", Message: "request is invalid"})
	case errors.Is(err, domain.ErrTemplateRendererRequired),
		errors.Is(err, domain.ErrPersistence):
		writeJSON(w, http.StatusServiceUnavailable, errorResponse{Code: "service_unavailable", Message: "service temporarily unavailable"})
	case errors.Is(err, context.DeadlineExceeded):
		writeJSON(w, http.StatusGatewayTimeout, errorResponse{Code: "request_timeout", Message: "request timed out"})
	case errors.Is(err, context.Canceled):
		writeJSON(w, http.StatusRequestTimeout, errorResponse{Code: "request_cancelled", Message: "request was cancelled"})
	default:
		writeJSON(w, http.StatusInternalServerError, errorResponse{Code: "internal_error", Message: "internal server error"})
	}
}

func methodNotAllowed(w http.ResponseWriter, allowed string) {
	w.Header().Set("Allow", allowed)
	writeJSON(w, http.StatusMethodNotAllowed, errorResponse{
		Code:    "method_not_allowed",
		Message: "method not allowed",
	})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	body, err := json.Marshal(value)
	if err != nil {
		slog.Error("failed to encode HTTP response", "error", err)
		status = http.StatusInternalServerError
		body = []byte(`{"code":"internal_error","message":"internal server error"}`)
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if _, err := w.Write(append(body, '\n')); err != nil {
		slog.Error("failed to write HTTP response", "error", err)
	}
}

func createResponseFromResult(result applicationemail.CreateEmailResult) createEmailResponse {
	recipients := make([]recipientResponse, len(result.Recipients))
	for i := range result.Recipients {
		recipients[i] = recipientResponseFromDomain(result.Recipients[i])
	}
	attachments := make([]attachmentResponse, len(result.Attachments))
	for i := range result.Attachments {
		attachments[i] = attachmentResponseFromDomain(result.Attachments[i])
	}
	return createEmailResponse{
		Email:       emailResponseFromDomain(result.Email),
		Recipients:  recipients,
		Attachments: attachments,
		Replayed:    result.Replayed,
	}
}

func isZeroID(id domain.ID) bool {
	return id == (domain.ID{})
}
