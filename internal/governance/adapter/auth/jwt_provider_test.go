package auth

import (
	"context"
	"net/http"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/datahub-federation/datahub-federation/internal/governance/domain"
)

// mockUserRepo implements usecase.UserRepository for testing.
type mockUserRepo struct {
	users map[string]*domain.User
	roles map[string][]domain.Role
}

func newMockUserRepo() *mockUserRepo {
	return &mockUserRepo{
		users: make(map[string]*domain.User),
		roles: make(map[string][]domain.Role),
	}
}

func (m *mockUserRepo) GetByUsername(_ context.Context, username string) (*domain.User, error) {
	for _, u := range m.users {
		if u.Username == username {
			return u, nil
		}
	}
	return nil, nil
}

func (m *mockUserRepo) GetByID(_ context.Context, id string) (*domain.User, error) {
	return m.users[id], nil
}

func (m *mockUserRepo) Create(_ context.Context, user *domain.User) error {
	m.users[user.ID] = user
	return nil
}

func (m *mockUserRepo) Update(_ context.Context, user *domain.User) error {
	m.users[user.ID] = user
	return nil
}

func (m *mockUserRepo) Delete(_ context.Context, id string) error {
	delete(m.users, id)
	return nil
}

func (m *mockUserRepo) List(_ context.Context, _ domain.PaginationParams) ([]domain.User, int, error) {
	var users []domain.User
	for _, u := range m.users {
		users = append(users, *u)
	}
	return users, len(users), nil
}

func (m *mockUserRepo) GetUserRoles(_ context.Context, userID string) ([]domain.Role, error) {
	return m.roles[userID], nil
}

func (m *mockUserRepo) AssignRole(_ context.Context, userID, roleID string) error {
	return nil
}

func (m *mockUserRepo) RemoveRole(_ context.Context, userID, roleID string) error {
	return nil
}

func (m *mockUserRepo) GetRoleByName(_ context.Context, name string) (*domain.Role, error) {
	for _, roles := range m.roles {
		for _, r := range roles {
			if r.Name == name {
				return &r, nil
			}
		}
	}
	return nil, nil
}

func setupTestProvider() (*JWTProvider, *mockUserRepo) {
	repo := newMockUserRepo()

	// Create a test user with bcrypt password
	hash, _ := bcrypt.GenerateFromPassword([]byte("password123"), 10)
	repo.users["user-1"] = &domain.User{
		ID:           "user-1",
		Username:     "testuser",
		PasswordHash: string(hash),
		DisplayName:  "Test User",
		IsActive:     true,
		CreatedAt:    time.Now(),
		UpdatedAt:    time.Now(),
	}

	repo.roles["user-1"] = []domain.Role{
		{
			ID:          "role-1",
			Name:        "admin",
			Permissions: []domain.Permission{domain.PermManageTenants, domain.PermViewAudit},
		},
	}

	provider := NewJWTProvider(repo, []byte("test-secret"), 1*time.Hour)
	return provider, repo
}

func TestJWTProvider_Login_Success(t *testing.T) {
	provider, _ := setupTestProvider()

	result, err := provider.Login(context.Background(), domain.LoginCredentials{
		Username: "testuser",
		Password: "password123",
	})
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if result.Token == "" {
		t.Error("expected non-empty token")
	}
	if result.Identity.UserID != "user-1" {
		t.Errorf("expected user ID 'user-1', got %q", result.Identity.UserID)
	}
	if result.Identity.Username != "testuser" {
		t.Errorf("expected username 'testuser', got %q", result.Identity.Username)
	}
	if len(result.Identity.Roles) != 1 || result.Identity.Roles[0] != "admin" {
		t.Errorf("expected roles [admin], got %v", result.Identity.Roles)
	}
	if len(result.Identity.Permissions) != 2 {
		t.Errorf("expected 2 permissions, got %d", len(result.Identity.Permissions))
	}
}

func TestJWTProvider_Login_InvalidPassword(t *testing.T) {
	provider, _ := setupTestProvider()

	_, err := provider.Login(context.Background(), domain.LoginCredentials{
		Username: "testuser",
		Password: "wrongpassword",
	})
	if err != domain.ErrInvalidCredentials {
		t.Fatalf("expected ErrInvalidCredentials, got %v", err)
	}
}

func TestJWTProvider_Login_UserNotFound(t *testing.T) {
	provider, _ := setupTestProvider()

	_, err := provider.Login(context.Background(), domain.LoginCredentials{
		Username: "nonexistent",
		Password: "password123",
	})
	if err != domain.ErrInvalidCredentials {
		t.Fatalf("expected ErrInvalidCredentials, got %v", err)
	}
}

func TestJWTProvider_Login_InactiveUser(t *testing.T) {
	provider, repo := setupTestProvider()
	repo.users["user-1"].IsActive = false

	_, err := provider.Login(context.Background(), domain.LoginCredentials{
		Username: "testuser",
		Password: "password123",
	})
	if err != domain.ErrUserInactive {
		t.Fatalf("expected ErrUserInactive, got %v", err)
	}
}

func TestJWTProvider_Authenticate_ValidToken(t *testing.T) {
	provider, _ := setupTestProvider()

	// Login to get a token
	result, err := provider.Login(context.Background(), domain.LoginCredentials{
		Username: "testuser",
		Password: "password123",
	})
	if err != nil {
		t.Fatalf("login failed: %v", err)
	}

	// Authenticate with the token
	req, _ := http.NewRequest("GET", "/test", nil)
	req.Header.Set("Authorization", "Bearer "+result.Token)

	identity, err := provider.Authenticate(context.Background(), req)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if identity.UserID != "user-1" {
		t.Errorf("expected user ID 'user-1', got %q", identity.UserID)
	}
	if identity.Username != "testuser" {
		t.Errorf("expected username 'testuser', got %q", identity.Username)
	}
}

func TestJWTProvider_Authenticate_NoHeader(t *testing.T) {
	provider, _ := setupTestProvider()

	req, _ := http.NewRequest("GET", "/test", nil)

	_, err := provider.Authenticate(context.Background(), req)
	if err != domain.ErrTokenInvalid {
		t.Fatalf("expected ErrTokenInvalid, got %v", err)
	}
}

func TestJWTProvider_Authenticate_InvalidToken(t *testing.T) {
	provider, _ := setupTestProvider()

	req, _ := http.NewRequest("GET", "/test", nil)
	req.Header.Set("Authorization", "Bearer invalid.token.here")

	_, err := provider.Authenticate(context.Background(), req)
	if err != domain.ErrTokenInvalid {
		t.Fatalf("expected ErrTokenInvalid, got %v", err)
	}
}

func TestJWTProvider_Authenticate_ExpiredToken(t *testing.T) {
	repo := newMockUserRepo()
	hash, _ := bcrypt.GenerateFromPassword([]byte("password123"), 10)
	repo.users["user-1"] = &domain.User{
		ID:           "user-1",
		Username:     "testuser",
		PasswordHash: string(hash),
		IsActive:     true,
	}
	repo.roles["user-1"] = []domain.Role{{ID: "r1", Name: "admin", Permissions: []domain.Permission{domain.PermViewAudit}}}

	// Create provider with 1 second TTL
	provider := NewJWTProvider(repo, []byte("test-secret"), 1*time.Second)

	result, err := provider.Login(context.Background(), domain.LoginCredentials{
		Username: "testuser",
		Password: "password123",
	})
	if err != nil {
		t.Fatalf("login failed: %v", err)
	}

	// Wait for token to expire (Unix timestamps have second granularity)
	time.Sleep(2 * time.Second)

	req, _ := http.NewRequest("GET", "/test", nil)
	req.Header.Set("Authorization", "Bearer "+result.Token)

	_, err = provider.Authenticate(context.Background(), req)
	if err != domain.ErrTokenExpired {
		t.Fatalf("expected ErrTokenExpired, got %v", err)
	}
}

func TestJWTProvider_Authenticate_WrongSecret(t *testing.T) {
	repo := newMockUserRepo()
	hash, _ := bcrypt.GenerateFromPassword([]byte("password123"), 10)
	repo.users["user-1"] = &domain.User{
		ID:           "user-1",
		Username:     "testuser",
		PasswordHash: string(hash),
		IsActive:     true,
	}
	repo.roles["user-1"] = []domain.Role{{ID: "r1", Name: "admin", Permissions: []domain.Permission{domain.PermViewAudit}}}

	provider1 := NewJWTProvider(repo, []byte("secret-1"), 1*time.Hour)
	provider2 := NewJWTProvider(repo, []byte("secret-2"), 1*time.Hour)

	// Login with provider1
	result, _ := provider1.Login(context.Background(), domain.LoginCredentials{
		Username: "testuser",
		Password: "password123",
	})

	// Try to authenticate with provider2 (different secret)
	req, _ := http.NewRequest("GET", "/test", nil)
	req.Header.Set("Authorization", "Bearer "+result.Token)

	_, err := provider2.Authenticate(context.Background(), req)
	if err != domain.ErrTokenInvalid {
		t.Fatalf("expected ErrTokenInvalid, got %v", err)
	}
}

func TestJWTProvider_GetUserProfile(t *testing.T) {
	provider, _ := setupTestProvider()

	profile, err := provider.GetUserProfile(context.Background(), "user-1")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if profile.ID != "user-1" {
		t.Errorf("expected ID 'user-1', got %q", profile.ID)
	}
	if profile.Username != "testuser" {
		t.Errorf("expected username 'testuser', got %q", profile.Username)
	}
	if profile.DisplayName != "Test User" {
		t.Errorf("expected display name 'Test User', got %q", profile.DisplayName)
	}
	if len(profile.Roles) != 1 || profile.Roles[0] != "admin" {
		t.Errorf("expected roles [admin], got %v", profile.Roles)
	}
}

func TestJWTProvider_GetUserProfile_NotFound(t *testing.T) {
	provider, _ := setupTestProvider()

	_, err := provider.GetUserProfile(context.Background(), "nonexistent")
	if err != domain.ErrUserNotFound {
		t.Fatalf("expected ErrUserNotFound, got %v", err)
	}
}

func TestJWTProvider_ProviderName(t *testing.T) {
	provider, _ := setupTestProvider()
	if provider.ProviderName() != "jwt" {
		t.Errorf("expected 'jwt', got %q", provider.ProviderName())
	}
}

func TestJWTProvider_Logout(t *testing.T) {
	provider, _ := setupTestProvider()
	err := provider.Logout(context.Background(), "some-token")
	if err != nil {
		t.Fatalf("expected no error from logout, got %v", err)
	}
}
