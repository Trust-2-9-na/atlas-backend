package controllers

import (
	"net/http"
	"strings"

	corecontrollers "atlas-erp/services/core/controllers"
	"atlas-erp/services/modules/hr/payroll/models"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
)

type salaryComponentRequest struct {
	Name          string `json:"name"`
	Code          string `json:"code"`
	ComponentType string `json:"component_type"`
	Description   string `json:"description"`
	IsTaxable     bool   `json:"is_taxable"`
	IsRecurring   bool   `json:"is_recurring"`
	IsProrated    bool   `json:"is_prorated"`
	SortOrder     int    `json:"sort_order"`
	IsActive      *bool  `json:"is_active,omitempty"`
}

func (c Construct) ListSalaryComponents(w http.ResponseWriter, r *http.Request) {
	tid, ok := tenantFromRequest(w, r)
	if !ok {
		return
	}
	q := c.DB.Where("tenant_id = ?", tid)
	if t := strings.TrimSpace(r.URL.Query().Get("component_type")); t != "" {
		q = q.Where("component_type = ?", t)
	}
	if active := strings.TrimSpace(r.URL.Query().Get("is_active")); active != "" {
		q = q.Where("is_active = ?", active == "true")
	}
	var rows []models.SalaryComponent
	if err := q.Order("sort_order ASC, name ASC").Find(&rows).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to list salary components")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, rows)
}

func (c Construct) CreateSalaryComponent(w http.ResponseWriter, r *http.Request) {
	tid, ok := tenantFromRequest(w, r)
	if !ok {
		return
	}
	row, ok := salaryComponentFromReq(w, r, false)
	if !ok {
		return
	}
	row.TenantID = tid
	if err := c.DB.Create(&row).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "failed to create salary component: "+err.Error())
		return
	}
	corecontrollers.WriteJSON(w, http.StatusCreated, row)
}

func (c Construct) GetSalaryComponent(w http.ResponseWriter, r *http.Request) {
	row, ok := c.salaryComponentFromPath(w, r)
	if !ok {
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, row)
}

type salaryComponentPatch struct {
	Name          *string `json:"name"`
	Code          *string `json:"code"`
	ComponentType *string `json:"component_type"`
	Description   *string `json:"description"`
	IsTaxable     *bool   `json:"is_taxable"`
	IsRecurring   *bool   `json:"is_recurring"`
	IsProrated    *bool   `json:"is_prorated"`
	SortOrder     *int    `json:"sort_order"`
	IsActive      *bool   `json:"is_active"`
}

func (c Construct) UpdateSalaryComponent(w http.ResponseWriter, r *http.Request) {
	prev, ok := c.salaryComponentFromPath(w, r)
	if !ok {
		return
	}
	var req salaryComponentPatch
	if !corecontrollers.DecodeJSON(r, &req) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	u := map[string]any{}
	if req.Name != nil {
		u["name"] = strings.TrimSpace(*req.Name)
	}
	if req.Code != nil {
		u["code"] = strings.TrimSpace(*req.Code)
	}
	if req.ComponentType != nil {
		u["component_type"] = models.PayrollComponentType(strings.TrimSpace(*req.ComponentType))
	}
	if req.Description != nil {
		u["description"] = strings.TrimSpace(*req.Description)
	}
	if req.IsTaxable != nil {
		u["is_taxable"] = *req.IsTaxable
	}
	if req.IsRecurring != nil {
		u["is_recurring"] = *req.IsRecurring
	}
	if req.IsProrated != nil {
		u["is_prorated"] = *req.IsProrated
	}
	if req.SortOrder != nil {
		u["sort_order"] = *req.SortOrder
	}
	if req.IsActive != nil {
		u["is_active"] = *req.IsActive
	}
	if len(u) == 0 {
		corecontrollers.WriteError(w, http.StatusBadRequest, "no fields to update")
		return
	}
	if err := c.DB.Model(&prev).Updates(u).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "failed to update: "+err.Error())
		return
	}
	c.DB.First(&prev, "id = ?", prev.ID)
	corecontrollers.WriteJSON(w, http.StatusOK, prev)
}

func (c Construct) DeleteSalaryComponent(w http.ResponseWriter, r *http.Request) {
	row, ok := c.salaryComponentFromPath(w, r)
	if !ok {
		return
	}
	var n int64
	c.DB.Model(&models.EmployeeCompensationComponent{}).Where("tenant_id = ? AND salary_component_id = ?", row.TenantID, row.ID).Count(&n)
	if n > 0 {
		corecontrollers.WriteError(w, http.StatusBadRequest, "component is in use; deactivate instead")
		return
	}
	if err := c.DB.Delete(&row).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to delete")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (c Construct) salaryComponentFromPath(w http.ResponseWriter, r *http.Request) (models.SalaryComponent, bool) {
	tid, ok := tenantFromRequest(w, r)
	if !ok {
		return models.SalaryComponent{}, false
	}
	id, err := uuid.Parse(mux.Vars(r)["id"])
	if err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid id")
		return models.SalaryComponent{}, false
	}
	var row models.SalaryComponent
	if err := c.DB.Where("tenant_id = ? AND id = ?", tid, id).First(&row).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusNotFound, "salary component not found")
		return models.SalaryComponent{}, false
	}
	return row, true
}

func salaryComponentFromReq(w http.ResponseWriter, r *http.Request, _ bool) (models.SalaryComponent, bool) {
	var req salaryComponentRequest
	if !corecontrollers.DecodeJSON(r, &req) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid request body")
		return models.SalaryComponent{}, false
	}
	if strings.TrimSpace(req.Name) == "" || strings.TrimSpace(req.Code) == "" {
		corecontrollers.WriteError(w, http.StatusBadRequest, "name and code are required")
		return models.SalaryComponent{}, false
	}
	if strings.TrimSpace(req.ComponentType) == "" {
		corecontrollers.WriteError(w, http.StatusBadRequest, "component_type is required")
		return models.SalaryComponent{}, false
	}
	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}
	return models.SalaryComponent{
		Name:          strings.TrimSpace(req.Name),
		Code:          strings.TrimSpace(req.Code),
		ComponentType: models.PayrollComponentType(req.ComponentType),
		Description:   strings.TrimSpace(req.Description),
		IsTaxable:     req.IsTaxable,
		IsRecurring:   req.IsRecurring,
		IsProrated:    req.IsProrated,
		SortOrder:     req.SortOrder,
		IsActive:      isActive,
	}, true
}
