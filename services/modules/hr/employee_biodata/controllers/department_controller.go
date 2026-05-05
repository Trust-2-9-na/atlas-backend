package controllers

import (
	"net/http"
	"strings"

	corecontrollers "atlas-erp/services/core/controllers"
	"atlas-erp/services/core/middlewares"
	"atlas-erp/services/modules/hr/employee_biodata/models"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
)

type departmentRequest struct {
	Name      string     `json:"name"`
	Code      string     `json:"code"`
	BranchID  *uuid.UUID `json:"branch_id,omitempty"`
	ParentID  *uuid.UUID `json:"parent_id,omitempty"`
	ManagerID *uuid.UUID `json:"manager_id,omitempty"`
	IsActive  *bool      `json:"is_active,omitempty"`
}

func (c Construct) ListDepartments(w http.ResponseWriter, r *http.Request) {
	tenantID := middlewares.GetTenantID(r)
	if tenantID == uuid.Nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "tenant context missing")
		return
	}

	query := c.DB.Where("tenant_id = ?", tenantID)
	if active := strings.TrimSpace(r.URL.Query().Get("is_active")); active != "" {
		query = query.Where("is_active = ?", active == "true")
	}
	if search := strings.TrimSpace(r.URL.Query().Get("search")); search != "" {
		like := "%" + strings.ToLower(search) + "%"
		query = query.Where("LOWER(name) LIKE ? OR LOWER(code) LIKE ?", like, like)
	}
	if branchID := strings.TrimSpace(r.URL.Query().Get("branch_id")); branchID != "" {
		parsed, err := uuid.Parse(branchID)
		if err != nil {
			corecontrollers.WriteError(w, http.StatusBadRequest, "invalid branch_id")
			return
		}
		query = query.Where("(branch_id IS NULL OR branch_id = ?)", parsed)
	}

	var departments []models.Department
	if err := query.Order("name ASC").Find(&departments).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to list departments")
		return
	}

	corecontrollers.WriteJSON(w, http.StatusOK, departments)
}

func (c Construct) CreateDepartment(w http.ResponseWriter, r *http.Request) {
	tenantID := middlewares.GetTenantID(r)
	if tenantID == uuid.Nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "tenant context missing")
		return
	}

	var req departmentRequest
	if !corecontrollers.DecodeJSON(r, &req) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if !c.validateDepartmentRequest(w, tenantID, uuid.Nil, req) {
		return
	}

	department := models.Department{
		TenantID:  tenantID,
		Name:      strings.TrimSpace(req.Name),
		Code:      strings.TrimSpace(req.Code),
		BranchID:  req.BranchID,
		ParentID:  req.ParentID,
		ManagerID: req.ManagerID,
		IsActive:  boolDefault(req.IsActive, true),
	}
	if err := c.DB.Create(&department).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "failed to create department: "+err.Error())
		return
	}

	corecontrollers.WriteJSON(w, http.StatusCreated, department)
}

func (c Construct) GetDepartment(w http.ResponseWriter, r *http.Request) {
	department, ok := c.departmentFromRequest(w, r)
	if !ok {
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, department)
}

func (c Construct) UpdateDepartment(w http.ResponseWriter, r *http.Request) {
	department, ok := c.departmentFromRequest(w, r)
	if !ok {
		return
	}

	var req departmentRequest
	if !corecontrollers.DecodeJSON(r, &req) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if !c.validateDepartmentRequest(w, department.TenantID, department.ID, req) {
		return
	}

	updates := map[string]any{
		"name":       strings.TrimSpace(req.Name),
		"code":       strings.TrimSpace(req.Code),
		"branch_id":  req.BranchID,
		"parent_id":  req.ParentID,
		"manager_id": req.ManagerID,
	}
	if req.IsActive != nil {
		updates["is_active"] = *req.IsActive
	}

	if err := c.DB.Model(&department).Updates(updates).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "failed to update department: "+err.Error())
		return
	}
	if err := c.DB.First(&department, "id = ?", department.ID).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to reload department")
		return
	}

	corecontrollers.WriteJSON(w, http.StatusOK, department)
}

func (c Construct) DeleteDepartment(w http.ResponseWriter, r *http.Request) {
	department, ok := c.departmentFromRequest(w, r)
	if !ok {
		return
	}

	if c.departmentHasEmployees(department.TenantID, department.ID) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "department has employees; deactivate it instead")
		return
	}
	if err := c.DB.Delete(&department).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to delete department")
		return
	}

	corecontrollers.WriteJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (c Construct) departmentFromRequest(w http.ResponseWriter, r *http.Request) (models.Department, bool) {
	tenantID := middlewares.GetTenantID(r)
	if tenantID == uuid.Nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "tenant context missing")
		return models.Department{}, false
	}
	id, err := uuid.Parse(mux.Vars(r)["id"])
	if err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid department id")
		return models.Department{}, false
	}

	var department models.Department
	if err := c.DB.Where("tenant_id = ? AND id = ?", tenantID, id).First(&department).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusNotFound, "department not found")
		return models.Department{}, false
	}
	return department, true
}

func (c Construct) validateDepartmentRequest(w http.ResponseWriter, tenantID, departmentID uuid.UUID, req departmentRequest) bool {
	if strings.TrimSpace(req.Name) == "" {
		corecontrollers.WriteError(w, http.StatusBadRequest, "name is required")
		return false
	}
	if req.BranchID != nil && !c.branchExists(tenantID, *req.BranchID) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "branch not found")
		return false
	}
	if req.ParentID != nil {
		if *req.ParentID == departmentID {
			corecontrollers.WriteError(w, http.StatusBadRequest, "department cannot be its own parent")
			return false
		}
		var parent models.Department
		if err := c.DB.Where("tenant_id = ? AND id = ?", tenantID, *req.ParentID).First(&parent).Error; err != nil {
			corecontrollers.WriteError(w, http.StatusBadRequest, "parent department not found")
			return false
		}
		if parent.BranchID != nil {
			if req.BranchID == nil || *req.BranchID != *parent.BranchID {
				corecontrollers.WriteError(w, http.StatusBadRequest, "branch_id must match the parent department's branch")
				return false
			}
		}
	}
	if req.ManagerID != nil && !c.employeeExists(tenantID, *req.ManagerID) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "manager employee not found")
		return false
	}
	return true
}

func (c Construct) departmentHasEmployees(tenantID, departmentID uuid.UUID) bool {
	var count int64
	c.DB.Model(&models.Employee{}).Where("tenant_id = ? AND department_id = ?", tenantID, departmentID).Count(&count)
	return count > 0
}
