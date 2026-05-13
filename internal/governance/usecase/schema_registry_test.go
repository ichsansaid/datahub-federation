package usecase

import (
	"context"
	"errors"
	"testing"

	"github.com/datahub-federation/datahub-federation/internal/governance/domain"
)

// mockSchemaRepository is a test double for SchemaRepository.
type mockSchemaRepository struct {
	latestVersion    *domain.SchemaVersion
	compatMode       domain.CompatibilityMode
	versions         []domain.SchemaVersion
	savedVersions    []*domain.SchemaVersion
	deleteCalledWith int

	getLatestErr    error
	getCompatErr    error
	saveErr         error
	setCompatErr    error
	getHistoryErr   error
	deleteOldErr    error
}

func (m *mockSchemaRepository) GetLatestVersion(_ context.Context, _ string) (*domain.SchemaVersion, error) {
	return m.latestVersion, m.getLatestErr
}

func (m *mockSchemaRepository) GetCompatibilityMode(_ context.Context, _ string) (domain.CompatibilityMode, error) {
	return m.compatMode, m.getCompatErr
}

func (m *mockSchemaRepository) SaveVersion(_ context.Context, version *domain.SchemaVersion) error {
	m.savedVersions = append(m.savedVersions, version)
	return m.saveErr
}

func (m *mockSchemaRepository) SetCompatibilityMode(_ context.Context, _ string, mode domain.CompatibilityMode) error {
	m.compatMode = mode
	return m.setCompatErr
}

func (m *mockSchemaRepository) GetVersionHistory(_ context.Context, _ string, limit int) ([]domain.SchemaVersion, error) {
	if limit > len(m.versions) {
		return m.versions, m.getHistoryErr
	}
	return m.versions[:limit], m.getHistoryErr
}

func (m *mockSchemaRepository) ListSchemaVersions(_ context.Context, _ string, _ domain.PaginationParams) ([]domain.SchemaVersionWithCompat, int, error) {
	return nil, 0, nil
}

func (m *mockSchemaRepository) DeleteOldVersions(_ context.Context, _ string, keepCount int) error {
	m.deleteCalledWith = keepCount
	return m.deleteOldErr
}

func TestSubmit_NewService_CreatesVersion1(t *testing.T) {
	repo := &mockSchemaRepository{
		latestVersion: nil,
		compatMode:    domain.CompatNone,
	}
	registry := NewSchemaRegistry(repo)

	schema := domain.SchemaMetadata{
		Entities: []domain.EntitySchema{
			{Name: "User", Fields: []domain.FieldSchema{
				{Name: "user_id", Type: "string", IsID: true},
				{Name: "name", Type: "string"},
			}},
		},
	}

	result, err := registry.Submit(context.Background(), "user-service", schema)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if result.Version != 1 {
		t.Errorf("expected version 1, got %d", result.Version)
	}
	if result.ServiceName != "user-service" {
		t.Errorf("expected service name 'user-service', got %q", result.ServiceName)
	}
	if result.ID != "user-service-v1" {
		t.Errorf("expected ID 'user-service-v1', got %q", result.ID)
	}
	if result.Changes != nil {
		t.Errorf("expected nil changes for initial version, got %v", result.Changes)
	}
	if len(repo.savedVersions) != 1 {
		t.Fatalf("expected 1 saved version, got %d", len(repo.savedVersions))
	}
}

func TestSubmit_IdenticalSchema_ReturnsExistingVersion(t *testing.T) {
	schema := domain.SchemaMetadata{
		Entities: []domain.EntitySchema{
			{Name: "Order", Fields: []domain.FieldSchema{
				{Name: "order_id", Type: "string", IsID: true},
				{Name: "amount", Type: "float64"},
			}},
		},
	}

	repo := &mockSchemaRepository{
		latestVersion: &domain.SchemaVersion{
			ID:          "order-service-v3",
			ServiceName: "order-service",
			Version:     3,
			Schema:      schema,
		},
		compatMode: domain.CompatBackward,
	}
	registry := NewSchemaRegistry(repo)

	result, err := registry.Submit(context.Background(), "order-service", schema)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Should return the existing version without saving a new one.
	if result.ID != "order-service-v3" {
		t.Errorf("expected existing ID 'order-service-v3', got %q", result.ID)
	}
	if result.Version != 3 {
		t.Errorf("expected version 3, got %d", result.Version)
	}
	if len(repo.savedVersions) != 0 {
		t.Errorf("expected no new versions saved, got %d", len(repo.savedVersions))
	}
}

func TestSubmit_CompatibleChange_CreatesNewVersion(t *testing.T) {
	oldSchema := domain.SchemaMetadata{
		Entities: []domain.EntitySchema{
			{Name: "Product", Fields: []domain.FieldSchema{
				{Name: "product_id", Type: "string", IsID: true},
				{Name: "name", Type: "string"},
			}},
		},
	}
	newSchema := domain.SchemaMetadata{
		Entities: []domain.EntitySchema{
			{Name: "Product", Fields: []domain.FieldSchema{
				{Name: "product_id", Type: "string", IsID: true},
				{Name: "name", Type: "string"},
				{Name: "description", Type: "string"},
			}},
		},
	}

	repo := &mockSchemaRepository{
		latestVersion: &domain.SchemaVersion{
			ID:          "product-service-v2",
			ServiceName: "product-service",
			Version:     2,
			Schema:      oldSchema,
		},
		compatMode: domain.CompatBackward, // Adding fields is backward-compatible.
	}
	registry := NewSchemaRegistry(repo)

	result, err := registry.Submit(context.Background(), "product-service", newSchema)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if result.Version != 3 {
		t.Errorf("expected version 3, got %d", result.Version)
	}
	if result.ID != "product-service-v3" {
		t.Errorf("expected ID 'product-service-v3', got %q", result.ID)
	}
	if len(result.Changes) == 0 {
		t.Error("expected changes to be populated")
	}
	// Verify the added field is in the changes.
	foundAdded := false
	for _, c := range result.Changes {
		if c.Type == "added" && c.Entity == "Product" && c.Field == "description" {
			foundAdded = true
		}
	}
	if !foundAdded {
		t.Error("expected 'added' change for Product.description")
	}
	if len(repo.savedVersions) != 1 {
		t.Fatalf("expected 1 saved version, got %d", len(repo.savedVersions))
	}
}

func TestSubmit_IncompatibleChange_ReturnsError(t *testing.T) {
	oldSchema := domain.SchemaMetadata{
		Entities: []domain.EntitySchema{
			{Name: "Account", Fields: []domain.FieldSchema{
				{Name: "account_id", Type: "string", IsID: true},
				{Name: "balance", Type: "float64"},
			}},
		},
	}
	// Removing a field is incompatible with BACKWARD mode.
	newSchema := domain.SchemaMetadata{
		Entities: []domain.EntitySchema{
			{Name: "Account", Fields: []domain.FieldSchema{
				{Name: "account_id", Type: "string", IsID: true},
			}},
		},
	}

	repo := &mockSchemaRepository{
		latestVersion: &domain.SchemaVersion{
			ID:          "account-service-v1",
			ServiceName: "account-service",
			Version:     1,
			Schema:      oldSchema,
		},
		compatMode: domain.CompatBackward,
	}
	registry := NewSchemaRegistry(repo)

	_, err := registry.Submit(context.Background(), "account-service", newSchema)
	if err == nil {
		t.Fatal("expected compatibility error, got nil")
	}

	var compatErr *domain.CompatibilityError
	if !errors.As(err, &compatErr) {
		t.Fatalf("expected CompatibilityError, got %T: %v", err, err)
	}
	if compatErr.Mode != domain.CompatBackward {
		t.Errorf("expected mode BACKWARD, got %s", compatErr.Mode)
	}
	if len(repo.savedVersions) != 0 {
		t.Errorf("expected no versions saved on incompatible change, got %d", len(repo.savedVersions))
	}
}

func TestSubmit_CompatNone_AcceptsAnyChange(t *testing.T) {
	oldSchema := domain.SchemaMetadata{
		Entities: []domain.EntitySchema{
			{Name: "Item", Fields: []domain.FieldSchema{
				{Name: "item_id", Type: "string", IsID: true},
				{Name: "price", Type: "float64"},
			}},
		},
	}
	// Removing a field — normally incompatible, but NONE mode allows it.
	newSchema := domain.SchemaMetadata{
		Entities: []domain.EntitySchema{
			{Name: "Item", Fields: []domain.FieldSchema{
				{Name: "item_id", Type: "string", IsID: true},
			}},
		},
	}

	repo := &mockSchemaRepository{
		latestVersion: &domain.SchemaVersion{
			ID:          "item-service-v1",
			ServiceName: "item-service",
			Version:     1,
			Schema:      oldSchema,
		},
		compatMode: domain.CompatNone,
	}
	registry := NewSchemaRegistry(repo)

	result, err := registry.Submit(context.Background(), "item-service", newSchema)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Version != 2 {
		t.Errorf("expected version 2, got %d", result.Version)
	}
}

func TestSubmit_DeleteOldVersionsCalled(t *testing.T) {
	oldSchema := domain.SchemaMetadata{
		Entities: []domain.EntitySchema{
			{Name: "Log", Fields: []domain.FieldSchema{
				{Name: "log_id", Type: "string", IsID: true},
			}},
		},
	}
	newSchema := domain.SchemaMetadata{
		Entities: []domain.EntitySchema{
			{Name: "Log", Fields: []domain.FieldSchema{
				{Name: "log_id", Type: "string", IsID: true},
				{Name: "message", Type: "string"},
			}},
		},
	}

	repo := &mockSchemaRepository{
		latestVersion: &domain.SchemaVersion{
			ID:          "log-service-v5",
			ServiceName: "log-service",
			Version:     5,
			Schema:      oldSchema,
		},
		compatMode: domain.CompatNone,
	}
	registry := NewSchemaRegistry(repo)

	_, err := registry.Submit(context.Background(), "log-service", newSchema)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if repo.deleteCalledWith != 10 {
		t.Errorf("expected DeleteOldVersions called with keepCount=10, got %d", repo.deleteCalledWith)
	}
}

func TestSubmit_EmptyServiceName_ReturnsError(t *testing.T) {
	repo := &mockSchemaRepository{}
	registry := NewSchemaRegistry(repo)

	_, err := registry.Submit(context.Background(), "", domain.SchemaMetadata{})
	if err == nil {
		t.Fatal("expected error for empty service name, got nil")
	}
}

func TestSubmit_GetLatestError_PropagatesError(t *testing.T) {
	repo := &mockSchemaRepository{
		getLatestErr: errors.New("db connection failed"),
	}
	registry := NewSchemaRegistry(repo)

	_, err := registry.Submit(context.Background(), "svc", domain.SchemaMetadata{})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !errors.Is(err, repo.getLatestErr) {
		t.Errorf("expected wrapped db error, got: %v", err)
	}
}

func TestSubmit_SaveError_PropagatesError(t *testing.T) {
	repo := &mockSchemaRepository{
		latestVersion: nil,
		saveErr:       errors.New("disk full"),
	}
	registry := NewSchemaRegistry(repo)

	_, err := registry.Submit(context.Background(), "svc", domain.SchemaMetadata{})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !errors.Is(err, repo.saveErr) {
		t.Errorf("expected wrapped save error, got: %v", err)
	}
}

func TestGetLatest(t *testing.T) {
	expected := &domain.SchemaVersion{
		ID:          "svc-v5",
		ServiceName: "svc",
		Version:     5,
	}
	repo := &mockSchemaRepository{latestVersion: expected}
	registry := NewSchemaRegistry(repo)

	result, err := registry.GetLatest(context.Background(), "svc")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result != expected {
		t.Errorf("expected %v, got %v", expected, result)
	}
}

func TestGetHistory(t *testing.T) {
	versions := []domain.SchemaVersion{
		{ID: "svc-v3", Version: 3},
		{ID: "svc-v2", Version: 2},
		{ID: "svc-v1", Version: 1},
	}
	repo := &mockSchemaRepository{versions: versions}
	registry := NewSchemaRegistry(repo)

	result, err := registry.GetHistory(context.Background(), "svc", 2)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result) != 2 {
		t.Errorf("expected 2 versions, got %d", len(result))
	}
}

func TestGetHistory_DefaultLimit(t *testing.T) {
	versions := make([]domain.SchemaVersion, 15)
	for i := range versions {
		versions[i] = domain.SchemaVersion{ID: "svc-v" + string(rune('0'+i)), Version: i + 1}
	}
	repo := &mockSchemaRepository{versions: versions}
	registry := NewSchemaRegistry(repo)

	result, err := registry.GetHistory(context.Background(), "svc", 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result) != 10 {
		t.Errorf("expected 10 versions (default limit), got %d", len(result))
	}
}

func TestSetCompatibilityMode(t *testing.T) {
	repo := &mockSchemaRepository{compatMode: domain.CompatNone}
	registry := NewSchemaRegistry(repo)

	err := registry.SetCompatibilityMode(context.Background(), "svc", domain.CompatFull)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if repo.compatMode != domain.CompatFull {
		t.Errorf("expected mode FULL, got %s", repo.compatMode)
	}
}

func TestSetCompatibilityMode_EmptyServiceName(t *testing.T) {
	repo := &mockSchemaRepository{}
	registry := NewSchemaRegistry(repo)

	err := registry.SetCompatibilityMode(context.Background(), "", domain.CompatFull)
	if err == nil {
		t.Fatal("expected error for empty service name, got nil")
	}
}

func TestSubmit_ForwardIncompatible_RejectsAddedIDField(t *testing.T) {
	oldSchema := domain.SchemaMetadata{
		Entities: []domain.EntitySchema{
			{Name: "Payment", Fields: []domain.FieldSchema{
				{Name: "payment_id", Type: "string", IsID: true},
			}},
		},
	}
	// Adding a required (ID) field is incompatible with FORWARD mode.
	newSchema := domain.SchemaMetadata{
		Entities: []domain.EntitySchema{
			{Name: "Payment", Fields: []domain.FieldSchema{
				{Name: "payment_id", Type: "string", IsID: true},
				{Name: "tenant_id", Type: "string", IsID: true},
			}},
		},
	}

	repo := &mockSchemaRepository{
		latestVersion: &domain.SchemaVersion{
			ID:          "payment-service-v1",
			ServiceName: "payment-service",
			Version:     1,
			Schema:      oldSchema,
		},
		compatMode: domain.CompatForward,
	}
	registry := NewSchemaRegistry(repo)

	_, err := registry.Submit(context.Background(), "payment-service", newSchema)
	if err == nil {
		t.Fatal("expected compatibility error, got nil")
	}

	var compatErr *domain.CompatibilityError
	if !errors.As(err, &compatErr) {
		t.Fatalf("expected CompatibilityError, got %T: %v", err, err)
	}
}
