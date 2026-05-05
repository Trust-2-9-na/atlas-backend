package utils

import (
	"atlas-erp/services/core/models"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type NotificationPayload struct {
	TenantID uuid.UUID
	UserID   uuid.UUID
	Type     string
	Title    string
	Body     string
}

func CreateNotification(db *gorm.DB, payload NotificationPayload) (*models.Notification, error) {
	notification := models.Notification{
		TenantID: payload.TenantID,
		UserID:   payload.UserID,
		Type:     payload.Type,
		Title:    payload.Title,
		Body:     payload.Body,
	}

	if err := db.Create(&notification).Error; err != nil {
		return nil, err
	}

	return &notification, nil
}

func NotifyUsers(db *gorm.DB, tenantID uuid.UUID, userIDs []uuid.UUID, title, body string) error {
	for _, userID := range userIDs {
		if _, err := CreateNotification(db, NotificationPayload{
			TenantID: tenantID,
			UserID:   userID,
			Type:     "internal",
			Title:    title,
			Body:     body,
		}); err != nil {
			return err
		}
	}

	return nil
}
