package hraccess

import (
	"github.com/google/uuid"
	"gorm.io/gorm"

	employeemodels "atlas-erp/services/modules/hr/employee_biodata/models"
)

const maxApproverDepth = 8

func CanApproveLeaveAsDelegate(db *gorm.DB, tenantID uuid.UUID, approverUserID uuid.UUID, subjectEmployeeID uuid.UUID) bool {
	approverEmp, okAp := EmployeeUUIDForUser(db, tenantID, approverUserID)
	if !okAp {
		return false
	}

	var emp employeemodels.Employee
	if err := db.Where("tenant_id = ? AND id = ?", tenantID, subjectEmployeeID).First(&emp).Error; err != nil {
		return false
	}

	if emp.ManagerID != nil && *emp.ManagerID == approverEmp {
		return true
	}
	return departmentHeadAncestor(db, tenantID, emp.DepartmentID, approverEmp)
}

func departmentHeadAncestor(db *gorm.DB, tenantID uuid.UUID, departmentID *uuid.UUID, managingEmployee uuid.UUID) bool {
	if departmentID == nil || *departmentID == uuid.Nil {
		return false
	}
	ancestors := map[uuid.UUID]bool{}
	curr := departmentID
	for depth := 0; depth < maxApproverDepth && curr != nil && *curr != uuid.Nil; depth++ {
		if ancestors[*curr] {
			break
		}
		ancestors[*curr] = true
		var dept employeemodels.Department
		if err := db.Where("tenant_id = ? AND id = ?", tenantID, *curr).First(&dept).Error; err != nil {
			break
		}
		if dept.ManagerID != nil && *dept.ManagerID == managingEmployee {
			return true
		}
		curr = dept.ParentID
	}
	return false
}

func DirectReportEmployeeUUIDs(db *gorm.DB, tenantID uuid.UUID, managerEmpID uuid.UUID) []uuid.UUID {
	var ids []uuid.UUID
	db.Model(&employeemodels.Employee{}).
		Where("tenant_id = ? AND manager_id = ?", tenantID, managerEmpID).
		Pluck("id", &ids)
	return ids
}
