package usecase

import (
	"context"
	"crypto/sha256"
	"fmt"
	"reflect"
	"time"

	"github.com/datahub-federation/datahub-federation/internal/governance/domain"
)

// SchemaRepository is the port interface for schema persistence.
type SchemaRepository interface {
	GetLatestVersion(ctx context.Context, serviceName string) (*domain.SchemaVersion, error)
	GetCompatibilityMode(ctx context.Context, serviceName string) (domain.CompatibilityMode, error)
	SaveVersion(ctx context.Context, version *domain.SchemaVersion) error
	SetCompatibilityMode(ctx context.Context, serviceName string, mode domain.CompatibilityMode) error
	GetVersionHistory(ctx context.Context, serviceName string, limit int) ([]domain.SchemaVersion, error)
	ListSchemaVersions(ctx context.Context, serviceName string, params domain.PaginationParams) ([]domain.SchemaVersionWithCompat, int, error)
	DeleteOldVersions(ctx context.Context, serviceName string, keepCount int) error
}

// SchemaRegistry implements the schema versioning and compatibility use case.
type SchemaRegistry struct {
	repo SchemaRepository
}

// NewSchemaRegistry creates a new SchemaRegistry with the given repository.
func NewSchemaRegistry(repo SchemaRepository) *SchemaRegistry {
	return &SchemaRegistry{repo: repo}
}

// Submit processes a schema submission for a service.
// It checks idempotence, validates compatibility, generates diffs, and retains version history.
func (sr *SchemaRegistry) Submit(ctx context.Context, serviceName string, schema domain.SchemaMetadata) (*domain.SchemaVersion, error) {
	if serviceName == "" {
		return nil, fmt.Errorf("service name must not be empty")
	}

	// 1. Get the latest version for the service.
	latest, err := sr.repo.GetLatestVersion(ctx, serviceName)
	if err != nil {
		return nil, fmt.Errorf("failed to get latest version: %w", err)
	}

	// 2. If no previous version exists, create version 1.
	if latest == nil {
		version := &domain.SchemaVersion{
			ID:          generateVersionID(serviceName, 1),
			ServiceName: serviceName,
			Version:     1,
			Schema:      schema,
			Changes:     nil,
			CreatedAt:   time.Now(),
		}
		if err := sr.repo.SaveVersion(ctx, version); err != nil {
			return nil, fmt.Errorf("failed to save initial version: %w", err)
		}
		return version, nil
	}

	// 3. If previous version exists and schema is identical, return existing version (idempotent).
	if reflect.DeepEqual(latest.Schema, schema) {
		return latest, nil
	}

	// 4. Schema differs — check compatibility mode and validate.
	mode, err := sr.repo.GetCompatibilityMode(ctx, serviceName)
	if err != nil {
		return nil, fmt.Errorf("failed to get compatibility mode: %w", err)
	}

	changes, compatErr := domain.CheckCompatibility(mode, latest.Schema, schema)
	if compatErr != nil {
		return nil, compatErr
	}

	// 5. Compatible — create new version with diff.
	newVersion := &domain.SchemaVersion{
		ID:          generateVersionID(serviceName, latest.Version+1),
		ServiceName: serviceName,
		Version:     latest.Version + 1,
		Schema:      schema,
		Changes:     changes,
		CreatedAt:   time.Now(),
	}
	if err := sr.repo.SaveVersion(ctx, newVersion); err != nil {
		return nil, fmt.Errorf("failed to save new version: %w", err)
	}

	// 6. Clean up old versions (keep at most 10).
	if err := sr.repo.DeleteOldVersions(ctx, serviceName, 10); err != nil {
		// Log but don't fail the submission for cleanup errors.
		_ = err
	}

	return newVersion, nil
}

// GetLatest returns the most recent schema version for a service.
func (sr *SchemaRegistry) GetLatest(ctx context.Context, serviceName string) (*domain.SchemaVersion, error) {
	return sr.repo.GetLatestVersion(ctx, serviceName)
}

// GetHistory returns the version history for a service, up to the specified limit.
func (sr *SchemaRegistry) GetHistory(ctx context.Context, serviceName string, limit int) ([]domain.SchemaVersion, error) {
	if limit <= 0 {
		limit = 10
	}
	return sr.repo.GetVersionHistory(ctx, serviceName, limit)
}

// SetCompatibilityMode updates the compatibility mode for a service.
func (sr *SchemaRegistry) SetCompatibilityMode(ctx context.Context, serviceName string, mode domain.CompatibilityMode) error {
	if serviceName == "" {
		return fmt.Errorf("service name must not be empty")
	}
	return sr.repo.SetCompatibilityMode(ctx, serviceName, mode)
}

// ListSchemaVersions returns a paginated list of schema versions for a service,
// ordered by created_at descending (newest first). Returns ErrServiceNotFound if
// the service has no schema versions.
func (sr *SchemaRegistry) ListSchemaVersions(ctx context.Context, serviceName string, params domain.PaginationParams) ([]domain.SchemaVersionWithCompat, int, error) {
	if serviceName == "" {
		return nil, 0, fmt.Errorf("service name must not be empty")
	}
	return sr.repo.ListSchemaVersions(ctx, serviceName, params)
}

// generateVersionID creates a unique version ID using a UUID-like format.
func generateVersionID(serviceName string, version int) string {
	// Generate a deterministic UUID v5-like ID from service name and version
	// Using a simple approach: hash the combination into a UUID format
	data := fmt.Sprintf("%s:%d:%d", serviceName, version, time.Now().UnixNano())
	h := fmt.Sprintf("%x", sha256Sum(data))
	// Format as UUID: 8-4-4-4-12
	return fmt.Sprintf("%s-%s-%s-%s-%s", h[0:8], h[8:12], h[12:16], h[16:20], h[20:32])
}

func sha256Sum(s string) [32]byte {
	return sha256.Sum256([]byte(s))
}
