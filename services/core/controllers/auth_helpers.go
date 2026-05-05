package controllers

import (
	"net/http"
	"strings"
	"time"

	"atlas-erp/libs/configs"
	"atlas-erp/services/core/models"
	"atlas-erp/services/core/utils"

	"github.com/google/uuid"
)

const (
	accessTokenCookieName  = "atlas_access_token"
	refreshTokenCookieName = "atlas_refresh_token"
)

func (c Construct) createAuditLog(r *http.Request, user *models.User, action, resource, resourceID, metadata string) {
	var userID *uuid.UUID
	var tenantID *uuid.UUID
	var actorEmail string
	if user != nil {
		userID = &user.ID
		tenantID = user.TenantID
		actorEmail = user.Email
	}

	_ = c.DB.Create(&models.AuditLog{
		TenantID:   tenantID,
		UserID:     userID,
		ActorEmail: actorEmail,
		ActorIP:    clientIP(r),
		UserAgent:  r.UserAgent(),
		Action:     action,
		Resource:   resource,
		ResourceID: resourceID,
		Metadata:   metadata,
	}).Error
}

func (c Construct) createPasswordReset(user models.User, ttl time.Duration) (models.PasswordReset, string, error) {
	token, err := newInviteToken()
	if err != nil {
		return models.PasswordReset{}, "", err
	}

	c.DB.Model(&models.PasswordReset{}).
		Where("user_id = ? AND used_at IS NULL", user.ID).
		Update("used_at", time.Now())

	reset := models.PasswordReset{
		UserID:    user.ID,
		TokenHash: hashToken(token),
		ExpiresAt: time.Now().Add(ttl),
	}

	return reset, token, c.DB.Create(&reset).Error
}

func sendInviteEmail(email, token string) error {
	cfg := configs.Load()
	inviteURL := strings.TrimRight(cfg.AppBaseURL, "/") + "/accept-invite?token=" + token
	return utils.SendInviteEmail(email, inviteURL)
}

func SendInviteEmail(email, token string) error {
	return sendInviteEmail(email, token)
}

func (c Construct) invalidateUserSessions(userID uuid.UUID) {
	c.DB.Model(&models.Session{}).
		Where("user_id = ? AND is_active = ?", userID, true).
		Update("is_active", false)
}

func (c Construct) setAuthCookies(w http.ResponseWriter, token, refreshToken string, cfg configs.Config) {
	if !cfg.AuthUseCookies {
		return
	}

	utils.SetHTTPOnlyCookie(w, utils.CookieOptions{
		Name:     accessTokenCookieName,
		Value:    token,
		Domain:   cfg.CookieDomain,
		Path:     "/",
		MaxAge:   int(cfg.AccessTokenTTL.Seconds()),
		SameSite: http.SameSiteLaxMode,
		Secure:   cfg.CookieSecure,
	})
	utils.SetHTTPOnlyCookie(w, utils.CookieOptions{
		Name:     refreshTokenCookieName,
		Value:    refreshToken,
		Domain:   cfg.CookieDomain,
		Path:     "/",
		MaxAge:   int(cfg.RefreshTokenTTL.Seconds()),
		SameSite: http.SameSiteLaxMode,
		Secure:   cfg.CookieSecure,
	})
}

func clearAuthCookies(w http.ResponseWriter, cfg configs.Config) {
	if !cfg.AuthUseCookies {
		return
	}
	utils.ClearHTTPOnlyCookie(w, accessTokenCookieName, cfg.CookieDomain, cfg.CookieSecure)
	utils.ClearHTTPOnlyCookie(w, refreshTokenCookieName, cfg.CookieDomain, cfg.CookieSecure)
}

func refreshTokenFromRequest(r *http.Request) string {
	var req struct {
		RefreshToken string `json:"refresh_token"`
	}
	_ = utils.DecodeJSON(r, &req)
	if strings.TrimSpace(req.RefreshToken) != "" {
		return strings.TrimSpace(req.RefreshToken)
	}

	cookie, err := r.Cookie(refreshTokenCookieName)
	if err == nil {
		return cookie.Value
	}
	return ""
}

func clientIP(r *http.Request) string {
	if value := r.Header.Get("X-Forwarded-For"); value != "" {
		return strings.TrimSpace(strings.Split(value, ",")[0])
	}
	if value := r.Header.Get("X-Real-IP"); value != "" {
		return value
	}
	return r.RemoteAddr
}
