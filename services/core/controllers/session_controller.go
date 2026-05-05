package controllers

import (
	"net/http"

	"atlas-erp/libs/configs"
	"atlas-erp/services/core/middlewares"
	"atlas-erp/services/core/models"
	"atlas-erp/services/core/utils"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
)

type sessionResponse struct {
	ID               uuid.UUID `json:"id"`
	UserAgent        string    `json:"user_agent"`
	IPAddress        string    `json:"ip_address"`
	IsActive         bool      `json:"is_active"`
	IsCurrent        bool      `json:"is_current"`
	ExpiresAt        string    `json:"expires_at"`
	RefreshExpiresAt string    `json:"refresh_expires_at"`
	CreatedAt        string    `json:"created_at"`
}

func (c Construct) ListSessions(w http.ResponseWriter, r *http.Request) {
	userID, ok := authenticatedUserID(w, r)
	if !ok {
		return
	}
	currentSessionID := middlewares.GetSessionUUID(r)

	var sessions []models.Session
	if err := c.DB.Where("user_id = ? AND is_active = ?", userID, true).
		Order("created_at DESC").
		Find(&sessions).Error; err != nil {
		utils.InternalError(w, "failed to list sessions")
		return
	}

	rows := make([]sessionResponse, 0, len(sessions))
	for _, session := range sessions {
		rows = append(rows, serializeSession(session, session.ID.String() == currentSessionID))
	}

	utils.WriteSuccess(w, http.StatusOK, "sessions retrieved", rows)
}

func (c Construct) RevokeSession(w http.ResponseWriter, r *http.Request) {
	userID, ok := authenticatedUserID(w, r)
	if !ok {
		return
	}

	sessionID, err := uuid.Parse(mux.Vars(r)["id"])
	if err != nil {
		utils.BadRequest(w, "invalid session id", nil)
		return
	}

	var session models.Session
	if err := c.DB.Where("id = ? AND user_id = ? AND is_active = ?", sessionID, userID, true).First(&session).Error; err != nil {
		utils.NotFound(w, "session not found")
		return
	}

	if err := c.DB.Model(&session).Update("is_active", false).Error; err != nil {
		utils.InternalError(w, "failed to revoke session")
		return
	}

	if session.ID.String() == middlewares.GetSessionUUID(r) {
		clearAuthCookies(w, configs.Load())
	}

	c.createAuditLog(r, c.userForAudit(userID), "auth.session_revoked", "session", session.ID.String(), "")
	utils.WriteSuccess(w, http.StatusOK, "session revoked", nil)
}

func (c Construct) LogoutAll(w http.ResponseWriter, r *http.Request) {
	userID, ok := authenticatedUserID(w, r)
	if !ok {
		return
	}

	if err := c.DB.Model(&models.Session{}).
		Where("user_id = ? AND is_active = ?", userID, true).
		Update("is_active", false).Error; err != nil {
		utils.InternalError(w, "failed to logout all sessions")
		return
	}

	clearAuthCookies(w, configs.Load())
	c.createAuditLog(r, c.userForAudit(userID), "auth.logout_all", "session", "", "")
	utils.WriteSuccess(w, http.StatusOK, "all sessions logged out", nil)
}

func (c Construct) userForAudit(userID uuid.UUID) *models.User {
	var user models.User
	if err := c.DB.First(&user, "id = ?", userID).Error; err != nil {
		return nil
	}
	return &user
}

func authenticatedUserID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	userID, err := uuid.Parse(middlewares.GetUserUUID(r))
	if err != nil {
		utils.Unauthorized(w, "unauthorized")
		return uuid.Nil, false
	}
	return userID, true
}

func serializeSession(session models.Session, current bool) sessionResponse {
	return sessionResponse{
		ID:               session.ID,
		UserAgent:        session.UserAgent,
		IPAddress:        session.IPAddress,
		IsActive:         session.IsActive,
		IsCurrent:        current,
		ExpiresAt:        session.ExpiresAt.Format(timeFormatRFC3339),
		RefreshExpiresAt: session.RefreshExpiresAt.Format(timeFormatRFC3339),
		CreatedAt:        session.CreatedAt.Format(timeFormatRFC3339),
	}
}

const timeFormatRFC3339 = "2006-01-02T15:04:05Z07:00"
