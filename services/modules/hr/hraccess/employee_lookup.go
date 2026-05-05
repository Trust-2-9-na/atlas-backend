package hraccess

import (
	"github.com/google/uuid"
	"gorm.io/gorm"

	employeemodels "atlas-erp/services/modules/hr/employee_biodata/models"
)

// EmployeeUUIDForUser returns the tenant employee row linked to this auth user (employees.user_id).
// Uses the same resolution as employee biodata /employees/me (GORM model load), not Raw+Scan, so
// driver UUID handling matches the rest of HR self-service.
func EmployeeUUIDForUser(db *gorm.DB, tenantID, userID uuid.UUID) (uuid.UUID, bool) {
	var employee employeemodels.Employee
	if err := db.Where("tenant_id = ? AND user_id = ?", tenantID, userID).First(&employee).Error; err != nil {
		return uuid.Nil, false
	}
	if employee.ID == uuid.Nil {
		return uuid.Nil, false
	}
	return employee.ID, true
}
