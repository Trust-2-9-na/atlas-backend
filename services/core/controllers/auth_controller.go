package controllers

import (
	"net/http"
	"strings"
	"time"

	"github.com/gorilla/mux"

	"atlas-erp/libs/auth"
	"atlas-erp/libs/configs"
	"atlas-erp/services/core/middlewares"
	"atlas-erp/services/core/models"
	"atlas-erp/services/core/utils"

	"github.com/google/uuid"
)

type authRequest struct {
	Email      string `json:"email"`
	Password   string `json:"password"`
	TenantSlug string `json:"tenant_slug"`
}

type acceptInviteRequest struct {
	Token    string `json:"token"`
	Password string `json:"password"`
	FullName string `json:"full_name"`
}

type forgotPasswordRequest struct {
	Email string `json:"email"`
}

type resetPasswordRequest struct {
	Token    string `json:"token"`
	Password string `json:"password"`
}

type changePasswordRequest struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

type authResponse struct {
	Token        string              `json:"token"`
	RefreshToken string              `json:"refresh_token,omitempty"`
	User         authUserResponse    `json:"user"`
	Tenant       *authTenantResponse `json:"tenant,omitempty"`
	Roles        []authRoleResponse  `json:"roles"`
	Session      authSessionResponse `json:"session"`
	FirstLogin   bool                `json:"first_time_login"`
}

type authUserResponse struct {
	ID                 uuid.UUID         `json:"user_id"`
	Status             models.UserStatus `json:"status"`
	TenantID           *uuid.UUID        `json:"tenant_id,omitempty"`
	Email              string            `json:"email,omitempty"`
	FullName           string            `json:"full_name,omitempty"`
	MustChangePassword bool              `json:"must_change_password"`
}

type authTenantResponse struct {
	ID            uuid.UUID           `json:"tenant_id"`
	Name          string              `json:"name"`
	Slug          string              `json:"slug"`
	LogoURL       string              `json:"logo_url"`
	BrandSubtitle string              `json:"brand_subtitle"`
	Status        models.TenantStatus `json:"status"`
}

type authRoleResponse struct {
	ID   uuid.UUID `json:"role_id"`
	Name string    `json:"name"`
}

type authSessionResponse struct {
	ID               uuid.UUID `json:"session_id"`
	ExpiresAt        string    `json:"expires_at"`
	RefreshExpiresAt string    `json:"refresh_expires_at"`
	IPAddress        string    `json:"ip_address"`
	UserAgent        string    `json:"user_agent"`
}

// tenantLoginBrandingResponse is returned unauthenticated for tenant login screens (logo + name).
type tenantLoginBrandingResponse struct {
	Name          string `json:"name"`
	Slug          string `json:"slug"`
	LogoURL       string `json:"logo_url"`
	BrandSubtitle string `json:"brand_subtitle"`
}

type logoutResponse struct {
	Message         string             `json:"message"`
	SessionID       string             `json:"session_id"`
	DurationSeconds int64              `json:"duration_seconds"`
	DurationHuman   string             `json:"duration_human"`
	User            logoutUserResponse `json:"user"`
	LoggedOutAt     string             `json:"logged_out_at"`
}

type logoutUserResponse struct {
	ID       uuid.UUID         `json:"user_id"`
	Email    string            `json:"email"`
	FullName string            `json:"full_name"`
	Status   models.UserStatus `json:"status"`
	TenantID *uuid.UUID        `json:"tenant_id,omitempty"`
}

func (c Construct) Signup(w http.ResponseWriter, r *http.Request) {
	WriteError(w, http.StatusGone, "public signup is disabled; accounts must be created by invitation")
}

func (c Construct) AcceptInvite(w http.ResponseWriter, r *http.Request) {
	var req acceptInviteRequest
	if !DecodeJSON(r, &req) {
		WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if strings.TrimSpace(req.Token) == "" || req.Password == "" {
		WriteError(w, http.StatusBadRequest, "token and password are required")
		return
	}
	if fields := utils.ValidatePassword(req.Password); len(fields) > 0 {
		utils.BadRequest(w, "password validation failed", fields)
		return
	}

	var invite models.UserInvite
	if err := c.DB.Where("token_hash = ? AND accepted_at IS NULL", hashToken(req.Token)).First(&invite).Error; err != nil {
		WriteError(w, http.StatusBadRequest, "invalid or expired invite")
		return
	}

	if time.Now().After(invite.ExpiresAt) {
		WriteError(w, http.StatusBadRequest, "invite has expired")
		return
	}

	var user models.User
	if err := c.DB.First(&user, "id = ?", invite.UserID).Error; err != nil {
		WriteError(w, http.StatusBadRequest, "invite user not found")
		return
	}

	passwordHash, err := utils.HashPassword(req.Password)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to secure password")
		return
	}

	fullName := strings.TrimSpace(req.FullName)
	if fullName == "" {
		fullName = user.FullName
	}

	if err := c.DB.Model(&user).Updates(map[string]any{
		"password_hash":         passwordHash,
		"full_name":             fullName,
		"status":                models.UserStatusActive,
		"must_change_password": false,
	}).Error; err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to activate user")
		return
	}
	user.PasswordHash = passwordHash
	user.FullName = fullName
	user.Status = models.UserStatusActive
	user.MustChangePassword = false

	now := time.Now()
	c.DB.Model(&invite).Update("accepted_at", now)

	var tenant models.Tenant
	if err := c.DB.First(&tenant, "id = ?", invite.TenantID).Error; err != nil {
		WriteError(w, http.StatusInternalServerError, "tenant not found")
		return
	}

	c.createAuditLog(r, &user, "auth.invite_accepted", "user", user.ID.String(), "")
	c.writeAuthResponse(w, r, http.StatusOK, user, &tenant, c.rolesForUser(user.ID))
}

func (c Construct) Login(w http.ResponseWriter, r *http.Request) {
	var req authRequest
	if !DecodeJSON(r, &req) {
		WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	req.Email = strings.TrimSpace(strings.ToLower(req.Email))
	if !utils.IsValidEmail(req.Email) || req.Password == "" {
		WriteError(w, http.StatusBadRequest, "email and password are required")
		return
	}

	var user models.User
	query := c.DB.Where("email = ?", req.Email)
	if req.TenantSlug != "" {
		var tenant models.Tenant
		slug := strings.TrimSpace(req.TenantSlug)
		if err := c.DB.Where("LOWER(slug) = ?", strings.ToLower(slug)).First(&tenant).Error; err != nil {
			c.createAuditLog(r, nil, "auth.login_failed", "user", "", `{"reason":"tenant_not_found"}`)
			WriteError(w, http.StatusUnauthorized, "invalid credentials")
			return
		}
		query = query.Where("tenant_id = ?", tenant.ID)
	}

	if err := query.First(&user).Error; err != nil {
		c.createAuditLog(r, nil, "auth.login_failed", "user", "", `{"reason":"user_not_found"}`)
		WriteError(w, http.StatusUnauthorized, "invalid credentials")
		return
	}

	if user.Status != models.UserStatusActive {
		c.createAuditLog(r, &user, "auth.login_failed", "user", user.ID.String(), `{"reason":"inactive_user"}`)
		WriteError(w, http.StatusForbidden, "user is not active")
		return
	}

	if user.PasswordHash == "" || utils.CheckPassword(req.Password, user.PasswordHash) != nil {
		c.createAuditLog(r, &user, "auth.login_failed", "user", user.ID.String(), `{"reason":"invalid_password"}`)
		WriteError(w, http.StatusUnauthorized, "invalid credentials")
		return
	}

	var tenant *models.Tenant
	if user.TenantID != nil {
		var row models.Tenant
		if err := c.DB.First(&row, "id = ?", *user.TenantID).Error; err == nil {
			tenant = &row
		}
	}

	roles := c.rolesForUser(user.ID)
	c.createAuditLog(r, &user, "auth.login", "session", "", "")
	c.writeAuthResponse(w, r, http.StatusOK, user, tenant, roles)
}

func (c Construct) TenantLoginBrandingBySlug(w http.ResponseWriter, r *http.Request) {
	slugInput := strings.TrimSpace(mux.Vars(r)["slug"])
	if slugInput == "" {
		WriteError(w, http.StatusBadRequest, "workspace slug is required")
		return
	}

	var tenant models.Tenant
	if err := c.DB.Where("LOWER(slug) = ?", strings.ToLower(slugInput)).First(&tenant).Error; err != nil {
		WriteError(w, http.StatusNotFound, "workspace not found")
		return
	}
	if tenant.Status != models.TenantStatusActive {
		WriteError(w, http.StatusForbidden, "workspace is not active")
		return
	}

	WriteJSON(w, http.StatusOK, tenantLoginBrandingResponse{
		Name:          tenant.Name,
		Slug:          tenant.Slug,
		LogoURL:       tenant.LogoURL,
		BrandSubtitle: tenant.BrandSubtitle,
	})
}

func (c Construct) TenantLoginBrandingByHost(w http.ResponseWriter, r *http.Request) {
	host := r.Host
	if idx := strings.Index(host, ":"); idx != -1 {
		host = host[:idx]
	}
	host = strings.TrimSpace(strings.ToLower(host))
	if host == "" || host == "localhost" || host == "127.0.0.1" {
		WriteError(w, http.StatusBadRequest, "open your workspace URL or use /auth/<slug> on localhost")
		return
	}

	var tenant models.Tenant
	if err := c.DB.Where("custom_domain = ? AND domain_verified = ?", host, true).First(&tenant).Error; err != nil {
		WriteError(w, http.StatusNotFound, "no workspace is linked to this domain")
		return
	}
	if tenant.Status != models.TenantStatusActive {
		WriteError(w, http.StatusForbidden, "workspace is not active")
		return
	}

	WriteJSON(w, http.StatusOK, tenantLoginBrandingResponse{
		Name:          tenant.Name,
		Slug:          tenant.Slug,
		LogoURL:       tenant.LogoURL,
		BrandSubtitle: tenant.BrandSubtitle,
	})
}

func (c Construct) Me(w http.ResponseWriter, r *http.Request) {
	claims := middlewares.GetUserClaims(r)
	if claims == nil {
		WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	WriteJSON(w, http.StatusOK, claims)
}

func (c Construct) Logout(w http.ResponseWriter, r *http.Request) {
	sessionID := middlewares.GetSessionUUID(r)
	if sessionID == "" {
		WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var session models.Session
	if err := c.DB.First(&session, "id = ?", sessionID).Error; err != nil {
		WriteError(w, http.StatusUnauthorized, "session not found")
		return
	}
	c.DB.Model(&session).Update("is_active", false)
	cfg := configs.Load()
	clearAuthCookies(w, cfg)
	var user models.User
	if userID, err := uuid.Parse(middlewares.GetUserUUID(r)); err == nil {
		if err := c.DB.First(&user, "id = ?", userID).Error; err == nil {
			c.createAuditLog(r, &user, "auth.logout", "session", sessionID, "")
		}
	}
	duration := time.Since(session.CreatedAt)
	utils.WriteSuccess(w, http.StatusOK, "logged out", logoutResponse{
		Message:         "logged out successfully",
		SessionID:       sessionID,
		DurationSeconds: int64(duration.Seconds()),
		DurationHuman:   duration.Round(time.Second).String(),
		User:            serializeLogoutUser(user),
		LoggedOutAt:     time.Now().UTC().Format(time.RFC3339),
	})
}

func (c Construct) Refresh(w http.ResponseWriter, r *http.Request) {
	refreshToken := refreshTokenFromRequest(r)
	if refreshToken == "" {
		WriteError(w, http.StatusUnauthorized, "refresh token is required")
		return
	}

	var session models.Session
	if err := c.DB.Where("refresh_token_hash = ? AND is_active = ?", hashToken(refreshToken), true).First(&session).Error; err != nil {
		WriteError(w, http.StatusUnauthorized, "invalid refresh token")
		return
	}
	if time.Now().After(session.RefreshExpiresAt) {
		WriteError(w, http.StatusUnauthorized, "refresh token has expired")
		return
	}

	var user models.User
	if err := c.DB.First(&user, "id = ?", session.UserID).Error; err != nil || user.Status != models.UserStatusActive {
		WriteError(w, http.StatusUnauthorized, "invalid refresh token")
		return
	}

	var tenant *models.Tenant
	if user.TenantID != nil {
		var row models.Tenant
		if err := c.DB.First(&row, "id = ?", *user.TenantID).Error; err == nil {
			tenant = &row
		}
	}

	c.DB.Model(&session).Update("is_active", false)
	c.writeAuthResponse(w, r, http.StatusOK, user, tenant, c.rolesForUser(user.ID))
}

func (c Construct) ForgotPassword(w http.ResponseWriter, r *http.Request) {
	cfg := configs.Load()
	var req forgotPasswordRequest
	if !DecodeJSON(r, &req) {
		WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	email := utils.NormalizeEmail(req.Email)
	var user models.User
	if err := c.DB.Where("email = ?", email).First(&user).Error; err == nil && user.Status == models.UserStatusActive {
		reset, token, err := c.createPasswordReset(user, cfg.PasswordResetTTL)
		if err == nil {
			resetURL := strings.TrimRight(cfg.AppBaseURL, "/") + "/reset-password?token=" + token
			if emailErr := utils.NewEmailService().Send(utils.EmailMessage{
				To:       []string{user.Email},
				Subject:  "Reset your Atlas ERP password",
				HTMLBody: mustRenderPasswordResetEmail(resetURL),
				TextBody: "Reset your Atlas ERP password: " + resetURL,
			}); emailErr != nil {
				utils.WriteSuccess(w, http.StatusOK, "password reset created", map[string]any{"reset_id": reset.ID, "token": token, "email_error": emailErr.Error()})
				return
			}
			c.createAuditLog(r, &user, "auth.password_reset_requested", "user", user.ID.String(), "")
		}
	}

	utils.WriteSuccess(w, http.StatusOK, "if the email exists, a reset link has been sent", nil)
}

func (c Construct) ResetPassword(w http.ResponseWriter, r *http.Request) {
	var req resetPasswordRequest
	if !DecodeJSON(r, &req) {
		WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Token == "" {
		WriteError(w, http.StatusBadRequest, "token is required")
		return
	}
	if fields := utils.ValidatePassword(req.Password); len(fields) > 0 {
		utils.BadRequest(w, "password validation failed", fields)
		return
	}

	var reset models.PasswordReset
	if err := c.DB.Where("token_hash = ? AND used_at IS NULL", hashToken(req.Token)).First(&reset).Error; err != nil {
		WriteError(w, http.StatusBadRequest, "invalid or expired reset token")
		return
	}
	if time.Now().After(reset.ExpiresAt) {
		WriteError(w, http.StatusBadRequest, "reset token has expired")
		return
	}

	var user models.User
	if err := c.DB.First(&user, "id = ?", reset.UserID).Error; err != nil {
		WriteError(w, http.StatusBadRequest, "reset user not found")
		return
	}

	passwordHash, err := utils.HashPassword(req.Password)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to secure password")
		return
	}

	now := time.Now()
	if err := c.DB.Model(&user).Updates(map[string]any{
		"password_hash":         passwordHash,
		"must_change_password": false,
	}).Error; err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to reset password")
		return
	}
	c.DB.Model(&reset).Update("used_at", &now)
	c.invalidateUserSessions(user.ID)
	c.createAuditLog(r, &user, "auth.password_reset_completed", "user", user.ID.String(), "")
	utils.WriteSuccess(w, http.StatusOK, "password reset successfully", nil)
}

func (c Construct) ChangePassword(w http.ResponseWriter, r *http.Request) {
	var req changePasswordRequest
	if !DecodeJSON(r, &req) {
		WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if strings.TrimSpace(req.CurrentPassword) == "" || req.NewPassword == "" {
		WriteError(w, http.StatusBadRequest, "current_password and new_password are required")
		return
	}
	if fields := utils.ValidatePassword(req.NewPassword); len(fields) > 0 {
		utils.BadRequest(w, "password validation failed", fields)
		return
	}

	userIDStr := middlewares.GetUserUUID(r)
	userID, err := uuid.Parse(userIDStr)
	if err != nil || userIDStr == "" {
		WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var user models.User
	if err := c.DB.First(&user, "id = ?", userID).Error; err != nil {
		WriteError(w, http.StatusUnauthorized, "user not found")
		return
	}
	if user.Status != models.UserStatusActive {
		WriteError(w, http.StatusForbidden, "user is not active")
		return
	}
	if user.PasswordHash == "" || utils.CheckPassword(req.CurrentPassword, user.PasswordHash) != nil {
		c.createAuditLog(r, &user, "auth.change_password_failed", "user", user.ID.String(), `{"reason":"bad_current_password"}`)
		WriteError(w, http.StatusUnauthorized, "current password is incorrect")
		return
	}
	if utils.CheckPassword(req.NewPassword, user.PasswordHash) == nil {
		WriteError(w, http.StatusBadRequest, "new password must differ from the current password")
		return
	}

	passwordHash, err := utils.HashPassword(req.NewPassword)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to secure password")
		return
	}
	if err := c.DB.Model(&user).Updates(map[string]any{
		"password_hash":         passwordHash,
		"must_change_password": false,
	}).Error; err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to update password")
		return
	}
	user.PasswordHash = passwordHash
	user.MustChangePassword = false

	c.invalidateUserSessions(user.ID)
	c.createAuditLog(r, &user, "auth.password_changed", "user", user.ID.String(), "")

	var tenant *models.Tenant
	if user.TenantID != nil {
		var row models.Tenant
		if err := c.DB.First(&row, "id = ?", *user.TenantID).Error; err == nil {
			tenant = &row
		}
	}
	c.writeAuthResponse(w, r, http.StatusOK, user, tenant, c.rolesForUser(user.ID))
}

func (c Construct) writeAuthResponse(w http.ResponseWriter, r *http.Request, status int, user models.User, tenant *models.Tenant, roles []models.Role) {
	cfg := configs.Load()
	refreshToken, err := newInviteToken()
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to create refresh token")
		return
	}

	session := models.Session{
		UserID:           user.ID,
		RefreshTokenHash: hashToken(refreshToken),
		UserAgent:        r.UserAgent(),
		IPAddress:        clientIP(r),
		IsActive:         true,
		ExpiresAt:        time.Now().Add(cfg.AccessTokenTTL),
		RefreshExpiresAt: time.Now().Add(cfg.RefreshTokenTTL),
	}
	if err := c.DB.Create(&session).Error; err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to create session")
		return
	}

	roleNames := make([]string, 0, len(roles))
	for _, role := range roles {
		roleNames = append(roleNames, role.Name)
	}

	var tenantMods *[]string
	var tenantSubs *map[string][]string
	if user.TenantID != nil {
		mods, subMap, err := entitlementSlicesForJWT(c.DB, *user.TenantID)
		if err != nil {
			WriteError(w, http.StatusInternalServerError, "failed to load tenant modules")
			return
		}
		modsCopy := mods
		subCopy := subMap
		tenantMods = &modsCopy
		tenantSubs = &subCopy
	}

	token, err := auth.GenerateToken(user.ID.String(), session.ID.String(), user.Email, user.FullName, user.TenantID, roleNames, user.MustChangePassword, cfg.AccessTokenTTL, tenantMods, tenantSubs, c.effectivePermissionsJWTValue(roles))
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to create token")
		return
	}

	c.setAuthCookies(w, token, refreshToken, cfg)
	firstLogin := c.isFirstLogin(user.ID, session.ID)
	WriteJSON(w, status, authResponse{
		Token:        token,
		RefreshToken: refreshToken,
		User:         serializeAuthUser(user),
		Tenant:       serializeAuthTenant(tenant),
		Roles:        serializeAuthRoles(roles),
		Session:      serializeAuthSession(session),
		FirstLogin:   firstLogin,
	})
}

func (c Construct) rolesForUser(userID uuid.UUID) []models.Role {
	var roles []models.Role
	if err := c.DB.Joins("JOIN user_roles ON user_roles.role_id = roles.id").
		Where("user_roles.user_id = ?", userID).
		Find(&roles).Error; err != nil {
		return nil
	}
	return roles
}

func (c Construct) effectivePermissionsJWTValue(roles []models.Role) *[]string {
	raw := make([][]byte, 0, len(roles))
	for _, r := range roles {
		raw = append(raw, []byte(r.Permissions))
	}
	out := auth.MergeEffectivePermissionsJSON(raw)
	if len(out) == 0 {
		return nil
	}
	return &out
}

func (c Construct) roleNamesForUser(userID uuid.UUID) []string {
	roles := c.rolesForUser(userID)
	names := make([]string, 0, len(roles))
	for _, role := range roles {
		names = append(names, role.Name)
	}
	return names
}

func (c Construct) isFirstLogin(userID, currentSessionID uuid.UUID) bool {
	var count int64
	c.DB.Model(&models.Session{}).
		Where("user_id = ? AND id <> ?", userID, currentSessionID).
		Count(&count)
	return count == 0
}

func serializeAuthUser(user models.User) authUserResponse {
	return authUserResponse{
		ID:                 user.ID,
		Status:             user.Status,
		TenantID:           user.TenantID,
		Email:              user.Email,
		FullName:           user.FullName,
		MustChangePassword: user.MustChangePassword,
	}
}

func serializeLogoutUser(user models.User) logoutUserResponse {
	return logoutUserResponse{
		ID:       user.ID,
		Email:    user.Email,
		FullName: user.FullName,
		Status:   user.Status,
		TenantID: user.TenantID,
	}
}

func serializeAuthTenant(tenant *models.Tenant) *authTenantResponse {
	if tenant == nil {
		return nil
	}
	return &authTenantResponse{
		ID:            tenant.ID,
		Name:          tenant.Name,
		Slug:          tenant.Slug,
		LogoURL:       tenant.LogoURL,
		BrandSubtitle: tenant.BrandSubtitle,
		Status:        tenant.Status,
	}
}

func serializeAuthRoles(roles []models.Role) []authRoleResponse {
	rows := make([]authRoleResponse, 0, len(roles))
	for _, role := range roles {
		rows = append(rows, authRoleResponse{
			ID:   role.ID,
			Name: role.Name,
		})
	}
	return rows
}

func serializeAuthSession(session models.Session) authSessionResponse {
	return authSessionResponse{
		ID:               session.ID,
		ExpiresAt:        session.ExpiresAt.Format(time.RFC3339),
		RefreshExpiresAt: session.RefreshExpiresAt.Format(time.RFC3339),
		IPAddress:        session.IPAddress,
		UserAgent:        session.UserAgent,
	}
}

func mustRenderPasswordResetEmail(resetURL string) string {
	html, err := utils.RenderEmailTemplate(utils.EmailTemplateData{
		AppName:    "Atlas ERP",
		Title:      "Reset your password",
		Body:       "We received a request to reset your Atlas ERP password. Use the button below to choose a new password.",
		ActionURL:  resetURL,
		ActionText: "Reset password",
	})
	if err != nil {
		return "Reset your Atlas ERP password: " + resetURL
	}
	return html
}

func slugify(value string) string {
	value = strings.TrimSpace(strings.ToLower(value))
	var builder strings.Builder
	previousDash := false

	for _, char := range value {
		if (char >= 'a' && char <= 'z') || (char >= '0' && char <= '9') {
			builder.WriteRune(char)
			previousDash = false
			continue
		}
		if !previousDash {
			builder.WriteRune('-')
			previousDash = true
		}
	}

	return strings.Trim(builder.String(), "-")
}
