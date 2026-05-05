package models

import (
	"time"

	"atlas-erp/libs/database"

	"github.com/google/uuid"
)

type PayrollPeriodStatus string

const (
	PayrollPeriodStatusOpen   PayrollPeriodStatus = "Open"
	PayrollPeriodStatusLocked PayrollPeriodStatus = "Locked"
	PayrollPeriodStatusClosed PayrollPeriodStatus = "Closed"
)

type PayrollRunStatus string

const (
	PayrollRunStatusDraft     PayrollRunStatus = "Draft"
	PayrollRunStatusSubmitted PayrollRunStatus = "Submitted"
	PayrollRunStatusApproved  PayrollRunStatus = "Approved"
	PayrollRunStatusPaid      PayrollRunStatus = "Paid"
	PayrollRunStatusCancelled PayrollRunStatus = "Cancelled"
)

type PayrollComponentType string

const (
	PayrollComponentTypeEarning   PayrollComponentType = "Earning"
	PayrollComponentTypeDeduction PayrollComponentType = "Deduction"
	PayrollComponentTypeBenefit   PayrollComponentType = "Benefit"
	PayrollComponentTypeTax       PayrollComponentType = "Tax"
)

type PayrollPeriod struct {
	database.Base
	TenantID  uuid.UUID           `gorm:"type:uuid;not null;index;uniqueIndex:idx_payroll_periods_tenant_code,priority:1;index:idx_payroll_periods_dates,priority:1" json:"tenant_id"`
	Name      string              `gorm:"size:100;not null" json:"name"`
	Code      string              `gorm:"size:50;not null;uniqueIndex:idx_payroll_periods_tenant_code,priority:2" json:"code"`
	StartDate time.Time           `gorm:"type:date;not null;index:idx_payroll_periods_dates,priority:2" json:"start_date"`
	EndDate   time.Time           `gorm:"type:date;not null;index:idx_payroll_periods_dates,priority:3" json:"end_date"`
	PayDate   *time.Time          `gorm:"type:date" json:"pay_date,omitempty"`
	Status    PayrollPeriodStatus `gorm:"type:varchar(30);default:'Open';index" json:"status"`
	IsActive  bool                `gorm:"default:true;index" json:"is_active"`
}

type SalaryComponent struct {
	database.Base
	TenantID      uuid.UUID            `gorm:"type:uuid;not null;index;uniqueIndex:idx_salary_components_tenant_code,priority:1" json:"tenant_id"`
	Name          string               `gorm:"size:150;not null" json:"name"`
	Code          string               `gorm:"size:50;not null;uniqueIndex:idx_salary_components_tenant_code,priority:2" json:"code"`
	ComponentType PayrollComponentType `gorm:"type:varchar(30);not null;index" json:"component_type"`
	Description   string               `json:"description"`
	IsTaxable     bool                 `gorm:"default:false" json:"is_taxable"`
	IsRecurring   bool                 `gorm:"default:true" json:"is_recurring"`
	IsProrated    bool                 `gorm:"default:false" json:"is_prorated"`
	SortOrder     int                  `gorm:"default:0" json:"sort_order"`
	IsActive      bool                 `gorm:"default:true;index" json:"is_active"`
}

type EmployeeCompensation struct {
	database.Base
	TenantID         uuid.UUID  `gorm:"type:uuid;not null;index:idx_employee_compensations_employee,priority:1" json:"tenant_id"`
	EmployeeID       uuid.UUID  `gorm:"type:uuid;not null;index:idx_employee_compensations_employee,priority:2" json:"employee_id"`
	PayFrequency     string     `gorm:"size:30;default:'Monthly'" json:"pay_frequency"`
	BaseSalary       float64    `gorm:"type:decimal(15,2);not null" json:"base_salary"`
	Currency         string     `gorm:"size:3;default:'USD'" json:"currency"`
	EffectiveFrom    time.Time  `gorm:"type:date;not null" json:"effective_from"`
	EffectiveTo      *time.Time `gorm:"type:date" json:"effective_to,omitempty"`
	PaymentMethod    string     `gorm:"size:50" json:"payment_method"`
	BankName         string     `gorm:"size:100" json:"bank_name"`
	AccountNumber    string     `gorm:"size:50" json:"account_number"`
	AccountName      string     `gorm:"size:150" json:"account_name"`
	TaxIdentifier    string     `gorm:"size:100" json:"tax_identifier"`
	SocialSecurityNo string     `gorm:"size:100" json:"social_security_no"`
	IsActive         bool       `gorm:"default:true;index" json:"is_active"`
	CreatedBy        *uuid.UUID `gorm:"type:uuid;index" json:"created_by,omitempty"`
	UpdatedBy        *uuid.UUID `gorm:"type:uuid;index" json:"updated_by,omitempty"`
}

type EmployeeCompensationComponent struct {
	database.Base
	TenantID          uuid.UUID  `gorm:"type:uuid;not null;index:idx_employee_compensation_components_employee,priority:1" json:"tenant_id"`
	EmployeeID        uuid.UUID  `gorm:"type:uuid;not null;index:idx_employee_compensation_components_employee,priority:2" json:"employee_id"`
	CompensationID    uuid.UUID  `gorm:"type:uuid;not null;index" json:"compensation_id"`
	SalaryComponentID uuid.UUID  `gorm:"type:uuid;not null;index" json:"salary_component_id"`
	Amount            float64    `gorm:"type:decimal(15,2);not null" json:"amount"`
	CalculationType   string     `gorm:"size:30;default:'Fixed'" json:"calculation_type"`
	Formula           string     `json:"formula"`
	EffectiveFrom     time.Time  `gorm:"type:date;not null" json:"effective_from"`
	EffectiveTo       *time.Time `gorm:"type:date" json:"effective_to,omitempty"`
	IsActive          bool       `gorm:"default:true;index" json:"is_active"`
}

type PayrollRun struct {
	database.Base
	TenantID       uuid.UUID        `gorm:"type:uuid;not null;index;uniqueIndex:idx_payroll_runs_tenant_period,priority:1;index:idx_payroll_runs_status,priority:1" json:"tenant_id"`
	PeriodID       uuid.UUID        `gorm:"type:uuid;not null;uniqueIndex:idx_payroll_runs_tenant_period,priority:2" json:"period_id"`
	RunNumber      string           `gorm:"size:50;not null;uniqueIndex:idx_payroll_runs_tenant_period,priority:3" json:"run_number"`
	Status         PayrollRunStatus `gorm:"type:varchar(30);default:'Draft';index:idx_payroll_runs_status,priority:2" json:"status"`
	GrossPayTotal  float64          `gorm:"type:decimal(15,2);default:0" json:"gross_pay_total"`
	DeductionTotal float64          `gorm:"type:decimal(15,2);default:0" json:"deduction_total"`
	NetPayTotal    float64          `gorm:"type:decimal(15,2);default:0" json:"net_pay_total"`
	Currency       string           `gorm:"size:3;default:'USD'" json:"currency"`
	SubmittedBy    *uuid.UUID       `gorm:"type:uuid;index" json:"submitted_by,omitempty"`
	SubmittedAt    *time.Time       `json:"submitted_at,omitempty"`
	ApprovedBy     *uuid.UUID       `gorm:"type:uuid;index" json:"approved_by,omitempty"`
	ApprovedAt     *time.Time       `json:"approved_at,omitempty"`
	Notes          string           `json:"notes"`
}

type PayrollRunItem struct {
	database.Base
	TenantID        uuid.UUID `gorm:"type:uuid;not null;index:idx_payroll_run_items_run,priority:1;uniqueIndex:idx_payroll_run_items_employee,priority:1" json:"tenant_id"`
	PayrollRunID    uuid.UUID `gorm:"type:uuid;not null;index:idx_payroll_run_items_run,priority:2;uniqueIndex:idx_payroll_run_items_employee,priority:2" json:"payroll_run_id"`
	EmployeeID      uuid.UUID `gorm:"type:uuid;not null;uniqueIndex:idx_payroll_run_items_employee,priority:3;index" json:"employee_id"`
	BaseSalary      float64   `gorm:"type:decimal(15,2);default:0" json:"base_salary"`
	GrossPay        float64   `gorm:"type:decimal(15,2);default:0" json:"gross_pay"`
	TotalEarnings   float64   `gorm:"type:decimal(15,2);default:0" json:"total_earnings"`
	TotalDeductions float64   `gorm:"type:decimal(15,2);default:0" json:"total_deductions"`
	TaxAmount       float64   `gorm:"type:decimal(15,2);default:0" json:"tax_amount"`
	NetPay          float64   `gorm:"type:decimal(15,2);default:0" json:"net_pay"`
	Currency        string    `gorm:"size:3;default:'USD'" json:"currency"`
	Notes           string    `json:"notes"`
}

type PayrollRunItemComponent struct {
	database.Base
	TenantID          uuid.UUID            `gorm:"type:uuid;not null;index:idx_payroll_item_components_item,priority:1" json:"tenant_id"`
	PayrollRunItemID  uuid.UUID            `gorm:"type:uuid;not null;index:idx_payroll_item_components_item,priority:2" json:"payroll_run_item_id"`
	SalaryComponentID uuid.UUID            `gorm:"type:uuid;not null;index" json:"salary_component_id"`
	ComponentName     string               `gorm:"size:150;not null" json:"component_name"`
	ComponentCode     string               `gorm:"size:50;not null" json:"component_code"`
	ComponentType     PayrollComponentType `gorm:"type:varchar(30);not null" json:"component_type"`
	Amount            float64              `gorm:"type:decimal(15,2);not null" json:"amount"`
	IsTaxable         bool                 `gorm:"default:false" json:"is_taxable"`
}

type PayrollAdjustment struct {
	database.Base
	TenantID          uuid.UUID  `gorm:"type:uuid;not null;index:idx_payroll_adjustments_employee,priority:1" json:"tenant_id"`
	EmployeeID        uuid.UUID  `gorm:"type:uuid;not null;index:idx_payroll_adjustments_employee,priority:2" json:"employee_id"`
	PeriodID          uuid.UUID  `gorm:"type:uuid;not null;index" json:"period_id"`
	SalaryComponentID *uuid.UUID `gorm:"type:uuid;index" json:"salary_component_id,omitempty"`
	AdjustmentType    string     `gorm:"size:30;not null" json:"adjustment_type"`
	Amount            float64    `gorm:"type:decimal(15,2);not null" json:"amount"`
	Reason            string     `json:"reason"`
	Status            string     `gorm:"size:30;default:'Pending';index" json:"status"`
	ApprovedBy        *uuid.UUID `gorm:"type:uuid;index" json:"approved_by,omitempty"`
	ApprovedAt        *time.Time `json:"approved_at,omitempty"`
}

type PayrollPayment struct {
	database.Base
	TenantID         uuid.UUID  `gorm:"type:uuid;not null;index:idx_payroll_payments_run,priority:1;index:idx_payroll_payments_status,priority:1" json:"tenant_id"`
	PayrollRunID     uuid.UUID  `gorm:"type:uuid;not null;index:idx_payroll_payments_run,priority:2" json:"payroll_run_id"`
	PayrollRunItemID uuid.UUID  `gorm:"type:uuid;not null;index" json:"payroll_run_item_id"`
	EmployeeID       uuid.UUID  `gorm:"type:uuid;not null;index" json:"employee_id"`
	Amount           float64    `gorm:"type:decimal(15,2);not null" json:"amount"`
	Currency         string     `gorm:"size:3;default:'USD'" json:"currency"`
	PaymentMethod    string     `gorm:"size:50" json:"payment_method"`
	PaymentReference string     `gorm:"size:150;index" json:"payment_reference"`
	Status           string     `gorm:"size:30;default:'Pending';index:idx_payroll_payments_status,priority:2" json:"status"`
	PaidAt           *time.Time `json:"paid_at,omitempty"`
	FailureReason    string     `json:"failure_reason"`
}

type Payslip struct {
	database.Base
	TenantID         uuid.UUID  `gorm:"type:uuid;not null;uniqueIndex:idx_payslips_run_item,priority:1;uniqueIndex:idx_payslips_number,priority:1;index:idx_payslips_employee,priority:1" json:"tenant_id"`
	PayrollRunID     uuid.UUID  `gorm:"type:uuid;not null;index" json:"payroll_run_id"`
	PayrollRunItemID uuid.UUID  `gorm:"type:uuid;not null;uniqueIndex:idx_payslips_run_item,priority:2" json:"payroll_run_item_id"`
	EmployeeID       uuid.UUID  `gorm:"type:uuid;not null;index:idx_payslips_employee,priority:2" json:"employee_id"`
	PayslipNumber    string     `gorm:"size:100;not null;uniqueIndex:idx_payslips_number,priority:2" json:"payslip_number"`
	GrossPay         float64    `gorm:"type:decimal(15,2);default:0" json:"gross_pay"`
	TotalDeductions  float64    `gorm:"type:decimal(15,2);default:0" json:"total_deductions"`
	NetPay           float64    `gorm:"type:decimal(15,2);default:0" json:"net_pay"`
	Currency         string     `gorm:"size:3;default:'USD'" json:"currency"`
	FileURL          string     `json:"file_url"`
	IssuedAt         *time.Time `json:"issued_at,omitempty"`
}

type PayrollAuditLog struct {
	database.Base
	TenantID    uuid.UUID  `gorm:"type:uuid;not null;index:idx_payroll_audit_resource,priority:1" json:"tenant_id"`
	Resource    string     `gorm:"size:100;not null;index:idx_payroll_audit_resource,priority:2" json:"resource"`
	ResourceID  *uuid.UUID `gorm:"type:uuid;index:idx_payroll_audit_resource,priority:3" json:"resource_id,omitempty"`
	Action      string     `gorm:"size:50;not null" json:"action"`
	OldStatus   string     `gorm:"size:30" json:"old_status"`
	NewStatus   string     `gorm:"size:30" json:"new_status"`
	PerformedBy *uuid.UUID `gorm:"type:uuid;index" json:"performed_by,omitempty"`
	Notes       string     `json:"notes"`
	Metadata    []byte     `gorm:"type:jsonb" json:"metadata,omitempty"`
	PerformedAt time.Time  `gorm:"index" json:"performed_at"`
}

func (PayrollAuditLog) TableName() string {
	return "payroll_audit_log"
}
