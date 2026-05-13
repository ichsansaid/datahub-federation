package handler

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"github.com/datahub-federation/datahub-federation/internal/governance/domain"
	"github.com/datahub-federation/datahub-federation/internal/governance/usecase"
)

// UserHandler handles user management endpoints.
type UserHandler struct {
	userRepo usecase.UserRepository
}

// NewUserHandler creates a new UserHandler.
func NewUserHandler(userRepo usecase.UserRepository) *UserHandler {
	return &UserHandler{userRepo: userRepo}
}

type createUserRequest struct {
	Username    string   `json:"username"`
	Password    string   `json:"password"`
	DisplayName string   `json:"display_name"`
	Roles       []string `json:"roles"`
}

type updateUserRequest struct {
	DisplayName *string  `json:"display_name,omitempty"`
	IsActive    *bool    `json:"is_active,omitempty"`
	Roles       []string `json:"roles,omitempty"`
}

type userResponse struct {
	ID          string   `json:"id"`
	Username    string   `json:"username"`
	DisplayName string   `json:"display_name"`
	IsActive    bool     `json:"is_active"`
	Roles       []string `json:"roles"`
	CreatedAt   string   `json:"created_at"`
	UpdatedAt   string   `json:"updated_at"`
}

// HandleCreateUser handles POST /admin/users.
func (h *UserHandler) HandleCreateUser(c *gin.Context) {
	var req createUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		JSendFail(c, http.StatusBadRequest, gin.H{"body": "invalid JSON request body"})
		return
	}

	if req.Username == "" || req.Password == "" {
		JSendFail(c, http.StatusBadRequest, gin.H{"fields": "username and password are required"})
		return
	}

	// Check if username already exists
	existing, err := h.userRepo.GetByUsername(c.Request.Context(), req.Username)
	if err != nil {
		JSendError(c, http.StatusInternalServerError, "failed to check username")
		return
	}
	if existing != nil {
		JSendFail(c, http.StatusConflict, gin.H{"username": fmt.Sprintf("username '%s' already exists", req.Username)})
		return
	}

	// Hash password
	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), 12)
	if err != nil {
		JSendError(c, http.StatusInternalServerError, "failed to hash password")
		return
	}

	displayName := req.DisplayName
	if displayName == "" {
		displayName = req.Username
	}

	now := time.Now()
	user := &domain.User{
		ID:           uuid.New().String(),
		Username:     req.Username,
		PasswordHash: string(hash),
		DisplayName:  displayName,
		IsActive:     true,
		CreatedAt:    now,
		UpdatedAt:    now,
	}

	if err := h.userRepo.Create(c.Request.Context(), user); err != nil {
		JSendError(c, http.StatusInternalServerError, "failed to create user")
		return
	}

	// Assign roles
	var roleNames []string
	for _, roleName := range req.Roles {
		role, err := h.userRepo.GetRoleByName(c.Request.Context(), roleName)
		if err != nil || role == nil {
			continue
		}
		if err := h.userRepo.AssignRole(c.Request.Context(), user.ID, role.ID); err != nil {
			continue
		}
		roleNames = append(roleNames, roleName)
	}

	JSendSuccess(c, http.StatusCreated, gin.H{"user": userResponse{
		ID:          user.ID,
		Username:    user.Username,
		DisplayName: user.DisplayName,
		IsActive:    user.IsActive,
		Roles:       roleNames,
		CreatedAt:   user.CreatedAt.Format(time.RFC3339),
		UpdatedAt:   user.UpdatedAt.Format(time.RFC3339),
	}})
}

// HandleListUsers handles GET /admin/users.
func (h *UserHandler) HandleListUsers(c *gin.Context) {
	params, err := domain.ParsePagination(c.Query("limit"), c.Query("offset"))
	if err != nil {
		JSendFail(c, http.StatusBadRequest, gin.H{"pagination": err.Error()})
		return
	}

	users, total, err := h.userRepo.List(c.Request.Context(), params)
	if err != nil {
		JSendError(c, http.StatusInternalServerError, "failed to list users")
		return
	}

	resp := make([]userResponse, 0, len(users))
	for _, u := range users {
		roles, _ := h.userRepo.GetUserRoles(c.Request.Context(), u.ID)
		var roleNames []string
		for _, r := range roles {
			roleNames = append(roleNames, r.Name)
		}
		resp = append(resp, userResponse{
			ID:          u.ID,
			Username:    u.Username,
			DisplayName: u.DisplayName,
			IsActive:    u.IsActive,
			Roles:       roleNames,
			CreatedAt:   u.CreatedAt.Format(time.RFC3339),
			UpdatedAt:   u.UpdatedAt.Format(time.RFC3339),
		})
	}

	meta := domain.NewPaginationMetadata(params, total)
	JSendSuccess(c, http.StatusOK, gin.H{"users": resp, "pagination": meta})
}

// HandleUpdateUser handles PUT /admin/users/:id.
func (h *UserHandler) HandleUpdateUser(c *gin.Context) {
	userID := c.Param("id")

	var req updateUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		JSendFail(c, http.StatusBadRequest, gin.H{"body": "invalid JSON request body"})
		return
	}

	user, err := h.userRepo.GetByID(c.Request.Context(), userID)
	if err != nil {
		JSendError(c, http.StatusInternalServerError, "failed to get user")
		return
	}
	if user == nil {
		JSendFail(c, http.StatusNotFound, gin.H{"user": fmt.Sprintf("user '%s' not found", userID)})
		return
	}

	if req.DisplayName != nil {
		user.DisplayName = *req.DisplayName
	}
	if req.IsActive != nil {
		user.IsActive = *req.IsActive
	}
	user.UpdatedAt = time.Now()

	if err := h.userRepo.Update(c.Request.Context(), user); err != nil {
		if strings.Contains(err.Error(), "not found") {
			JSendFail(c, http.StatusNotFound, gin.H{"user": err.Error()})
			return
		}
		JSendError(c, http.StatusInternalServerError, "failed to update user")
		return
	}

	// Update roles if provided
	if req.Roles != nil {
		// Remove all existing roles
		existingRoles, _ := h.userRepo.GetUserRoles(c.Request.Context(), userID)
		for _, r := range existingRoles {
			_ = h.userRepo.RemoveRole(c.Request.Context(), userID, r.ID)
		}
		// Assign new roles
		for _, roleName := range req.Roles {
			role, err := h.userRepo.GetRoleByName(c.Request.Context(), roleName)
			if err != nil || role == nil {
				continue
			}
			_ = h.userRepo.AssignRole(c.Request.Context(), userID, role.ID)
		}
	}

	// Get updated roles
	roles, _ := h.userRepo.GetUserRoles(c.Request.Context(), userID)
	var roleNames []string
	for _, r := range roles {
		roleNames = append(roleNames, r.Name)
	}

	JSendSuccess(c, http.StatusOK, gin.H{"user": userResponse{
		ID:          user.ID,
		Username:    user.Username,
		DisplayName: user.DisplayName,
		IsActive:    user.IsActive,
		Roles:       roleNames,
		CreatedAt:   user.CreatedAt.Format(time.RFC3339),
		UpdatedAt:   user.UpdatedAt.Format(time.RFC3339),
	}})
}

// HandleDeleteUser handles DELETE /admin/users/:id.
func (h *UserHandler) HandleDeleteUser(c *gin.Context) {
	userID := c.Param("id")

	err := h.userRepo.Delete(c.Request.Context(), userID)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			JSendFail(c, http.StatusNotFound, gin.H{"user": fmt.Sprintf("user '%s' not found", userID)})
			return
		}
		JSendError(c, http.StatusInternalServerError, "failed to delete user")
		return
	}

	JSendSuccess(c, http.StatusOK, nil)
}


