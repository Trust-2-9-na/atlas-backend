package models

import (
	"time"

	"atlas-erp/libs/database"

	"github.com/google/uuid"
)

type EmploymentStatus string

const (
	EmploymentStatusActive     EmploymentStatus = "Active"
	EmploymentStatusInactive   EmploymentStatus = "Inactive"
	EmploymentStatusSuspended  EmploymentStatus = "Suspended"
	EmploymentStatusTerminated EmploymentStatus = "Terminated"
	EmploymentStatusResigned   EmploymentStatus = "Resigned"
	EmploymentStatusRetired    EmploymentStatus = "Retired"
	EmploymentStatusOnLeave    EmploymentStatus = "On_Leave"
	EmploymentStatusProbation  EmploymentStatus = "Probation"
)

type Employee struct {
	database.Base
	TenantID              uuid.UUID        `gorm:"type:uuid;not null;index;uniqueIndex:idx_employees_tenant_code,priority:1;index:idx_employees_tenant_status,priority:1;index:idx_employees_department,priority:1;index:idx_employees_branch,priority:1;index:idx_employees_name,priority:1" json:"tenant_id"`
	UserID                *uuid.UUID       `gorm:"type:uuid;uniqueIndex;index" json:"user_id,omitempty"`
	EmployeeNumber        *string          `gorm:"column:employee_code;size:50;uniqueIndex:idx_employees_tenant_code,priority:2" json:"employee_number,omitempty"`
	NationalID            string           `gorm:"size:50;index" json:"national_id"`
	NationalIDType        string           `gorm:"size:30" json:"national_id_type"`
	FirstName             string           `gorm:"size:100;not null;index:idx_employees_name,priority:2" json:"first_name"`
	MiddleName            string           `gorm:"size:100" json:"middle_name"`
	LastName              string           `gorm:"size:100;not null;index:idx_employees_name,priority:3" json:"last_name"`
	DateOfBirth           *time.Time       `json:"date_of_birth,omitempty"`
	Gender                string           `gorm:"size:20" json:"gender"`
	MaritalStatus         string           `gorm:"size:30" json:"marital_status"`
	Nationality           string           `gorm:"size:100;default:'Zambia'" json:"nationality"`
	Religion              string           `gorm:"size:50" json:"religion"`
	PersonalEmail         string           `gorm:"size:255" json:"personal_email"`
	WorkEmail             string           `gorm:"size:255;index" json:"work_email"`
	PhoneNumber           string           `gorm:"size:30" json:"phone_number"`
	EmergencyContactName  string           `gorm:"size:150" json:"emergency_contact_name"`
	EmergencyContactPhone string           `gorm:"size:30" json:"emergency_contact_phone"`
	EmploymentStatus      EmploymentStatus `gorm:"type:varchar(30);default:'Active';index:idx_employees_tenant_status,priority:2" json:"employment_status"`
	EmploymentType        string           `gorm:"size:50" json:"employment_type"`
	HireDate              time.Time        `gorm:"not null" json:"hire_date"`
	ConfirmationDate      *time.Time       `json:"confirmation_date,omitempty"`
	TerminationDate       *time.Time       `json:"termination_date,omitempty"`
	JobTitle              string           `gorm:"size:150" json:"job_title"`
	DepartmentID          *uuid.UUID       `gorm:"type:uuid;index:idx_employees_department,priority:2" json:"department_id,omitempty"`
	BranchID              *uuid.UUID       `gorm:"type:uuid;index:idx_employees_branch,priority:2" json:"branch_id,omitempty"`
	ManagerID             *uuid.UUID       `gorm:"type:uuid;index" json:"manager_id,omitempty"`
	AllowSelfService      bool             `gorm:"default:true" json:"allow_self_service"`
	CanUpdateContact      bool             `gorm:"default:true" json:"can_update_contact"`
	CanUpdatePhoto        bool             `gorm:"default:true" json:"can_update_photo"`
	ProfilePhotoURL       string           `json:"profile_photo_url"`
	SignatureURL          string           `json:"signature_url"`
	IsActive              bool             `gorm:"default:true;index" json:"is_active"`
	CreatedBy             *uuid.UUID       `gorm:"type:uuid;index" json:"created_by,omitempty"`
	UpdatedBy             *uuid.UUID       `gorm:"type:uuid;index" json:"updated_by,omitempty"`
}

type Department struct {
	database.Base
	TenantID  uuid.UUID  `gorm:"type:uuid;not null;index" json:"tenant_id"`
	BranchID  *uuid.UUID `gorm:"type:uuid;index" json:"branch_id,omitempty"`
	Name      string     `gorm:"size:150;not null;index" json:"name"`
	Code      string     `gorm:"size:50;index" json:"code"`
	ParentID  *uuid.UUID `gorm:"type:uuid;index" json:"parent_id,omitempty"`
	ManagerID *uuid.UUID `gorm:"type:uuid;index" json:"manager_id,omitempty"`
	IsActive  bool       `gorm:"default:true;index" json:"is_active"`
}

type Branch struct {
	database.Base
	TenantID              uuid.UUID `gorm:"type:uuid;not null;index;uniqueIndex:idx_branches_tenant_name,priority:1" json:"tenant_id"`
	Name                  string    `gorm:"size:150;not null;uniqueIndex:idx_branches_tenant_name,priority:2" json:"name"`
	Latitude              *float64  `gorm:"type:decimal(10,8)" json:"latitude,omitempty"`
	Longitude             *float64  `gorm:"type:decimal(11,8)" json:"longitude,omitempty"`
	GeofenceRadiusMeters  int       `gorm:"default:0" json:"geofence_radius_meters"`
	Address               string    `json:"address"`
	IsActive              bool      `gorm:"default:true;index" json:"is_active"`
}

type EmployeeAddress struct {
	database.Base
	TenantID     uuid.UUID `gorm:"type:uuid;not null;index:idx_employee_addresses_employee,priority:1" json:"tenant_id"`
	EmployeeID   uuid.UUID `gorm:"type:uuid;not null;index:idx_employee_addresses_employee,priority:2" json:"employee_id"`
	AddressType  string    `gorm:"size:30;not null" json:"address_type"`
	AddressLine1 string    `json:"address_line_1"`
	AddressLine2 string    `json:"address_line_2"`
	City         string    `gorm:"size:100" json:"city"`
	Province     string    `gorm:"size:100" json:"province"`
	Country      string    `gorm:"size:100;default:'Zambia'" json:"country"`
	PostalCode   string    `gorm:"size:20" json:"postal_code"`
	IsPrimary    bool      `gorm:"default:false" json:"is_primary"`
}

type EmployeeBank struct {
	database.Base
	TenantID      uuid.UUID `gorm:"type:uuid;not null;index:idx_employee_banks_employee,priority:1" json:"tenant_id"`
	EmployeeID    uuid.UUID `gorm:"type:uuid;not null;index:idx_employee_banks_employee,priority:2" json:"employee_id"`
	BankName      string    `gorm:"size:100;not null" json:"bank_name"`
	AccountNumber string    `gorm:"size:50;not null" json:"account_number"`
	AccountName   string    `gorm:"size:150" json:"account_name"`
	BranchCode    string    `gorm:"size:50" json:"branch_code"`
	IsPrimary     bool      `gorm:"default:false" json:"is_primary"`
	IsActive      bool      `gorm:"default:true" json:"is_active"`
}

type EmployeeEducation struct {
	database.Base
	TenantID      uuid.UUID  `gorm:"type:uuid;not null;index:idx_employee_education_employee,priority:1" json:"tenant_id"`
	EmployeeID    uuid.UUID  `gorm:"type:uuid;not null;index:idx_employee_education_employee,priority:2" json:"employee_id"`
	Institution   string     `gorm:"size:200" json:"institution"`
	Qualification string     `gorm:"size:150" json:"qualification"`
	FieldOfStudy  string     `gorm:"size:150" json:"field_of_study"`
	StartDate     *time.Time `json:"start_date,omitempty"`
	EndDate       *time.Time `json:"end_date,omitempty"`
	IsHighest     bool       `gorm:"default:false" json:"is_highest"`
}

type EmployeeExperience struct {
	database.Base
	TenantID         uuid.UUID  `gorm:"type:uuid;not null;index:idx_employee_experience_employee,priority:1" json:"tenant_id"`
	EmployeeID       uuid.UUID  `gorm:"type:uuid;not null;index:idx_employee_experience_employee,priority:2" json:"employee_id"`
	CompanyName      string     `gorm:"size:150" json:"company_name"`
	Position         string     `gorm:"size:150" json:"position"`
	StartDate        *time.Time `json:"start_date,omitempty"`
	EndDate          *time.Time `json:"end_date,omitempty"`
	Responsibilities string     `json:"responsibilities"`
}

type EmployeeDocument struct {
	database.Base
	TenantID     uuid.UUID  `gorm:"type:uuid;not null;index:idx_employee_documents_employee,priority:1" json:"tenant_id"`
	EmployeeID   uuid.UUID  `gorm:"type:uuid;not null;index:idx_employee_documents_employee,priority:2" json:"employee_id"`
	DocumentType string     `gorm:"size:100;index" json:"document_type"`
	FileURL      string     `gorm:"not null" json:"file_url"`
	FileName     string     `gorm:"size:255" json:"file_name"`
	ExpiryDate   *time.Time `json:"expiry_date,omitempty"`
	IsVerified   bool       `gorm:"default:false" json:"is_verified"`
	UploadedBy   *uuid.UUID `gorm:"type:uuid;index" json:"uploaded_by,omitempty"`
	UploadedAt   time.Time  `json:"uploaded_at"`
}
