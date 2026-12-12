package handler

import (
	"context"
	"errors"

	domain "github.com/nyambogahezron/core-stack/services/email/internal/service"
)

var ErrUnauthenticated = errors.New("unauthenticated")

type Permission string

const (
	PermissionEmailRead   Permission = "email:read"
	PermissionEmailSend   Permission = "email:send"
	PermissionEmailCancel Permission = "email:cancel"
)

type Principal struct {
	ApplicationID domain.ID
	TenantID      *domain.ID
	Permissions   []Permission
}

type Authenticator interface {
	Authenticate(context.Context, string) (Principal, error)
}

type principalContextKey struct{}

func principalFromContext(ctx context.Context) (Principal, bool) {
	principal, ok := ctx.Value(principalContextKey{}).(Principal)
	return principal, ok
}

func (principal Principal) hasPermission(required Permission) bool {
	for _, permission := range principal.Permissions {
		if permission == required {
			return true
		}
	}
	return false
}
