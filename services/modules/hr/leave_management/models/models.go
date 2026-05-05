package models

import (
	"time"

	"atlas-erp/libs/database"

	"github.com/google/uuid"
)

type LeaveRequestStatus string

const (
	LeaveRequestStatusPending   LeaveRequestStatus = "Pending"
	LeaveRequestStatusApproved  LeaveRequestStatus = "Approved"
	LeaveRequestStatusRejected  LeaveRequestStatus = "Rejected"
	LeaveRequestStatusCancelled LeaveRequestStatus = "Cancelled"
)

type LeaveType struct {
	database.Base
	TenantID              uuid.UUID `gorm:"type:uuid;not null;index;uniqueIndex:idx_leave_types_tenant_name,priority:1" json:"tenant_id"`
	Name                  string    `gorm:"size:100;not null;uniqueIndex:idx_leave_types_tenant_name,priority:2" json:"name"`
	Code                  string    `gorm:"size:50;index" json:"code"`
	Description           string    `json:"description"`
	MaxDaysPerYear        float64   `gorm:"type:decimal(5,2);default:0" json:"max_days_per_year"`
	IsPaid                bool      `gorm:"default:true" json:"is_paid"`
	IsCarryForwardAllowed bool      `gorm:"default:false" json:"is_carry_forward_allowed"`
	MaxCarryForwardDays   float64   `gorm:"type:decimal(5,2);default:0" json:"max_carry_forward_days"`
	RequiresApproval      bool      `gorm:"default:true" json:"requires_approval"`
	RequiresMedicalProof  bool      `gorm:"default:false" json:"requires_medical_proof"`
	GenderSpecific        string    `gorm:"size:20" json:"gender_specific"`
	ColorCode             string    `gorm:"size:7" json:"color_code"`
	IsActive              bool      `gorm:"default:true;index" json:"is_active"`
}

type LeaveBalance struct {
	database.Base
	TenantID         uuid.UUID `gorm:"type:uuid;not null;uniqueIndex:idx_leave_balances_employee_type_year,priority:1;index" json:"tenant_id"`
	EmployeeID       uuid.UUID `gorm:"type:uuid;not null;uniqueIndex:idx_leave_balances_employee_type_year,priority:2" json:"employee_id"`
	LeaveTypeID      uuid.UUID `gorm:"type:uuid;not null;uniqueIndex:idx_leave_balances_employee_type_year,priority:3" json:"leave_type_id"`
	Year             int       `gorm:"not null;uniqueIndex:idx_leave_balances_employee_type_year,priority:4" json:"year"`
	EntitledDays     float64   `gorm:"type:decimal(5,2);not null" json:"entitled_days"`
	UsedDays         float64   `gorm:"type:decimal(5,2);default:0" json:"used_days"`
	PendingDays      float64   `gorm:"type:decimal(5,2);default:0" json:"pending_days"`
	CarryForwardDays float64   `gorm:"type:decimal(5,2);default:0" json:"carry_forward_days"`
	LastUpdatedAt    time.Time `json:"last_updated_at"`
}

type LeaveRequest struct {
	database.Base
	TenantID       uuid.UUID          `gorm:"type:uuid;not null;index:idx_leave_requests_employee,priority:1;index:idx_leave_requests_status,priority:1;index:idx_leave_requests_dates,priority:1" json:"tenant_id"`
	EmployeeID     uuid.UUID          `gorm:"type:uuid;not null;index:idx_leave_requests_employee,priority:2" json:"employee_id"`
	LeaveTypeID    uuid.UUID          `gorm:"type:uuid;not null;index" json:"leave_type_id"`
	StartDate      time.Time          `gorm:"type:date;not null;index:idx_leave_requests_employee,priority:3;index:idx_leave_requests_dates,priority:2" json:"start_date"`
	EndDate        time.Time          `gorm:"type:date;not null;index:idx_leave_requests_dates,priority:3" json:"end_date"`
	TotalDays      float64            `gorm:"type:decimal(5,2);not null" json:"total_days"`
	Reason         string             `json:"reason"`
	Status         LeaveRequestStatus `gorm:"type:varchar(30);default:'Pending';index:idx_leave_requests_status,priority:2" json:"status"`
	AppliedBy      *uuid.UUID         `gorm:"type:uuid;index" json:"applied_by,omitempty"`
	ApprovedBy     *uuid.UUID         `gorm:"type:uuid;index" json:"approved_by,omitempty"`
	ApprovedAt     *time.Time         `json:"approved_at,omitempty"`
	RejectedReason string             `json:"rejected_reason"`
	IsHalfDay      bool               `gorm:"default:false" json:"is_half_day"`
	HalfDayType    string             `gorm:"size:20" json:"half_day_type"`
	Notes          string             `json:"notes"`
	AttachmentURL  string             `json:"attachment_url"`
}

type LeaveAuditLog struct {
	database.Base
	TenantID    uuid.UUID  `gorm:"type:uuid;not null;index:idx_leave_audit_request,priority:1;index:idx_leave_audit_employee,priority:1" json:"tenant_id"`
	RequestID   *uuid.UUID `gorm:"type:uuid;index:idx_leave_audit_request,priority:2" json:"request_id,omitempty"`
	EmployeeID  *uuid.UUID `gorm:"type:uuid;index:idx_leave_audit_employee,priority:2" json:"employee_id,omitempty"`
	Action      string     `gorm:"size:50;not null" json:"action"`
	OldStatus   string     `gorm:"size:30" json:"old_status"`
	NewStatus   string     `gorm:"size:30" json:"new_status"`
	PerformedBy *uuid.UUID `gorm:"type:uuid;index" json:"performed_by,omitempty"`
	Notes       string     `json:"notes"`
	PerformedAt time.Time  `gorm:"index" json:"performed_at"`
}

func (LeaveAuditLog) TableName() string {
	return "leave_audit_log"
}
