package controllers

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"atlas-erp/services/core/middlewares"
	"atlas-erp/services/core/models"
	"atlas-erp/services/core/utils"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
	"gorm.io/gorm"
)

type createUserRequest struct {
	TenantID *uuid.UUID        `json:"tenant_id,omitempty"`
	Email    string            `json:"email"`
	FullName string            `json:"full_name"`
	Password string            `json:"password"`
	RoleName string            `json:"role_name"`
	Status   models.UserStatus `json:"status"`
}

type updateUserRequest struct {
	Email    *string `json:"email,omitempty"`
	FullName *string `json:"full_name,omitempty"`
}

type updateUserStatusRequest struct {
	Status    models.UserStatus `json:"status"`
	IsEnabled *bool             `json:"is_enabled,omitempty"`
}

type updateUserRolesRequest struct {
	Roles []string `json:"roles"`
}

type managedUserResponse struct {
	ID        uuid.UUID         `json:"id"`
	TenantID  *uuid.UUID        `json:"tenant_id,omitempty"`
	Email     string            `json:"email"`
	FullName  string            `json:"full_name"`
	Status    models.UserStatus `json:"status"`
	Roles     []string          `json:"roles"`
	CreatedAt time.Time         `json:"created_at"`
	UpdatedAt time.Time         `json:"updated_at"`
}

func (c Construct) InviteTenantUser(w http.ResponseWriter, r *http.Request) {
	tenant := middlewares.GetTenant(r)
	if tenant == nil {
		WriteError(w, http.StatusBadRequest, "tenant context missing")
		return
	}

	var req inviteUserRequest
	if !DecodeJSON(r, &req) {
		WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if normalizeEmail(req.Email) == "" {
		WriteError(w, http.StatusBadRequest, "email is required")
		return
	}
	if req.RoleName == "" {
		req.RoleName = "employee"
	}
	req.RoleName = strings.TrimSpace(strings.ToLower(req.RoleName))
	if err := c.validateTenantRole(tenant.ID, req.RoleName); err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	invitedBy := userIDFromRequest(r)
	invite, token, err := c.createUserInvite(tenant.ID, req.Email, req.FullName, req.RoleName, invitedBy)
	if err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	response := map[string]any{
		"invite": invite,
		"token":  token,
	}
	if emailErr := sendInviteEmail(req.Email, token); emailErr != nil {
		response["email_error"] = emailErr.Error()
	}
	c.createAuditLog(r, nil, "auth.invite_user", "user_invite", invite.ID.String(), "")
	WriteJSON(w, http.StatusCreated, response)
}

func (c Construct) CreateTenantUser(w http.ResponseWriter, r *http.Request) {
	tenant := middlewares.GetTenant(r)
	if tenant == nil {
		WriteError(w, http.StatusBadRequest, "tenant context missing")
		return
	}

	var req createUserRequest
	if !DecodeJSON(r, &req) {
		WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	req.TenantID = &tenant.ID

	user, ok := c.createManagedUser(w, req)
	if !ok {
		return
	}

	c.createAuditLog(r, &user, "user.created", "user", user.ID.String(), "")
	WriteJSON(w, http.StatusCreated, c.userResponse(user))
}

func (c Construct) ListTenantUsers(w http.ResponseWriter, r *http.Request) {
	tenant := middlewares.GetTenant(r)
	if tenant == nil {
		WriteError(w, http.StatusBadRequest, "tenant context missing")
		return
	}

	users, err := c.listUsers(c.DB.Where("tenant_id = ?", tenant.ID), r)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to list users")
		return
	}

	WriteJSON(w, http.StatusOK, c.userResponses(users))
}

func (c Construct) GetTenantUser(w http.ResponseWriter, r *http.Request) {
	user, ok := c.tenantUserFromPath(w, r)
	if !ok {
		return
	}
	WriteJSON(w, http.StatusOK, c.userResponse(user))
}

func (c Construct) UpdateTenantUser(w http.ResponseWriter, r *http.Request) {
	user, ok := c.tenantUserFromPath(w, r)
	if !ok {
		return
	}
	c.updateManagedUser(w, r, user)
}

func (c Construct) UpdateTenantUserStatus(w http.ResponseWriter, r *http.Request) {
	user, ok := c.tenantUserFromPath(w, r)
	if !ok {
		return
	}
	c.updateManagedUserStatus(w, r, user)
}

func (c Construct) UpdateTenantUserRoles(w http.ResponseWriter, r *http.Request) {
	user, ok := c.tenantUserFromPath(w, r)
	if !ok {
		return
	}
	c.updateManagedUserRoles(w, r, user)
}

func (c Construct) DeleteTenantUser(w http.ResponseWriter, r *http.Request) {
	user, ok := c.tenantUserFromPath(w, r)
	if !ok {
		return
	}
	c.deleteManagedUser(w, r, user)
}

func (c Construct) ListSystemUsers(w http.ResponseWriter, r *http.Request) {
	q := c.DB.Model(&models.User{})
	if !strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("include_tenant_users")), "true") {
		q = q.Where("tenant_id IS NULL")
	}
	users, err := c.listUsers(q, r)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to list users")
		return
	}
	utils.WriteSuccess(w, http.StatusOK, "users retrieved", c.userResponses(users))
}

func (c Construct) CreateSystemUser(w http.ResponseWriter, r *http.Request) {
	var req createUserRequest
	if !DecodeJSON(r, &req) {
		WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	req.TenantID = nil

	user, ok := c.createManagedUser(w, req)
	if !ok {
		return
	}

	c.createAuditLog(r, &user, "user.created", "user", user.ID.String(), "")
	WriteJSON(w, http.StatusCreated, c.userResponse(user))
}

func (c Construct) GetSystemUser(w http.ResponseWriter, r *http.Request) {
	user, ok := c.systemUserFromPath(w, r)
	if !ok {
		return
	}
	WriteJSON(w, http.StatusOK, c.userResponse(user))
}

func (c Construct) UpdateSystemUser(w http.ResponseWriter, r *http.Request) {
	user, ok := c.systemUserFromPath(w, r)
	if !ok {
		return
	}
	c.updateManagedUser(w, r, user)
}

func (c Construct) UpdateSystemUserStatus(w http.ResponseWriter, r *http.Request) {
	user, ok := c.systemUserFromPath(w, r)
	if !ok {
		return
	}
	c.updateManagedUserStatus(w, r, user)
}

func (c Construct) UpdateSystemUserRoles(w http.ResponseWriter, r *http.Request) {
	user, ok := c.systemUserFromPath(w, r)
	if !ok {
		return
	}
	c.updateManagedUserRoles(w, r, user)
}

func (c Construct) DeleteSystemUser(w http.ResponseWriter, r *http.Request) {
	user, ok := c.systemUserFromPath(w, r)
	if !ok {
		return
	}
	c.deleteManagedUser(w, r, user)
}

func (c Construct) createManagedUser(w http.ResponseWriter, req createUserRequest) (models.User, bool) {
	email := normalizeEmail(req.Email)
	fullName := strings.TrimSpace(req.FullName)
	roleName := strings.TrimSpace(req.RoleName)
	if roleName == "" {
		if req.TenantID == nil {
			roleName = "system_admin"
		} else {
			roleName = "employee"
		}
	}
	if req.Status == "" {
		req.Status = models.UserStatusActive
	}

	if email == "" || !utils.IsValidEmail(email) {
		WriteError(w, http.StatusBadRequest, "valid email is required")
		return models.User{}, false
	}
	if fullName == "" {
		WriteError(w, http.StatusBadRequest, "full_name is required")
		return models.User{}, false
	}
	if fields := utils.ValidatePassword(req.Password); len(fields) > 0 {
		utils.BadRequest(w, "invalid password", fields)
		return models.User{}, false
	}
	if err := c.validateRoleForScope(req.TenantID, roleName); err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return models.User{}, false
	}
	if !isValidUserStatus(req.Status) || req.Status == models.UserStatusInvited {
		WriteError(w, http.StatusBadRequest, "status must be active or disabled")
		return models.User{}, false
	}
	if req.TenantID != nil && !c.tenantExists(*req.TenantID) {
		WriteError(w, http.StatusBadRequest, "tenant not found")
		return models.User{}, false
	}

	var existing models.User
	if err := c.DB.Unscoped().Where("email = ?", email).First(&existing).Error; err == nil {
		WriteError(w, http.StatusConflict, "email is already used")
		return models.User{}, false
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		WriteError(w, http.StatusInternalServerError, "failed to check user email")
		return models.User{}, false
	}

	passwordHash, err := utils.HashPassword(req.Password)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to hash password")
		return models.User{}, false
	}

	user := models.User{
		TenantID:     req.TenantID,
		Email:        email,
		FullName:     fullName,
		PasswordHash: passwordHash,
		Status:       req.Status,
	}
	if err := c.DB.Create(&user).Error; err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to create user")
		return models.User{}, false
	}
	if err := c.assignRole(user.ID, req.TenantID, roleName); err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to assign user role")
		return models.User{}, false
	}

	return user, true
}

func (c Construct) updateManagedUser(w http.ResponseWriter, r *http.Request, user models.User) {
	var req updateUserRequest
	if !DecodeJSON(r, &req) {
		WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	updates := map[string]any{}
	if req.Email != nil {
		email := normalizeEmail(*req.Email)
		if email == "" || !utils.IsValidEmail(email) {
			WriteError(w, http.StatusBadRequest, "valid email is required")
			return
		}
		var existing models.User
		err := c.DB.Unscoped().Where("email = ? AND id <> ?", email, user.ID).First(&existing).Error
		if err == nil {
			WriteError(w, http.StatusConflict, "email is already used")
			return
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			WriteError(w, http.StatusInternalServerError, "failed to check user email")
			return
		}
		updates["email"] = email
	}
	if req.FullName != nil {
		fullName := strings.TrimSpace(*req.FullName)
		if fullName == "" {
			WriteError(w, http.StatusBadRequest, "full_name is required")
			return
		}
		updates["full_name"] = fullName
	}
	if len(updates) == 0 {
		WriteError(w, http.StatusBadRequest, "no user fields provided")
		return
	}

	if err := c.DB.Model(&user).Updates(updates).Error; err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to update user")
		return
	}
	if err := c.DB.First(&user, "id = ?", user.ID).Error; err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to reload user")
		return
	}

	c.createAuditLog(r, &user, "user.updated", "user", user.ID.String(), "")
	WriteJSON(w, http.StatusOK, c.userResponse(user))
}

func (c Construct) updateManagedUserStatus(w http.ResponseWriter, r *http.Request, user models.User) {
	if isCurrentUser(r, user.ID) {
		WriteError(w, http.StatusBadRequest, "cannot change your own account status")
		return
	}

	var req updateUserStatusRequest
	if !DecodeJSON(r, &req) {
		WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Status == "" && req.IsEnabled != nil {
		if *req.IsEnabled {
			req.Status = models.UserStatusActive
		} else {
			req.Status = models.UserStatusDisabled
		}
	}
	if !isValidUserStatus(req.Status) || req.Status == models.UserStatusInvited {
		WriteError(w, http.StatusBadRequest, "status must be active or disabled")
		return
	}

	if err := c.DB.Model(&user).Update("status", req.Status).Error; err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to update user status")
		return
	}
	if req.Status == models.UserStatusDisabled {
		c.invalidateUserSessions(user.ID)
	}
	user.Status = req.Status

	c.createAuditLog(r, &user, "user.status_updated", "user", user.ID.String(), "")
	WriteJSON(w, http.StatusOK, c.userResponse(user))
}

func (c Construct) updateManagedUserRoles(w http.ResponseWriter, r *http.Request, user models.User) {
	if isCurrentUser(r, user.ID) {
		WriteError(w, http.StatusBadRequest, "cannot change your own roles")
		return
	}

	var req updateUserRolesRequest
	if !DecodeJSON(r, &req) {
		WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if len(req.Roles) == 0 {
		WriteError(w, http.StatusBadRequest, "at least one role is required")
		return
	}

	scopeTenantID := user.TenantID
	normalizedRoles := make([]string, 0, len(req.Roles))
	seen := map[string]bool{}
	for _, roleName := range req.Roles {
		roleName = strings.TrimSpace(strings.ToLower(roleName))
		if seen[roleName] {
			continue
		}
		if err := c.validateRoleForScope(scopeTenantID, roleName); err != nil {
			WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
		seen[roleName] = true
		normalizedRoles = append(normalizedRoles, roleName)
	}

	if err := c.replaceUserRoles(user.ID, scopeTenantID, normalizedRoles); err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to update user roles")
		return
	}

	c.createAuditLog(r, &user, "user.roles_updated", "user", user.ID.String(), "")
	WriteJSON(w, http.StatusOK, c.userResponse(user))
}

func (c Construct) deleteManagedUser(w http.ResponseWriter, r *http.Request, user models.User) {
	if isCurrentUser(r, user.ID) {
		WriteError(w, http.StatusBadRequest, "cannot remove your own account")
		return
	}
	if err := c.DB.Delete(&user).Error; err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to remove user")
		return
	}
	c.invalidateUserSessions(user.ID)
	c.DB.Where("user_id = ?", user.ID).Delete(&models.UserRole{})
	c.DB.Where("user_id = ? AND accepted_at IS NULL", user.ID).Delete(&models.UserInvite{})

	c.createAuditLog(r, &user, "user.removed", "user", user.ID.String(), "")
	WriteJSON(w, http.StatusOK, map[string]string{"status": "removed"})
}

func (c Construct) listUsers(query *gorm.DB, r *http.Request) ([]models.User, error) {
	if tenantID := strings.TrimSpace(r.URL.Query().Get("tenant_id")); tenantID != "" {
		parsed, err := uuid.Parse(tenantID)
		if err != nil {
			return nil, err
		}
		query = query.Where("tenant_id = ?", parsed)
	}
	if status := strings.TrimSpace(r.URL.Query().Get("status")); status != "" {
		query = query.Where("status = ?", status)
	}
	if search := strings.TrimSpace(r.URL.Query().Get("search")); search != "" {
		like := "%" + strings.ToLower(search) + "%"
		query = query.Where("LOWER(email) LIKE ? OR LOWER(full_name) LIKE ?", like, like)
	}

	var users []models.User
	err := query.Order("created_at DESC").Find(&users).Error
	return users, err
}

func (c Construct) tenantUserFromPath(w http.ResponseWriter, r *http.Request) (models.User, bool) {
	tenant := middlewares.GetTenant(r)
	if tenant == nil {
		WriteError(w, http.StatusBadRequest, "tenant context missing")
		return models.User{}, false
	}
	id, err := uuid.Parse(mux.Vars(r)["id"])
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid user id")
		return models.User{}, false
	}

	var user models.User
	if err := c.DB.Where("id = ? AND tenant_id = ?", id, tenant.ID).First(&user).Error; err != nil {
		WriteError(w, http.StatusNotFound, "user not found")
		return models.User{}, false
	}
	return user, true
}

func (c Construct) systemUserFromPath(w http.ResponseWriter, r *http.Request) (models.User, bool) {
	id, err := uuid.Parse(mux.Vars(r)["id"])
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid user id")
		return models.User{}, false
	}

	var user models.User
	if err := c.DB.First(&user, "id = ?", id).Error; err != nil {
		WriteError(w, http.StatusNotFound, "user not found")
		return models.User{}, false
	}
	if user.TenantID != nil {
		WriteError(w, http.StatusNotFound, "user not found")
		return models.User{}, false
	}
	return user, true
}

func (c Construct) userResponse(user models.User) managedUserResponse {
	return managedUserResponse{
		ID:        user.ID,
		TenantID:  user.TenantID,
		Email:     user.Email,
		FullName:  user.FullName,
		Status:    user.Status,
		Roles:     c.roleNamesForUser(user.ID),
		CreatedAt: user.CreatedAt,
		UpdatedAt: user.UpdatedAt,
	}
}

func (c Construct) userResponses(users []models.User) []managedUserResponse {
	responses := make([]managedUserResponse, 0, len(users))
	for _, user := range users {
		responses = append(responses, c.userResponse(user))
	}
	return responses
}

func (c Construct) replaceUserRoles(userID uuid.UUID, tenantID *uuid.UUID, roleNames []string) error {
	roleQuery := c.DB.Model(&models.Role{})
	if tenantID == nil {
		roleQuery = roleQuery.Where("tenant_id IS NULL")
	} else {
		roleQuery = roleQuery.Where("tenant_id = ?", *tenantID)
	}

	var roles []models.Role
	if err := roleQuery.Find(&roles).Error; err != nil {
		return err
	}
	roleIDs := make([]uuid.UUID, 0, len(roles))
	for _, role := range roles {
		roleIDs = append(roleIDs, role.ID)
	}
	if len(roleIDs) > 0 {
		if err := c.DB.Where("user_id = ? AND role_id IN ?", userID, roleIDs).Delete(&models.UserRole{}).Error; err != nil {
			return err
		}
	}

	for _, roleName := range roleNames {
		if err := c.assignRole(userID, tenantID, roleName); err != nil {
			return err
		}
	}
	return nil
}

func (c Construct) tenantExists(tenantID uuid.UUID) bool {
	var count int64
	c.DB.Model(&models.Tenant{}).Where("id = ?", tenantID).Count(&count)
	return count > 0
}

func validatePlatformRoleName(roleName string) error {
	if roleName == "" || len(roleName) > 64 {
		return errors.New("invalid role name")
	}
	for _, r := range roleName {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' {
			continue
		}
		return errors.New("invalid role name")
	}
	return nil
}

func (c Construct) validateTenantRole(tenantID uuid.UUID, roleName string) error {
	return c.validateRoleForScope(&tenantID, roleName)
}

func (c Construct) validateRoleForScope(tenantID *uuid.UUID, roleName string) error {
	if tenantID == nil {
		roleName = strings.TrimSpace(strings.ToLower(roleName))
		if err := validatePlatformRoleName(roleName); err != nil {
			return err
		}
		var count int64
		if err := c.DB.Model(&models.Role{}).Where("tenant_id IS NULL AND name = ?", roleName).Count(&count).Error; err != nil {
			return err
		}
		if count == 0 {
			return errors.New("unknown platform role")
		}
		return nil
	}

	roleName = strings.TrimSpace(strings.ToLower(roleName))
	if roleName == "system_admin" {
		return errors.New("system_admin cannot be assigned to tenant users")
	}
	var cnt int64
	if err := c.DB.Model(&models.Role{}).
		Where("tenant_id = ? AND LOWER(TRIM(name)) = ?", *tenantID, roleName).
		Count(&cnt).Error; err != nil {
		return err
	}
	if cnt > 0 {
		return nil
	}
	return utils.RoleValidator(roleName)
}

func isValidUserStatus(status models.UserStatus) bool {
	return status == models.UserStatusInvited || status == models.UserStatusActive || status == models.UserStatusDisabled
}

func isCurrentUser(r *http.Request, userID uuid.UUID) bool {
	currentUserID := middlewares.GetUserUUID(r)
	return currentUserID != "" && currentUserID == userID.String()
}
