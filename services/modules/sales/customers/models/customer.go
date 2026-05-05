package models

import (
	"atlas-erp/libs/database"

	"github.com/google/uuid"
)

type CustomerStatus string

const (
	CustomerStatusActive   CustomerStatus = "Active"
	CustomerStatusInactive CustomerStatus = "Inactive"
)

type Customer struct {
	database.Base
	TenantID    uuid.UUID      `gorm:"type:uuid;index;not null" json:"tenant_id"`
	OwnerID     uuid.UUID      `gorm:"type:uuid;index;not null" json:"owner_id"`
	Name        string         `gorm:"not null" json:"name"`
	Email       string         `json:"email"`
	Phone       string         `json:"phone"`
	Company     string         `json:"company"`
	Status      CustomerStatus `gorm:"type:varchar(32);default:'Active'" json:"status"`
	TotalOrders int            `gorm:"default:0" json:"total_orders"`
	TotalSpent  float64        `gorm:"default:0" json:"total_spent"`
}
