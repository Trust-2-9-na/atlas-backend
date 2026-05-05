package notifications

import (
	"net/http"
	"time"

	"atlas-erp/services/core/middlewares"
	"atlas-erp/services/core/models"
	"atlas-erp/services/core/utils"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
	"gorm.io/gorm"
)

type Controller struct {
	DB *gorm.DB
}

type sendNotificationRequest struct {
	UserID uuid.UUID `json:"user_id"`
	Type   string    `json:"type"`
	Title  string    `json:"title"`
	Body   string    `json:"body"`
}

func NewController(db *gorm.DB) *Controller {
	return &Controller{DB: db}
}

func (c *Controller) GetUserNotifications(w http.ResponseWriter, r *http.Request) {
	tenantID := middlewares.GetTenantID(r)
	userID, ok := userIDFromRequest(w, r)
	if !ok {
		return
	}

	limit, offset := parsePagination(r)
	query := c.DB.Model(&models.Notification{}).Where("user_id = ?", userID)
	if tenantID != uuid.Nil {
		query = query.Where("tenant_id = ?", tenantID)
	}
	if read := r.URL.Query().Get("read"); read == "true" {
		query = query.Where("read_at IS NOT NULL")
	} else if read == "false" {
		query = query.Where("read_at IS NULL")
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		utils.InternalError(w, "failed to count notifications")
		return
	}

	var notifications []models.Notification
	if err := query.Order("created_at DESC").Limit(limit).Offset(offset).Find(&notifications).Error; err != nil {
		utils.InternalError(w, "failed to retrieve notifications")
		return
	}

	writeList(w, "notifications retrieved", notifications, total, len(notifications))
}

func (c *Controller) MarkNotificationAsRead(w http.ResponseWriter, r *http.Request) {
	tenantID := middlewares.GetTenantID(r)
	userID, ok := userIDFromRequest(w, r)
	if !ok {
		return
	}

	notificationID, err := uuid.Parse(mux.Vars(r)["id"])
	if err != nil {
		utils.BadRequest(w, "invalid notification id", nil)
		return
	}

	query := c.DB.Model(&models.Notification{}).Where("id = ? AND user_id = ?", notificationID, userID)
	if tenantID != uuid.Nil {
		query = query.Where("tenant_id = ?", tenantID)
	}

	now := time.Now()
	if err := query.Update("read_at", &now).Error; err != nil {
		utils.InternalError(w, "failed to mark notification as read")
		return
	}

	utils.WriteSuccess(w, http.StatusOK, "notification marked as read", nil)
}

func (c *Controller) MarkAllNotificationsAsRead(w http.ResponseWriter, r *http.Request) {
	tenantID := middlewares.GetTenantID(r)
	userID, ok := userIDFromRequest(w, r)
	if !ok {
		return
	}

	query := c.DB.Model(&models.Notification{}).Where("user_id = ? AND read_at IS NULL", userID)
	if tenantID != uuid.Nil {
		query = query.Where("tenant_id = ?", tenantID)
	}

	now := time.Now()
	if err := query.Update("read_at", &now).Error; err != nil {
		utils.InternalError(w, "failed to mark notifications as read")
		return
	}

	utils.WriteSuccess(w, http.StatusOK, "all notifications marked as read", nil)
}

func (c *Controller) SendUserNotification(w http.ResponseWriter, r *http.Request) {
	tenantID := middlewares.GetTenantID(r)
	if tenantID == uuid.Nil {
		utils.BadRequest(w, "tenant context missing", nil)
		return
	}

	var req sendNotificationRequest
	if err := utils.DecodeJSON(r, &req); err != nil {
		utils.BadRequest(w, "invalid request body", nil)
		return
	}
	if req.UserID == uuid.Nil || req.Title == "" {
		utils.BadRequest(w, "user_id and title are required", nil)
		return
	}

	notification := models.Notification{
		TenantID: tenantID,
		UserID:   req.UserID,
		Type:     req.Type,
		Title:    req.Title,
		Body:     req.Body,
	}
	if err := c.DB.Create(&notification).Error; err != nil {
		utils.InternalError(w, "failed to create notification")
		return
	}

	utils.WriteSuccess(w, http.StatusCreated, "notification sent", notification)
}

func (c *Controller) SendTenantNotification(w http.ResponseWriter, r *http.Request) {
	tenantID := middlewares.GetTenantID(r)
	if tenantID == uuid.Nil {
		utils.BadRequest(w, "tenant context missing", nil)
		return
	}

	var req sendNotificationRequest
	if err := utils.DecodeJSON(r, &req); err != nil {
		utils.BadRequest(w, "invalid request body", nil)
		return
	}
	if req.Title == "" {
		utils.BadRequest(w, "title is required", nil)
		return
	}

	var users []models.User
	if err := c.DB.Where("tenant_id = ? AND status = ?", tenantID, models.UserStatusActive).Find(&users).Error; err != nil {
		utils.InternalError(w, "failed to load tenant users")
		return
	}

	notifications := make([]models.Notification, 0, len(users))
	for _, user := range users {
		notifications = append(notifications, models.Notification{
			TenantID: tenantID,
			UserID:   user.ID,
			Type:     req.Type,
			Title:    req.Title,
			Body:     req.Body,
		})
	}

	if len(notifications) > 0 {
		if err := c.DB.Create(&notifications).Error; err != nil {
			utils.InternalError(w, "failed to create notifications")
			return
		}
	}

	utils.WriteSuccess(w, http.StatusCreated, "tenant notification sent", map[string]int{"count": len(notifications)})
}

func userIDFromRequest(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	if value := r.URL.Query().Get("user_uuid"); value != "" {
		parsed, err := uuid.Parse(value)
		if err != nil {
			utils.BadRequest(w, "invalid user_uuid", nil)
			return uuid.Nil, false
		}
		return parsed, true
	}

	parsed, err := uuid.Parse(middlewares.GetUserUUID(r))
	if err != nil {
		utils.Unauthorized(w, "unauthorized")
		return uuid.Nil, false
	}
	return parsed, true
}
