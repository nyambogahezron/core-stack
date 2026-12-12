package repository

import (
	"context"
	"encoding/json"

	db "github.com/nyambogahezron/core-stack/services/email/database/sqlc"
	domain "github.com/nyambogahezron/core-stack/services/email/internal/model"
)

type providerRepository struct {
	queries *db.Queries
}

func (r *providerRepository) Create(ctx context.Context, provider domain.ProviderConfig) (domain.ProviderConfig, error) {
	row, err := r.queries.CreateProviderConfig(ctx, db.CreateProviderConfigParams{
		ApplicationID:   nullableDBID(provider.ApplicationID),
		Name:            provider.Name,
		ProviderType:    provider.ProviderType,
		ConfigMetadata:  rawJSONOrEmpty(provider.Metadata),
		SecretReference: nullableText(provider.SecretReference),
		Active:          provider.Active,
		IsDefault:       provider.Default,
	})
	if err != nil {
		return domain.ProviderConfig{}, persistenceError("create provider configuration", err)
	}
	return toProvider(row), nil
}

func (r *providerRepository) Get(
	ctx context.Context,
	applicationID, providerID domain.ID,
) (domain.ProviderConfig, error) {
	row, err := r.queries.GetProviderConfigByID(ctx, db.GetProviderConfigByIDParams{
		ID:            toDBID(providerID),
		ApplicationID: toDBID(applicationID),
	})
	if err != nil {
		return domain.ProviderConfig{}, persistenceError("get provider configuration", err)
	}
	return toProvider(row), nil
}

func (r *providerRepository) ListActive(
	ctx context.Context,
	applicationID domain.ID,
) ([]domain.ProviderConfig, error) {
	rows, err := r.queries.ListActiveProviderConfigs(ctx, toDBID(applicationID))
	if err != nil {
		return nil, persistenceError("list active provider configurations", err)
	}
	providers := make([]domain.ProviderConfig, len(rows))
	for i := range rows {
		providers[i] = toProvider(rows[i])
	}
	return providers, nil
}

func (r *providerRepository) GetDefault(
	ctx context.Context,
	applicationID domain.ID,
) (domain.ProviderConfig, error) {
	row, err := r.queries.GetDefaultProviderConfig(ctx, toDBID(applicationID))
	if err != nil {
		return domain.ProviderConfig{}, persistenceError("get default provider configuration", err)
	}
	return toProvider(row), nil
}

func (r *providerRepository) UpdateMetadata(
	ctx context.Context,
	applicationID, providerID domain.ID,
	metadata json.RawMessage,
	secretReference *string,
) error {
	affected, err := r.queries.UpdateProviderConfigMetadata(ctx, db.UpdateProviderConfigMetadataParams{
		ConfigMetadata:  rawJSONOrEmpty(metadata),
		SecretReference: nullableText(secretReference),
		ID:              toDBID(providerID),
		ApplicationID:   toDBID(applicationID),
	})
	return requireRowsAffected("update provider configuration", affected, err)
}

func (r *providerRepository) SetActive(
	ctx context.Context,
	applicationID, providerID domain.ID,
	active bool,
) error {
	affected, err := r.queries.SetProviderConfigActive(ctx, db.SetProviderConfigActiveParams{
		Active:        active,
		ID:            toDBID(providerID),
		ApplicationID: toDBID(applicationID),
	})
	return requireRowsAffected("set provider configuration active state", affected, err)
}
