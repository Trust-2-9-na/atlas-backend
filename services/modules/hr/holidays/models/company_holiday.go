package models

import (
	"time"

	"atlas-erp/libs/database"

	"github.com/google/uuid"
)

// CompanyHoliday is a tenant-scoped calendar holiday (company-wide observance).
type CompanyHoliday struct {
	database.Base
	TenantID    uuid.UUID `gorm:"type:uuid;not null;index" json:"tenant_id"`
	Name        string    `gorm:"size:200;not null" json:"name"`
	HolidayDate time.Time `gorm:"type:date;not null;index" json:"holiday_date"`
	HolidayType string    `gorm:"size:50" json:"holiday_type"`
	Description string    `json:"description"`
	IsHalfDay   bool      `gorm:"default:false;not null" json:"is_half_day"`
}

func (CompanyHoliday) TableName() string {
	return "company_holidays"
}
