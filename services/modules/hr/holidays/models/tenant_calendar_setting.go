package models

import (
	"atlas-erp/libs/database"

	"github.com/google/uuid"
	"gorm.io/datatypes"
)

// TenantCalendarSetting stores tenant-level calendar defaults (weekend days for UI and leave context).
// WeekendDays is JSON array of weekday numbers matching Go time.Weekday: Sunday=0 … Saturday=6.
type TenantCalendarSetting struct {
	database.Base
	TenantID    uuid.UUID      `gorm:"type:uuid;not null;uniqueIndex" json:"tenant_id"`
	WeekendDays datatypes.JSON `gorm:"type:jsonb" json:"weekend_days"`
}

func (TenantCalendarSetting) TableName() string {
	return "tenant_calendar_settings"
}
