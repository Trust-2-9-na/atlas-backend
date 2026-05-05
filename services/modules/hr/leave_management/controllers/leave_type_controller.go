package controllers

import (
	"net/http"
	"strings"

	corecontrollers "atlas-erp/services/core/controllers"
	"atlas-erp/services/core/middlewares"
	"atlas-erp/services/modules/hr/leave_management/models"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
)

type leaveTypeRequest struct {
	Name                  string  `json:"name"`
	Code                  string  `json:"code"`
	Description           string  `json:"description"`
	MaxDaysPerYear        float64 `json:"max_days_per_year"`
	IsPaid                *bool   `json:"is_paid,omitempty"`
	IsCarryForwardAllowed bool    `json:"is_carry_forward_allowed"`
	MaxCarryForwardDays   float64 `json:"max_carry_forward_days"`
	RequiresApproval      *bool   `json:"requires_approval,omitempty"`
	RequiresMedicalProof  bool    `json:"requires_medical_proof"`
	GenderSpecific        string  `json:"gender_specific"`
	ColorCode             string  `json:"color_code"`
	IsActive              *bool   `json:"is_active,omitempty"`
}

func (c Construct) ListLeaveTypes(w http.ResponseWriter, r *http.Request) {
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
	var rows []models.LeaveType
	if err := query.Order("name ASC").Find(&rows).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to list leave types")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, rows)
}

func (c Construct) CreateLeaveType(w http.ResponseWriter, r *http.Request) {
	if !middlewares.TenantHRStaffFromClaims(middlewares.GetUserClaims(r)) {
		corecontrollers.WriteError(w, http.StatusForbidden, "HR or tenant administrator access required")
		return
	}
	tenantID := middlewares.GetTenantID(r)
	if tenantID == uuid.Nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "tenant context missing")
		return
	}
	row, ok := c.leaveTypeFromBody(w, r)
	if !ok {
		return
	}
	row.TenantID = tenantID
	if err := c.DB.Create(&row).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "failed to create leave type: "+err.Error())
		return
	}
	corecontrollers.WriteJSON(w, http.StatusCreated, row)
}

func (c Construct) GetLeaveType(w http.ResponseWriter, r *http.Request) {
	row, ok := c.leaveTypeFromRequest(w, r)
	if !ok {
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, row)
}

func (c Construct) UpdateLeaveType(w http.ResponseWriter, r *http.Request) {
	if !middlewares.TenantHRStaffFromClaims(middlewares.GetUserClaims(r)) {
		corecontrollers.WriteError(w, http.StatusForbidden, "HR or tenant administrator access required")
		return
	}
	row, ok := c.leaveTypeFromRequest(w, r)
	if !ok {
		return
	}
	next, ok := c.leaveTypeFromBody(w, r)
	if !ok {
		return
	}
	if err := c.DB.Model(&row).Updates(next).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "failed to update leave type: "+err.Error())
		return
	}
	c.DB.First(&row, "id = ?", row.ID)
	corecontrollers.WriteJSON(w, http.StatusOK, row)
}

func (c Construct) DeleteLeaveType(w http.ResponseWriter, r *http.Request) {
	if !middlewares.TenantHRStaffFromClaims(middlewares.GetUserClaims(r)) {
		corecontrollers.WriteError(w, http.StatusForbidden, "HR or tenant administrator access required")
		return
	}
	row, ok := c.leaveTypeFromRequest(w, r)
	if !ok {
		return
	}
	var count int64
	c.DB.Model(&models.LeaveRequest{}).Where("tenant_id = ? AND leave_type_id = ?", row.TenantID, row.ID).Count(&count)
	if count > 0 {
		corecontrollers.WriteError(w, http.StatusBadRequest, "leave type has requests; deactivate it instead")
		return
	}
	if err := c.DB.Delete(&row).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to delete leave type")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (c Construct) leaveTypeFromRequest(w http.ResponseWriter, r *http.Request) (models.LeaveType, bool) {
	tenantID := middlewares.GetTenantID(r)
	id, err := uuid.Parse(mux.Vars(r)["id"])
	if tenantID == uuid.Nil || err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid leave type id")
		return models.LeaveType{}, false
	}
	var row models.LeaveType
	if err := c.DB.Where("tenant_id = ? AND id = ?", tenantID, id).First(&row).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusNotFound, "leave type not found")
		return models.LeaveType{}, false
	}
	return row, true
}

func (c Construct) leaveTypeFromBody(w http.ResponseWriter, r *http.Request) (models.LeaveType, bool) {
	var req leaveTypeRequest
	if !corecontrollers.DecodeJSON(r, &req) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid request body")
		return models.LeaveType{}, false
	}
	if strings.TrimSpace(req.Name) == "" {
		corecontrollers.WriteError(w, http.StatusBadRequest, "name is required")
		return models.LeaveType{}, false
	}
	if req.MaxDaysPerYear < 0 || req.MaxCarryForwardDays < 0 {
		corecontrollers.WriteError(w, http.StatusBadRequest, "leave days cannot be negative")
		return models.LeaveType{}, false
	}
	return models.LeaveType{
		Name:                  strings.TrimSpace(req.Name),
		Code:                  strings.TrimSpace(req.Code),
		Description:           strings.TrimSpace(req.Description),
		MaxDaysPerYear:        req.MaxDaysPerYear,
		IsPaid:                boolDefault(req.IsPaid, true),
		IsCarryForwardAllowed: req.IsCarryForwardAllowed,
		MaxCarryForwardDays:   req.MaxCarryForwardDays,
		RequiresApproval:      boolDefault(req.RequiresApproval, true),
		RequiresMedicalProof:  req.RequiresMedicalProof,
		GenderSpecific:        strings.TrimSpace(req.GenderSpecific),
		ColorCode:             strings.TrimSpace(req.ColorCode),
		IsActive:              boolDefault(req.IsActive, true),
	}, true
}

func boolDefault(value *bool, fallback bool) bool {
	if value == nil {
		return fallback
	}
	return *value
}
