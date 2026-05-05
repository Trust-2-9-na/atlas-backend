package migrations

import (
	"encoding/json"
	"errors"
	"log"
	"os"
	"strings"

	"atlas-erp/libs/database"
	"atlas-erp/services/core/models"
	"atlas-erp/services/core/utils"
	assetinventorymodels "atlas-erp/services/modules/hr/asset_inventory/models"
	attendancemodels "atlas-erp/services/modules/hr/attendance/models"
	employeebiodatamodels "atlas-erp/services/modules/hr/employee_biodata/models"
	leavemanagementmodels "atlas-erp/services/modules/hr/leave_management/models"
	payrollmodels "atlas-erp/services/modules/hr/payroll/models"
	holidaymodels "atlas-erp/services/modules/hr/holidays/models"
	customermodels "atlas-erp/services/modules/sales/customers/models"

	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// SchemaMigrate runs extension setup, prerequisite ALTERs, and GORM AutoMigrate for all registered models.
// It does not seed data — use Migrate() for a full migrate including seeds (or `-migrate`).
func SchemaMigrate() error {
	db := database.New().DB()

	if err := db.Exec(`CREATE EXTENSION IF NOT EXISTS "pgcrypto"`).Error; err != nil {
		return err
	}

	if err := AttendanceEmployeeDaySegmentMigrate(db); err != nil {
		return err
	}

	if err := DepartmentBranchMigrate(db); err != nil {
		return err
	}

	if err := db.AutoMigrate(
		&models.Tenant{},
		&models.User{},
		&models.Session{},
		&models.PasswordReset{},
		&models.Role{},
		&models.UserRole{},
		&models.UserInvite{},
		&models.Module{},
		&models.ModuleSubmodule{},
		&models.TenantModule{},
		&models.TenantSubmodule{},
		&models.AuditLog{},
		&models.Notification{},
		&employeebiodatamodels.Department{},
		&employeebiodatamodels.Branch{},
		&employeebiodatamodels.Employee{},
		&employeebiodatamodels.EmployeeAddress{},
		&employeebiodatamodels.EmployeeBank{},
		&employeebiodatamodels.EmployeeEducation{},
		&employeebiodatamodels.EmployeeExperience{},
		&employeebiodatamodels.EmployeeDocument{},
		&attendancemodels.AttendancePolicy{},
		&attendancemodels.GeofenceLocation{},
		&attendancemodels.EmployeeCard{},
		&attendancemodels.EmployeeAttendance{},
		&attendancemodels.PendingAttendanceSync{},
		&leavemanagementmodels.LeaveType{},
		&leavemanagementmodels.LeaveBalance{},
		&leavemanagementmodels.LeaveRequest{},
		&leavemanagementmodels.LeaveAuditLog{},
		&holidaymodels.CompanyHoliday{},
		&holidaymodels.TenantCalendarSetting{},
		&payrollmodels.PayrollPeriod{},
		&payrollmodels.SalaryComponent{},
		&payrollmodels.EmployeeCompensation{},
		&payrollmodels.EmployeeCompensationComponent{},
		&payrollmodels.PayrollRun{},
		&payrollmodels.PayrollRunItem{},
		&payrollmodels.PayrollRunItemComponent{},
		&payrollmodels.PayrollAdjustment{},
		&payrollmodels.PayrollPayment{},
		&payrollmodels.Payslip{},
		&payrollmodels.PayrollAuditLog{},
		&assetinventorymodels.AssetCategory{},
		&assetinventorymodels.Asset{},
		&assetinventorymodels.AssetAssignment{},
		&assetinventorymodels.AssetHandover{},
		&assetinventorymodels.AssetHistory{},
		&assetinventorymodels.AssetMaintenanceRequest{},
		&assetinventorymodels.AssetDocument{},
		&assetinventorymodels.CustodyReturnRequest{},
		&customermodels.Customer{},
	); err != nil {
		return err
	}

	return nil
}

func Migrate() error {
	if err := SchemaMigrate(); err != nil {
		return err
	}

	if err := seedSystemAdmin(); err != nil {
		return err
	}

	if err := seedModules(); err != nil {
		return err
	}

	if err := seedTenantHRBuiltinPermissionsDefaults(); err != nil {
		return err
	}

	if err := seedTenantHRExtraBuiltinRoles(); err != nil {
		return err
	}

	if err := seedTenantHrUser(); err != nil {
		return err
	}

	return seedTenantDemoEmployee()
}

func seedSystemAdmin() error {
	email := strings.TrimSpace(strings.ToLower(os.Getenv("SYSTEM_ADMIN_EMAIL")))
	password := os.Getenv("SYSTEM_ADMIN_PASSWORD")
	fullName := strings.TrimSpace(os.Getenv("SYSTEM_ADMIN_FULL_NAME"))

	if email == "" || password == "" {
		log.Println("SYSTEM_ADMIN_EMAIL or SYSTEM_ADMIN_PASSWORD not set; skipping system admin seed.")
		return nil
	}
	if fullName == "" {
		fullName = "System Admin"
	}

	db := database.New().DB()
	passwordHash, err := utils.HashPassword(password)
	if err != nil {
		return err
	}

	var user models.User
	findErr := db.Unscoped().Where("email = ?", email).First(&user).Error
	if findErr != nil && !errors.Is(findErr, gorm.ErrRecordNotFound) {
		return findErr
	}
	if errors.Is(findErr, gorm.ErrRecordNotFound) {
		user = models.User{
			Email:        email,
			PasswordHash: passwordHash,
			FullName:     fullName,
			Status:       models.UserStatusActive,
		}
		if err := db.Create(&user).Error; err != nil {
			return err
		}
	} else if user.DeletedAt.Valid {
		// Row exists but is soft-deleted; default-scoped FirstOrCreate would miss it and INSERT → duplicate email.
		user.DeletedAt = gorm.DeletedAt{}
		user.PasswordHash = passwordHash
		user.FullName = fullName
		user.Status = models.UserStatusActive
		if err := db.Unscoped().Save(&user).Error; err != nil {
			return err
		}
		if err := db.Where("id = ?", user.ID).First(&user).Error; err != nil {
			return err
		}
	}

	var role models.Role
	if err := db.Where("tenant_id IS NULL AND name = ?", "system_admin").FirstOrCreate(&role, models.Role{
		Name:        "system_admin",
		Description: "Platform administrator",
	}).Error; err != nil {
		return err
	}
	perms, _ := json.Marshal([]string{"*"})
	if err := db.Model(&role).Update("permissions", datatypes.JSON(perms)).Error; err != nil {
		return err
	}

	if err := db.Where("user_id = ? AND role_id = ?", user.ID, role.ID).FirstOrCreate(&models.UserRole{
		UserID: user.ID,
		RoleID: role.ID,
	}).Error; err != nil {
		return err
	}

	log.Println("System admin seed ensured.")
	return nil
}

func seedModules() error {
	db := database.New().DB()
	modules := []struct {
		Module     models.Module
		Submodules []models.ModuleSubmodule
	}{
		{
			Module: models.Module{Key: "sales", Name: "Sales & CRM", Description: "Customers, leads, quotations, orders, and analytics"},
			Submodules: []models.ModuleSubmodule{
				{Key: "customers", Name: "Customers"},
				{Key: "leads", Name: "Leads"},
				{Key: "quotations", Name: "Quotations"},
				{Key: "orders", Name: "Orders"},
				{Key: "analytics", Name: "Analytics"},
			},
		},
		{
			Module: models.Module{Key: "inventory", Name: "Inventory", Description: "Products, warehouses, purchase orders, and stock reports"},
			Submodules: []models.ModuleSubmodule{
				{Key: "products", Name: "Products"},
				{Key: "warehouses", Name: "Warehouses"},
				{Key: "purchase_orders", Name: "Purchase Orders"},
				{Key: "stock_reports", Name: "Stock Reports"},
			},
		},
		{
			Module: models.Module{Key: "finance", Name: "Finance", Description: "Accounts, invoices, payments, tax, and reports"},
			Submodules: []models.ModuleSubmodule{
				{Key: "chart_of_accounts", Name: "Chart of Accounts"},
				{Key: "invoices", Name: "Invoices"},
				{Key: "payments", Name: "Payments"},
				{Key: "tax_management", Name: "Tax Management"},
				{Key: "reports", Name: "Reports"},
			},
		},
		{
			Module: models.Module{Key: "hr", Name: "Human Resources", Description: "Employees, attendance, leave, holidays, payroll, and asset inventory"},
			Submodules: []models.ModuleSubmodule{
				{Key: "employee_biodata", Name: "Employee Bio-data"},
				{Key: "attendance", Name: "Attendance"},
				{Key: "leave_management", Name: "Leave Management"},
				{Key: "holidays", Name: "Holidays"},
				{Key: "payroll", Name: "Payroll"},
				{Key: "asset_inventory", Name: "Asset Inventory"},
			},
		},
		{
			Module: models.Module{Key: "projects", Name: "Projects", Description: "Projects, tasks, and timesheets"},
			Submodules: []models.ModuleSubmodule{
				{Key: "all_projects", Name: "All Projects"},
				{Key: "tasks", Name: "Tasks"},
				{Key: "time_tracking", Name: "Time Tracking"},
			},
		},
		{
			Module: models.Module{Key: "suppliers", Name: "Suppliers", Description: "Supplier onboarding and procurement"},
			Submodules: []models.ModuleSubmodule{
				{Key: "supplier_list", Name: "Supplier List"},
				{Key: "onboarding", Name: "Onboarding"},
				{Key: "dashboard", Name: "Dashboard"},
			},
		},
	}

	for _, item := range modules {
		module := item.Module
		if err := db.Where("key = ?", module.Key).FirstOrCreate(&module).Error; err != nil {
			return err
		}
		for _, submodule := range item.Submodules {
			submodule.ModuleID = module.ID
			if err := db.Where("module_id = ? AND key = ?", module.ID, submodule.Key).FirstOrCreate(&submodule).Error; err != nil {
				return err
			}
		}
	}

	log.Println("ERP module and submodule registry seeded.")
	return nil
}
