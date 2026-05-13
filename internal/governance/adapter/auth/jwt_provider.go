package auth

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/datahub-federation/datahub-federation/internal/governance/domain"
	"github.com/datahub-federation/datahub-federation/internal/governance/usecase"
)

// JWTProvider implements domain.AuthProvider using JWT tokens with bcrypt passwords.
type JWTProvider struct {
	userRepo usecase.UserRepository
	secret   []byte
	tokenTTL time.Duration
	issuer   string
}

// Compile-time check that JWTProvider implements domain.AuthProvider.
var _ domain.AuthProvider = (*JWTProvider)(nil)

// NewJWTProvider creates a new JWT auth provider.
func NewJWTProvider(userRepo usecase.UserRepository, secret []byte, tokenTTL time.Duration) *JWTProvider {
	if tokenTTL == 0 {
		tokenTTL = 24 * time.Hour
	}
	return &JWTProvider{
		userRepo: userRepo,
		secret:   secret,
		tokenTTL: tokenTTL,
		issuer:   "datahub-federation",
	}
}

// jwtHeader is the fixed JWT header for HS256.
type jwtHeader struct {
	Alg string `json:"alg"`
	Typ string `json:"typ"`
}

// jwtClaims represents the JWT payload claims.
type jwtClaims struct {
	Sub         string   `json:"sub"`
	Username    string   `json:"username"`
	Roles       []string `json:"roles"`
	Permissions []string `json:"permissions"`
	Iat         int64    `json:"iat"`
	Exp         int64    `json:"exp"`
	Iss         string   `json:"iss"`
}

// Authenticate extracts and validates the Bearer token from the Authorization header.
func (p *JWTProvider) Authenticate(ctx context.Context, r *http.Request) (*domain.AuthIdentity, error) {
	authHeader := r.Header.Get("Authorization")
	if authHeader == "" {
		return nil, domain.ErrTokenInvalid
	}

	parts := strings.SplitN(authHeader, " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return nil, domain.ErrTokenInvalid
	}

	tokenStr := parts[1]
	if tokenStr == "" {
		return nil, domain.ErrTokenInvalid
	}

	claims, err := p.validateToken(tokenStr)
	if err != nil {
		return nil, err
	}

	identity := &domain.AuthIdentity{
		UserID:   claims.Sub,
		Username: claims.Username,
		Roles:    claims.Roles,
	}

	for _, perm := range claims.Permissions {
		identity.Permissions = append(identity.Permissions, domain.Permission(perm))
	}

	return identity, nil
}

// Login validates username/password against bcrypt hash, generates JWT token.
func (p *JWTProvider) Login(ctx context.Context, creds domain.LoginCredentials) (*domain.LoginResult, error) {
	user, err := p.userRepo.GetByUsername(ctx, creds.Username)
	if err != nil {
		return nil, fmt.Errorf("lookup user: %w", err)
	}
	if user == nil {
		return nil, domain.ErrInvalidCredentials
	}

	if !user.IsActive {
		return nil, domain.ErrUserInactive
	}

	// Compare bcrypt hash
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(creds.Password)); err != nil {
		return nil, domain.ErrInvalidCredentials
	}

	// Get user roles and permissions
	roles, err := p.userRepo.GetUserRoles(ctx, user.ID)
	if err != nil {
		return nil, fmt.Errorf("get user roles: %w", err)
	}

	var roleNames []string
	var permissions []domain.Permission
	permSet := make(map[domain.Permission]bool)

	for _, role := range roles {
		roleNames = append(roleNames, role.Name)
		for _, perm := range role.Permissions {
			if !permSet[perm] {
				permSet[perm] = true
				permissions = append(permissions, perm)
			}
		}
	}

	// Generate JWT
	now := time.Now()
	expiresAt := now.Add(p.tokenTTL)

	permStrings := make([]string, len(permissions))
	for i, perm := range permissions {
		permStrings[i] = string(perm)
	}

	claims := jwtClaims{
		Sub:         user.ID,
		Username:    user.Username,
		Roles:       roleNames,
		Permissions: permStrings,
		Iat:         now.Unix(),
		Exp:         expiresAt.Unix(),
		Iss:         p.issuer,
	}

	tokenStr, err := p.signToken(claims)
	if err != nil {
		return nil, fmt.Errorf("sign token: %w", err)
	}

	return &domain.LoginResult{
		Token: tokenStr,
		Identity: domain.AuthIdentity{
			UserID:      user.ID,
			Username:    user.Username,
			Roles:       roleNames,
			Permissions: permissions,
		},
		ExpiresAt: expiresAt,
	}, nil
}

// Logout is a no-op for stateless JWT (token expires naturally).
func (p *JWTProvider) Logout(_ context.Context, _ string) error {
	return nil
}

// GetUserProfile fetches user with roles and permissions from the database.
func (p *JWTProvider) GetUserProfile(ctx context.Context, userID string) (*domain.UserProfile, error) {
	user, err := p.userRepo.GetByID(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("get user: %w", err)
	}
	if user == nil {
		return nil, domain.ErrUserNotFound
	}

	roles, err := p.userRepo.GetUserRoles(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("get user roles: %w", err)
	}

	var roleNames []string
	var permissions []domain.Permission
	permSet := make(map[domain.Permission]bool)

	for _, role := range roles {
		roleNames = append(roleNames, role.Name)
		for _, perm := range role.Permissions {
			if !permSet[perm] {
				permSet[perm] = true
				permissions = append(permissions, perm)
			}
		}
	}

	return &domain.UserProfile{
		ID:          user.ID,
		Username:    user.Username,
		DisplayName: user.DisplayName,
		Roles:       roleNames,
		Permissions: permissions,
	}, nil
}

// ProviderName returns "jwt".
func (p *JWTProvider) ProviderName() string {
	return "jwt"
}

// signToken creates a signed JWT token string.
func (p *JWTProvider) signToken(claims jwtClaims) (string, error) {
	header := jwtHeader{Alg: "HS256", Typ: "JWT"}

	headerJSON, err := json.Marshal(header)
	if err != nil {
		return "", fmt.Errorf("marshal header: %w", err)
	}

	claimsJSON, err := json.Marshal(claims)
	if err != nil {
		return "", fmt.Errorf("marshal claims: %w", err)
	}

	headerB64 := base64.RawURLEncoding.EncodeToString(headerJSON)
	claimsB64 := base64.RawURLEncoding.EncodeToString(claimsJSON)

	signingInput := headerB64 + "." + claimsB64
	signature := p.hmacSign([]byte(signingInput))
	signatureB64 := base64.RawURLEncoding.EncodeToString(signature)

	return signingInput + "." + signatureB64, nil
}

// validateToken parses and validates a JWT token string.
func (p *JWTProvider) validateToken(tokenStr string) (*jwtClaims, error) {
	parts := strings.Split(tokenStr, ".")
	if len(parts) != 3 {
		return nil, domain.ErrTokenInvalid
	}

	// Verify signature
	signingInput := parts[0] + "." + parts[1]
	expectedSig := p.hmacSign([]byte(signingInput))
	actualSig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return nil, domain.ErrTokenInvalid
	}

	if !hmac.Equal(expectedSig, actualSig) {
		return nil, domain.ErrTokenInvalid
	}

	// Decode header to verify algorithm
	headerJSON, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, domain.ErrTokenInvalid
	}

	var header jwtHeader
	if err := json.Unmarshal(headerJSON, &header); err != nil {
		return nil, domain.ErrTokenInvalid
	}
	if header.Alg != "HS256" {
		return nil, domain.ErrTokenInvalid
	}

	// Decode claims
	claimsJSON, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, domain.ErrTokenInvalid
	}

	var claims jwtClaims
	if err := json.Unmarshal(claimsJSON, &claims); err != nil {
		return nil, domain.ErrTokenInvalid
	}

	// Check expiry
	if claims.Exp > 0 && time.Now().Unix() > claims.Exp {
		return nil, domain.ErrTokenExpired
	}

	return &claims, nil
}

// hmacSign creates an HMAC-SHA256 signature.
func (p *JWTProvider) hmacSign(data []byte) []byte {
	mac := hmac.New(sha256.New, p.secret)
	mac.Write(data)
	return mac.Sum(nil)
}
