package usecase

import (
	"context"
	"fmt"
	"strings"

	"github.com/datahub-federation/datahub-federation/internal/governance/domain"
)

// ServiceRepository is the port interface for service persistence.
type ServiceRepository interface {
	UpsertService(ctx context.Context, name, path, rootPath string, entities []string) error
	SetBaseURL(ctx context.Context, serviceName, baseURL string) error
	GetServiceByName(ctx context.Context, name string) (*domain.ServiceInfo, error)
	GetServiceForEntity(ctx context.Context, entityName string) (*domain.ServiceInfo, error)
	ListServices(ctx context.Context) ([]domain.ServiceInfo, error)
}

// ServiceDiscoveryManager implements the service discovery use case.
type ServiceDiscoveryManager struct {
	repo ServiceRepository
}

// NewServiceDiscoveryManager creates a new ServiceDiscoveryManager with the given repository.
func NewServiceDiscoveryManager(repo ServiceRepository) *ServiceDiscoveryManager {
	return &ServiceDiscoveryManager{repo: repo}
}

// UpsertService creates or updates a service with its path, root path, and entity list.
func (sd *ServiceDiscoveryManager) UpsertService(ctx context.Context, name, path, rootPath string, entities []string) error {
	if name == "" {
		return fmt.Errorf("service name must not be empty")
	}
	if path == "" {
		return fmt.Errorf("service path must not be empty")
	}
	return sd.repo.UpsertService(ctx, name, path, rootPath, entities)
}

// SetBaseURL updates the base URL for a service.
func (sd *ServiceDiscoveryManager) SetBaseURL(ctx context.Context, serviceName, baseURL string) error {
	if serviceName == "" {
		return fmt.Errorf("service name must not be empty")
	}
	if baseURL == "" {
		return fmt.Errorf("base URL must not be empty")
	}
	return sd.repo.SetBaseURL(ctx, serviceName, baseURL)
}

// GetServiceForEntity finds which service serves a given entity.
func (sd *ServiceDiscoveryManager) GetServiceForEntity(ctx context.Context, entityName string) (*domain.ServiceInfo, error) {
	if entityName == "" {
		return nil, fmt.Errorf("entity name must not be empty")
	}
	return sd.repo.GetServiceForEntity(ctx, entityName)
}

// ResolveFullURL constructs the full endpoint URL by combining base URL + root path + service path.
// Example: baseURL="https://api.example.com", rootPath="/api/v1", path="/merchants"
// → "https://api.example.com/api/v1/merchants"
func (sd *ServiceDiscoveryManager) ResolveFullURL(ctx context.Context, serviceName string) (string, error) {
	if serviceName == "" {
		return "", fmt.Errorf("service name must not be empty")
	}

	svc, err := sd.repo.GetServiceByName(ctx, serviceName)
	if err != nil {
		return "", fmt.Errorf("failed to get service %q: %w", serviceName, err)
	}
	if svc == nil {
		return "", fmt.Errorf("service %q not found", serviceName)
	}
	if svc.BaseURL == "" {
		return "", fmt.Errorf("base URL not configured for service %q", serviceName)
	}

	fullURL := joinURLParts(svc.BaseURL, svc.RootPath, svc.Path)
	return fullURL, nil
}

// joinURLParts joins URL parts handling trailing/leading slashes properly.
func joinURLParts(parts ...string) string {
	var result strings.Builder
	for i, part := range parts {
		if part == "" {
			continue
		}
		if i == 0 {
			// First part: keep as-is but trim trailing slash
			result.WriteString(strings.TrimRight(part, "/"))
		} else {
			// Subsequent parts: ensure leading slash, no trailing slash
			p := part
			if !strings.HasPrefix(p, "/") {
				p = "/" + p
			}
			p = strings.TrimRight(p, "/")
			result.WriteString(p)
		}
	}
	return result.String()
}
