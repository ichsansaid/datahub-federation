package usecase

import (
	"context"
	"errors"
	"testing"

	"github.com/datahub-federation/datahub-federation/internal/governance/domain"
)

// mockServiceRepository is a test double for ServiceRepository.
type mockServiceRepository struct {
	services       map[string]*domain.ServiceInfo
	entityMapping  map[string]*domain.ServiceInfo
	upsertCalls    []upsertCall
	setBaseURLCall []setBaseURLCall

	upsertErr         error
	setBaseURLErr     error
	getByNameErr      error
	getForEntityErr   error
	listServicesErr   error
}

type upsertCall struct {
	name     string
	path     string
	rootPath string
	entities []string
}

type setBaseURLCall struct {
	serviceName string
	baseURL     string
}

func newMockServiceRepository() *mockServiceRepository {
	return &mockServiceRepository{
		services:      make(map[string]*domain.ServiceInfo),
		entityMapping: make(map[string]*domain.ServiceInfo),
	}
}

func (m *mockServiceRepository) UpsertService(_ context.Context, name, path, rootPath string, entities []string) error {
	m.upsertCalls = append(m.upsertCalls, upsertCall{name, path, rootPath, entities})
	if m.upsertErr != nil {
		return m.upsertErr
	}
	svc := &domain.ServiceInfo{
		Name:     name,
		Path:     path,
		RootPath: rootPath,
		Entities: entities,
	}
	m.services[name] = svc
	for _, e := range entities {
		m.entityMapping[e] = svc
	}
	return nil
}

func (m *mockServiceRepository) SetBaseURL(_ context.Context, serviceName, baseURL string) error {
	m.setBaseURLCall = append(m.setBaseURLCall, setBaseURLCall{serviceName, baseURL})
	if m.setBaseURLErr != nil {
		return m.setBaseURLErr
	}
	if svc, ok := m.services[serviceName]; ok {
		svc.BaseURL = baseURL
	}
	return nil
}

func (m *mockServiceRepository) GetServiceByName(_ context.Context, name string) (*domain.ServiceInfo, error) {
	if m.getByNameErr != nil {
		return nil, m.getByNameErr
	}
	svc, ok := m.services[name]
	if !ok {
		return nil, nil
	}
	return svc, nil
}

func (m *mockServiceRepository) GetServiceForEntity(_ context.Context, entityName string) (*domain.ServiceInfo, error) {
	if m.getForEntityErr != nil {
		return nil, m.getForEntityErr
	}
	svc, ok := m.entityMapping[entityName]
	if !ok {
		return nil, nil
	}
	return svc, nil
}

func (m *mockServiceRepository) ListServices(_ context.Context) ([]domain.ServiceInfo, error) {
	if m.listServicesErr != nil {
		return nil, m.listServicesErr
	}
	var result []domain.ServiceInfo
	for _, svc := range m.services {
		result = append(result, *svc)
	}
	return result, nil
}

// --- UpsertService Tests ---

func TestUpsertService_Success(t *testing.T) {
	repo := newMockServiceRepository()
	mgr := NewServiceDiscoveryManager(repo)

	err := mgr.UpsertService(context.Background(), "merchant-service", "/merchants", "/api/v1", []string{"Merchant", "Store"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(repo.upsertCalls) != 1 {
		t.Fatalf("expected 1 upsert call, got %d", len(repo.upsertCalls))
	}
	call := repo.upsertCalls[0]
	if call.name != "merchant-service" {
		t.Errorf("expected name 'merchant-service', got %q", call.name)
	}
	if call.path != "/merchants" {
		t.Errorf("expected path '/merchants', got %q", call.path)
	}
	if call.rootPath != "/api/v1" {
		t.Errorf("expected rootPath '/api/v1', got %q", call.rootPath)
	}
	if len(call.entities) != 2 || call.entities[0] != "Merchant" || call.entities[1] != "Store" {
		t.Errorf("unexpected entities: %v", call.entities)
	}
}

func TestUpsertService_EmptyName_ReturnsError(t *testing.T) {
	repo := newMockServiceRepository()
	mgr := NewServiceDiscoveryManager(repo)

	err := mgr.UpsertService(context.Background(), "", "/path", "/root", []string{"Entity"})
	if err == nil {
		t.Fatal("expected error for empty name, got nil")
	}
	if len(repo.upsertCalls) != 0 {
		t.Error("expected no repository calls for invalid input")
	}
}

func TestUpsertService_EmptyPath_ReturnsError(t *testing.T) {
	repo := newMockServiceRepository()
	mgr := NewServiceDiscoveryManager(repo)

	err := mgr.UpsertService(context.Background(), "svc", "", "/root", []string{"Entity"})
	if err == nil {
		t.Fatal("expected error for empty path, got nil")
	}
	if len(repo.upsertCalls) != 0 {
		t.Error("expected no repository calls for invalid input")
	}
}

func TestUpsertService_RepositoryError_Propagates(t *testing.T) {
	repo := newMockServiceRepository()
	repo.upsertErr = errors.New("db write failed")
	mgr := NewServiceDiscoveryManager(repo)

	err := mgr.UpsertService(context.Background(), "svc", "/path", "/root", []string{"Entity"})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !errors.Is(err, repo.upsertErr) {
		t.Errorf("expected wrapped db error, got: %v", err)
	}
}

// --- SetBaseURL Tests ---

func TestSetBaseURL_Success(t *testing.T) {
	repo := newMockServiceRepository()
	repo.services["merchant-service"] = &domain.ServiceInfo{
		Name: "merchant-service",
		Path: "/merchants",
	}
	mgr := NewServiceDiscoveryManager(repo)

	err := mgr.SetBaseURL(context.Background(), "merchant-service", "https://api.example.com")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(repo.setBaseURLCall) != 1 {
		t.Fatalf("expected 1 setBaseURL call, got %d", len(repo.setBaseURLCall))
	}
	if repo.setBaseURLCall[0].baseURL != "https://api.example.com" {
		t.Errorf("expected baseURL 'https://api.example.com', got %q", repo.setBaseURLCall[0].baseURL)
	}
}

func TestSetBaseURL_EmptyServiceName_ReturnsError(t *testing.T) {
	repo := newMockServiceRepository()
	mgr := NewServiceDiscoveryManager(repo)

	err := mgr.SetBaseURL(context.Background(), "", "https://api.example.com")
	if err == nil {
		t.Fatal("expected error for empty service name, got nil")
	}
}

func TestSetBaseURL_EmptyBaseURL_ReturnsError(t *testing.T) {
	repo := newMockServiceRepository()
	mgr := NewServiceDiscoveryManager(repo)

	err := mgr.SetBaseURL(context.Background(), "svc", "")
	if err == nil {
		t.Fatal("expected error for empty base URL, got nil")
	}
}

func TestSetBaseURL_RepositoryError_Propagates(t *testing.T) {
	repo := newMockServiceRepository()
	repo.setBaseURLErr = errors.New("db update failed")
	mgr := NewServiceDiscoveryManager(repo)

	err := mgr.SetBaseURL(context.Background(), "svc", "https://api.example.com")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !errors.Is(err, repo.setBaseURLErr) {
		t.Errorf("expected wrapped db error, got: %v", err)
	}
}

// --- GetServiceForEntity Tests ---

func TestGetServiceForEntity_Success(t *testing.T) {
	repo := newMockServiceRepository()
	svc := &domain.ServiceInfo{
		Name:     "merchant-service",
		Path:     "/merchants",
		RootPath: "/api/v1",
		Entities: []string{"Merchant", "Store"},
	}
	repo.services["merchant-service"] = svc
	repo.entityMapping["Merchant"] = svc
	repo.entityMapping["Store"] = svc
	mgr := NewServiceDiscoveryManager(repo)

	result, err := mgr.GetServiceForEntity(context.Background(), "Merchant")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected service info, got nil")
	}
	if result.Name != "merchant-service" {
		t.Errorf("expected service name 'merchant-service', got %q", result.Name)
	}
}

func TestGetServiceForEntity_NotFound_ReturnsNil(t *testing.T) {
	repo := newMockServiceRepository()
	mgr := NewServiceDiscoveryManager(repo)

	result, err := mgr.GetServiceForEntity(context.Background(), "UnknownEntity")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result != nil {
		t.Errorf("expected nil for unknown entity, got %v", result)
	}
}

func TestGetServiceForEntity_EmptyEntityName_ReturnsError(t *testing.T) {
	repo := newMockServiceRepository()
	mgr := NewServiceDiscoveryManager(repo)

	_, err := mgr.GetServiceForEntity(context.Background(), "")
	if err == nil {
		t.Fatal("expected error for empty entity name, got nil")
	}
}

func TestGetServiceForEntity_RepositoryError_Propagates(t *testing.T) {
	repo := newMockServiceRepository()
	repo.getForEntityErr = errors.New("db read failed")
	mgr := NewServiceDiscoveryManager(repo)

	_, err := mgr.GetServiceForEntity(context.Background(), "Merchant")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !errors.Is(err, repo.getForEntityErr) {
		t.Errorf("expected wrapped db error, got: %v", err)
	}
}

// --- ResolveFullURL Tests ---

func TestResolveFullURL_Success(t *testing.T) {
	repo := newMockServiceRepository()
	repo.services["merchant-service"] = &domain.ServiceInfo{
		Name:     "merchant-service",
		BaseURL:  "https://api.example.com",
		RootPath: "/api/v1",
		Path:     "/merchants",
	}
	mgr := NewServiceDiscoveryManager(repo)

	url, err := mgr.ResolveFullURL(context.Background(), "merchant-service")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	expected := "https://api.example.com/api/v1/merchants"
	if url != expected {
		t.Errorf("expected %q, got %q", expected, url)
	}
}

func TestResolveFullURL_TrailingSlashHandling(t *testing.T) {
	repo := newMockServiceRepository()
	repo.services["svc"] = &domain.ServiceInfo{
		Name:     "svc",
		BaseURL:  "https://api.example.com/",
		RootPath: "/api/v1/",
		Path:     "/merchants/",
	}
	mgr := NewServiceDiscoveryManager(repo)

	url, err := mgr.ResolveFullURL(context.Background(), "svc")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	expected := "https://api.example.com/api/v1/merchants"
	if url != expected {
		t.Errorf("expected %q, got %q", expected, url)
	}
}

func TestResolveFullURL_NoRootPath(t *testing.T) {
	repo := newMockServiceRepository()
	repo.services["svc"] = &domain.ServiceInfo{
		Name:     "svc",
		BaseURL:  "https://api.example.com",
		RootPath: "",
		Path:     "/merchants",
	}
	mgr := NewServiceDiscoveryManager(repo)

	url, err := mgr.ResolveFullURL(context.Background(), "svc")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	expected := "https://api.example.com/merchants"
	if url != expected {
		t.Errorf("expected %q, got %q", expected, url)
	}
}

func TestResolveFullURL_PathWithoutLeadingSlash(t *testing.T) {
	repo := newMockServiceRepository()
	repo.services["svc"] = &domain.ServiceInfo{
		Name:     "svc",
		BaseURL:  "https://api.example.com",
		RootPath: "api/v1",
		Path:     "merchants",
	}
	mgr := NewServiceDiscoveryManager(repo)

	url, err := mgr.ResolveFullURL(context.Background(), "svc")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	expected := "https://api.example.com/api/v1/merchants"
	if url != expected {
		t.Errorf("expected %q, got %q", expected, url)
	}
}

func TestResolveFullURL_EmptyServiceName_ReturnsError(t *testing.T) {
	repo := newMockServiceRepository()
	mgr := NewServiceDiscoveryManager(repo)

	_, err := mgr.ResolveFullURL(context.Background(), "")
	if err == nil {
		t.Fatal("expected error for empty service name, got nil")
	}
}

func TestResolveFullURL_ServiceNotFound_ReturnsError(t *testing.T) {
	repo := newMockServiceRepository()
	mgr := NewServiceDiscoveryManager(repo)

	_, err := mgr.ResolveFullURL(context.Background(), "nonexistent")
	if err == nil {
		t.Fatal("expected error for nonexistent service, got nil")
	}
}

func TestResolveFullURL_NoBaseURL_ReturnsError(t *testing.T) {
	repo := newMockServiceRepository()
	repo.services["svc"] = &domain.ServiceInfo{
		Name:     "svc",
		BaseURL:  "",
		RootPath: "/api/v1",
		Path:     "/merchants",
	}
	mgr := NewServiceDiscoveryManager(repo)

	_, err := mgr.ResolveFullURL(context.Background(), "svc")
	if err == nil {
		t.Fatal("expected error when base URL is not configured, got nil")
	}
}

func TestResolveFullURL_RepositoryError_Propagates(t *testing.T) {
	repo := newMockServiceRepository()
	repo.getByNameErr = errors.New("db connection lost")
	mgr := NewServiceDiscoveryManager(repo)

	_, err := mgr.ResolveFullURL(context.Background(), "svc")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

// --- joinURLParts Tests ---

func TestJoinURLParts(t *testing.T) {
	tests := []struct {
		name     string
		parts    []string
		expected string
	}{
		{
			name:     "standard parts",
			parts:    []string{"https://api.example.com", "/api/v1", "/merchants"},
			expected: "https://api.example.com/api/v1/merchants",
		},
		{
			name:     "trailing slashes",
			parts:    []string{"https://api.example.com/", "/api/v1/", "/merchants/"},
			expected: "https://api.example.com/api/v1/merchants",
		},
		{
			name:     "no leading slashes on parts",
			parts:    []string{"https://api.example.com", "api/v1", "merchants"},
			expected: "https://api.example.com/api/v1/merchants",
		},
		{
			name:     "empty middle part",
			parts:    []string{"https://api.example.com", "", "/merchants"},
			expected: "https://api.example.com/merchants",
		},
		{
			name:     "all empty",
			parts:    []string{"", "", ""},
			expected: "",
		},
		{
			name:     "only base URL",
			parts:    []string{"https://api.example.com"},
			expected: "https://api.example.com",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := joinURLParts(tt.parts...)
			if result != tt.expected {
				t.Errorf("joinURLParts(%v) = %q, want %q", tt.parts, result, tt.expected)
			}
		})
	}
}
