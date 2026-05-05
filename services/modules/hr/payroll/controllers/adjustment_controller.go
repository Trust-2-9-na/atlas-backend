package controllers

import (
	"net/http"
	"strings"
	"time"

	corecontrollers "atlas-erp/services/core/controllers"
	"atlas-erp/services/modules/hr/payroll/models"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
)

type payrollAdjustmentRequest struct {
	EmployeeID        uuid.UUID  `json:"employee_id"`
	PeriodID          uuid.UUID  `json:"period_id"`
	SalaryComponentID *uuid.UUID `json:"salary_component_id,omitempty"`
	AdjustmentType    string     `json:"adjustment_type"`
	Amount            float64    `json:"amount"`
	Reason            string     `json:"reason"`
	Status            string     `json:"status"`
}

func (c Construct) ListPayrollAdjustments(w http.ResponseWriter, r *http.Request) {
	tid, ok := tenantFromRequest(w, r)
	if !ok {
		return
	}
	q := c.DB.Where("tenant_id = ?", tid)
	if e := strings.TrimSpace(r.URL.Query().Get("employee_id")); e != "" {
		if id, err := uuid.Parse(e); err == nil {
			q = q.Where("employee_id = ?", id)
		}
	}
	if p := strings.TrimSpace(r.URL.Query().Get("period_id")); p != "" {
		if id, err := uuid.Parse(p); err == nil {
			q = q.Where("period_id = ?", id)
		}
	}
	if st := strings.TrimSpace(r.URL.Query().Get("status")); st != "" {
		q = q.Where("status = ?", st)
	}
	var rows []models.PayrollAdjustment
	if err := q.Order("created_at DESC").Find(&rows).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to list adjustments")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, rows)
}

func (c Construct) CreatePayrollAdjustment(w http.ResponseWriter, r *http.Request) {
	tid, ok := tenantFromRequest(w, r)
	if !ok {
		return
	}
	var req payrollAdjustmentRequest
	if !corecontrollers.DecodeJSON(r, &req) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.EmployeeID == uuid.Nil || !c.employeeExists(tid, req.EmployeeID) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "valid employee_id is required")
		return
	}
	if req.PeriodID == uuid.Nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "period_id is required")
		return
	}
	var period models.PayrollPeriod
	if err := c.DB.Where("tenant_id = ? AND id = ?", tid, req.PeriodID).First(&period).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "period not found")
		return
	}
	if req.SalaryComponentID != nil && !c.salaryComponentOwned(tid, *req.SalaryComponentID) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "salary_component_id not found")
		return
	}
	if strings.TrimSpace(req.AdjustmentType) == "" {
		corecontrollers.WriteError(w, http.StatusBadRequest, "adjustment_type is required")
		return
	}
	row := models.PayrollAdjustment{
		TenantID:          tid,
		EmployeeID:        req.EmployeeID,
		PeriodID:          req.PeriodID,
		SalaryComponentID: req.SalaryComponentID,
		AdjustmentType:    strings.TrimSpace(req.AdjustmentType),
		Amount:            req.Amount,
		Reason:            strings.TrimSpace(req.Reason),
		Status:            stringDefault(req.Status, "Pending"),
	}
	if err := c.DB.Create(&row).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "failed to create adjustment: "+err.Error())
		return
	}
	corecontrollers.WriteJSON(w, http.StatusCreated, row)
}

func (c Construct) ApprovePayrollAdjustment(w http.ResponseWriter, r *http.Request) {
	tid, ok := tenantFromRequest(w, r)
	if !ok {
		return
	}
	id, err := uuid.Parse(mux.Vars(r)["id"])
	if err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid adjustment id")
		return
	}
	var row models.PayrollAdjustment
	if err := c.DB.Where("tenant_id = ? AND id = ?", tid, id).First(&row).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusNotFound, "adjustment not found")
		return
	}
	if row.Status != "Pending" {
		corecontrollers.WriteError(w, http.StatusBadRequest, "only pending adjustments can be approved")
		return
	}
	now := time.Now().UTC()
	actor := userIDPtr(r)
	if err := c.DB.Model(&row).Updates(map[string]any{
		"status":      "Approved",
		"approved_by": actor,
		"approved_at": now,
	}).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to approve")
		return
	}
	c.DB.First(&row, "id = ?", row.ID)
	c.payrollAudit(tid, "payroll_adjustment", &row.ID, "Approved", "Pending", row.Status, "", actor)
	corecontrollers.WriteJSON(w, http.StatusOK, row)
}
