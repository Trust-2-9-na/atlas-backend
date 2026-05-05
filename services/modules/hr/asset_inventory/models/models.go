package models

import (
	"time"

	"atlas-erp/libs/database"

	"github.com/google/uuid"
)

type AssetStatus string

const (
	AssetStatusAvailable     AssetStatus = "Available"
	AssetStatusAssigned      AssetStatus = "Assigned"
	AssetStatusInMaintenance AssetStatus = "InMaintenance"
	AssetStatusSuspended     AssetStatus = "Suspended"
	AssetStatusRetired       AssetStatus = "Retired"
	AssetStatusLost          AssetStatus = "Lost"
	AssetStatusDamaged       AssetStatus = "Damaged"
	AssetStatusScrapped      AssetStatus = "Scrapped"
)

type AssetCategory struct {
	database.Base
	TenantID    uuid.UUID `gorm:"type:uuid;not null;index;uniqueIndex:idx_asset_categories_tenant_name,priority:1" json:"tenant_id"`
	Name        string    `gorm:"size:150;not null;uniqueIndex:idx_asset_categories_tenant_name,priority:2" json:"name"`
	Description string    `json:"description"`
	IsActive    bool      `gorm:"default:true;index" json:"is_active"`
	Icon        string    `gorm:"size:100" json:"icon"`
}

type Asset struct {
	database.Base
	TenantID           uuid.UUID   `gorm:"type:uuid;not null;index:idx_assets_tenant_category,priority:1;index:idx_assets_status,priority:1;index:idx_assets_serial,priority:1;uniqueIndex:idx_assets_tenant_tag,priority:1" json:"tenant_id"`
	CategoryID         uuid.UUID   `gorm:"type:uuid;not null;index:idx_assets_tenant_category,priority:2" json:"category_id"`
	AssetTag           string      `gorm:"size:100;uniqueIndex:idx_assets_tenant_tag,priority:2" json:"asset_tag"`
	SerialNumber       string      `gorm:"size:100;index:idx_assets_serial,priority:2" json:"serial_number"`
	Model              string      `gorm:"size:200" json:"model"`
	Manufacturer       string      `gorm:"size:150" json:"manufacturer"`
	Description        string      `gorm:"size:500" json:"description"`
	AccountingRef      string      `gorm:"size:100" json:"accounting_reference"`
	Supplier           string      `gorm:"size:200" json:"supplier"`
	PurchaseDate       *time.Time  `json:"purchase_date,omitempty"`
	PurchaseCost       *float64    `gorm:"type:decimal(15,2)" json:"purchase_cost,omitempty"`
	Currency           string      `gorm:"size:3;default:'USD'" json:"currency"`
	PurchaseCostZMW    *float64    `gorm:"type:decimal(15,2)" json:"purchase_cost_zmw,omitempty"`
	DepreciationZMW    *float64    `gorm:"type:decimal(15,2)" json:"depreciation_value_zmw,omitempty"`
	NetBookValueZMW    *float64    `gorm:"type:decimal(15,2)" json:"net_book_value_zmw,omitempty"`
	PurchaseCostUSD    *float64    `gorm:"type:decimal(15,2)" json:"purchase_cost_usd,omitempty"`
	DepreciationUSD    *float64    `gorm:"type:decimal(15,2)" json:"depreciation_value_usd,omitempty"`
	NetBookValueUSD    *float64    `gorm:"type:decimal(15,2)" json:"net_book_value_usd,omitempty"`
	DepreciationPct    *float64    `gorm:"type:decimal(7,4)" json:"depreciation_percent,omitempty"`
	DisposalPeriod     string      `gorm:"size:50" json:"disposal_period"`
	WarrantyExpiry     *time.Time  `json:"warranty_expiry,omitempty"`
	DepreciationMethod string      `gorm:"size:50" json:"depreciation_method"`
	Status             AssetStatus `gorm:"type:varchar(30);default:'Available';index:idx_assets_status,priority:2" json:"status"`
	CurrentLocation    string      `gorm:"size:200" json:"current_location"`
	CustodianEmployeeID *uuid.UUID `gorm:"type:uuid;index" json:"custodian_employee_id,omitempty"`
	PhotoURL           string      `gorm:"size:512" json:"photo_url"`
	Notes              string      `json:"notes"`
	DynamicAttributes  []byte      `gorm:"type:jsonb" json:"dynamic_attributes,omitempty"`
	CreatedBy          *uuid.UUID  `gorm:"type:uuid;index" json:"created_by,omitempty"`
	UpdatedBy          *uuid.UUID  `gorm:"type:uuid;index" json:"updated_by,omitempty"`
}

type AssetAssignment struct {
	database.Base
	TenantID           uuid.UUID  `gorm:"type:uuid;not null;uniqueIndex:idx_asset_assignments_active,where:is_active = true,priority:1;index:idx_asset_assignments_employee,priority:1;index:idx_asset_assignments_return_due,where:actual_return_date IS NULL,priority:1" json:"tenant_id"`
	AssetID            uuid.UUID  `gorm:"type:uuid;not null;uniqueIndex:idx_asset_assignments_active,where:is_active = true,priority:2;index" json:"asset_id"`
	EmployeeID         uuid.UUID  `gorm:"type:uuid;not null;index:idx_asset_assignments_employee,priority:2" json:"employee_id"`
	IssuedDate         time.Time  `gorm:"not null" json:"issued_date"`
	ExpectedReturnDate *time.Time `gorm:"index:idx_asset_assignments_return_due,where:actual_return_date IS NULL,priority:2" json:"expected_return_date,omitempty"`
	ActualReturnDate   *time.Time `json:"actual_return_date,omitempty"`
	IssuedBy           *uuid.UUID `gorm:"type:uuid;index" json:"issued_by,omitempty"`
	ReturnedBy         *uuid.UUID `gorm:"type:uuid;index" json:"returned_by,omitempty"`
	IssueCondition     string     `gorm:"size:50" json:"issue_condition"`
	ReturnCondition    string     `gorm:"size:50" json:"return_condition"`
	Notes              string     `json:"notes"`
	IsActive           bool       `gorm:"default:true;index:idx_asset_assignments_employee,priority:3" json:"is_active"`
}

// AssetHandover records custody release when an assignment ends (return or transfer).
// One row per completed assignment (see unique index on assignment_id).
type AssetHandover struct {
	database.Base
	TenantID              uuid.UUID  `gorm:"type:uuid;not null;index:idx_asset_handovers_tenant_assignment,priority:1;index:idx_asset_handovers_asset,priority:1;index:idx_asset_handovers_employee,priority:1" json:"tenant_id"`
	AssignmentID          uuid.UUID  `gorm:"type:uuid;not null;uniqueIndex:idx_asset_handovers_assignment" json:"assignment_id"`
	AssetID               uuid.UUID  `gorm:"type:uuid;not null;index:idx_asset_handovers_asset,priority:2" json:"asset_id"`
	EmployeeID            uuid.UUID  `gorm:"type:uuid;not null;index:idx_asset_handovers_employee,priority:2" json:"employee_id"`
	HandoverDate          time.Time  `gorm:"not null" json:"handover_date"`
	ReturnCondition       string     `gorm:"size:50" json:"return_condition"`
	ReceivedByUserID      *uuid.UUID `gorm:"type:uuid;index" json:"received_by_user_id,omitempty"`
	WitnessName           string     `gorm:"size:200" json:"witness_name"`
	WitnessEmployeeID     *uuid.UUID `gorm:"type:uuid;index" json:"witness_employee_id,omitempty"`
	CustodianSignatureURL string     `json:"custodian_signature_url"`
	ReceiverSignatureURL  string     `json:"receiver_signature_url"`
	Location              string     `gorm:"size:200" json:"location"`
	Notes                 string     `json:"notes"`
}

type AssetHistory struct {
	database.Base
	TenantID        uuid.UUID  `gorm:"type:uuid;not null;index:idx_asset_history_asset,priority:1;index:idx_asset_history_employee,priority:1" json:"tenant_id"`
	AssetID         uuid.UUID  `gorm:"type:uuid;not null;index:idx_asset_history_asset,priority:2" json:"asset_id"`
	EmployeeID      *uuid.UUID `gorm:"type:uuid;index:idx_asset_history_employee,priority:2" json:"employee_id,omitempty"`
	ActionType      string     `gorm:"size:50;not null" json:"action_type"`
	ActionDate      time.Time  `gorm:"index:idx_asset_history_asset,priority:3;index:idx_asset_history_employee,priority:3" json:"action_date"`
	PerformedBy     *uuid.UUID `gorm:"type:uuid;index" json:"performed_by,omitempty"`
	PreviousStatus  string     `gorm:"size:30" json:"previous_status"`
	NewStatus       string     `gorm:"size:30" json:"new_status"`
	Notes           string     `json:"notes"`
	OldAssignmentID *uuid.UUID `gorm:"type:uuid" json:"old_assignment_id,omitempty"`
	NewAssignmentID *uuid.UUID `gorm:"type:uuid" json:"new_assignment_id,omitempty"`
}

func (AssetHistory) TableName() string {
	return "asset_history"
}

type AssetMaintenanceRequest struct {
	database.Base
	TenantID     uuid.UUID  `gorm:"type:uuid;not null;index:idx_asset_maintenance_status,priority:1;index:idx_asset_maintenance_asset,priority:1" json:"tenant_id"`
	AssetID      uuid.UUID  `gorm:"type:uuid;not null;index:idx_asset_maintenance_asset,priority:2" json:"asset_id"`
	EmployeeID   *uuid.UUID `gorm:"type:uuid;index" json:"employee_id,omitempty"`
	RequestedBy  *uuid.UUID `gorm:"type:uuid;index" json:"requested_by,omitempty"`
	IssueSummary string     `gorm:"size:200;not null" json:"issue_summary"`
	IssueDetails       string     `json:"issue_details"`
	EvidenceImageURL   string     `gorm:"size:512" json:"evidence_image_url,omitempty"`
	Status       string     `gorm:"size:30;default:'Open';index:idx_asset_maintenance_status,priority:2" json:"status"`
	Priority     string     `gorm:"size:30;default:'Medium'" json:"priority"`
	ResolvedAt   *time.Time `json:"resolved_at,omitempty"`
	Resolution   string     `json:"resolution"`
	RepairCost   *float64   `gorm:"type:decimal(15,2)" json:"repair_cost,omitempty"`
	Currency     string     `gorm:"size:3;default:'USD'" json:"currency"`
}

type AssetDocument struct {
	database.Base
	TenantID     uuid.UUID  `gorm:"type:uuid;not null;index:idx_asset_documents_asset,priority:1" json:"tenant_id"`
	AssetID      uuid.UUID  `gorm:"type:uuid;not null;index:idx_asset_documents_asset,priority:2" json:"asset_id"`
	DocumentType string     `gorm:"size:100;index" json:"document_type"`
	FileURL      string     `gorm:"not null" json:"file_url"`
	FileName     string     `gorm:"size:255" json:"file_name"`
	FileSize     int64      `json:"file_size"`
	ContentType  string     `gorm:"size:100" json:"content_type"`
	UploadedBy   *uuid.UUID `gorm:"type:uuid;index" json:"uploaded_by,omitempty"`
}

// CustodyReturnRequest — employee asks to return issued equipment; HR approves receipt (closes assignment + handover).
const (
	CustodyReturnStatusPending   = "Pending"
	CustodyReturnStatusApproved  = "Approved"
	CustodyReturnStatusRejected  = "Rejected"
	CustodyReturnStatusCancelled = "Cancelled"
)

type CustodyReturnRequest struct {
	database.Base
	TenantID            uuid.UUID  `gorm:"type:uuid;not null;index:idx_custody_returns_tenant_status,priority:1;index" json:"tenant_id"`
	AssignmentID        uuid.UUID  `gorm:"type:uuid;not null;index" json:"assignment_id"`
	AssetID             uuid.UUID  `gorm:"type:uuid;not null;index:idx_custody_returns_asset,priority:1" json:"asset_id"`
	EmployeeID          uuid.UUID  `gorm:"type:uuid;not null;index:idx_custody_returns_employee,priority:1" json:"employee_id"`
	Status              string     `gorm:"size:30;default:'Pending';index:idx_custody_returns_tenant_status,priority:2" json:"status"`
	EmployeeNotes       string     `json:"employee_notes"`
	RequestedReturnDate *time.Time `json:"requested_return_date,omitempty"`
	ReviewedBy          *uuid.UUID `gorm:"type:uuid;index" json:"reviewed_by,omitempty"`
	ReviewedAt          *time.Time `json:"reviewed_at,omitempty"`
	HRNotes             string     `json:"hr_notes"`
}

func (CustodyReturnRequest) TableName() string {
	return "custody_return_requests"
}
