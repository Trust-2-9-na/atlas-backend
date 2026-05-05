package controllers

import (
	"net/http"
	"strings"

	corecontrollers "atlas-erp/services/core/controllers"
	"atlas-erp/services/modules/hr/payroll/models"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
)

type payrollPeriodRequest struct {
	Name      string `json:"name"`
	Code      string `json:"code"`
	StartDate string `json:"start_date"`
	EndDate   string `json:"end_date"`
	PayDate   string `json:"pay_date"`
	Status    string `json:"status"`
	IsActive  *bool  `json:"is_active,omitempty"`
}

func (c Construct) ListPayrollPeriods(w http.ResponseWriter, r *http.Request) {
	tid, ok := tenantFromRequest(w, r)
	if !ok {
		return
	}
	q := c.DB.Where("tenant_id = ?", tid)
	if st := strings.TrimSpace(r.URL.Query().Get("status")); st != "" {
		q = q.Where("status = ?", st)
	}
	var rows []models.PayrollPeriod
	if err := q.Order("start_date DESC").Find(&rows).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to list payroll periods")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, rows)
}

func (c Construct) CreatePayrollPeriod(w http.ResponseWriter, r *http.Request) {
	tid, ok := tenantFromRequest(w, r)
	if !ok {
		return
	}
	var req payrollPeriodRequest
	if !corecontrollers.DecodeJSON(r, &req) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if strings.TrimSpace(req.Name) == "" || strings.TrimSpace(req.Code) == "" {
		corecontrollers.WriteError(w, http.StatusBadRequest, "name and code are required")
		return
	}
	start, ok := parseDateYMD(req.StartDate)
	if !ok {
		corecontrollers.WriteError(w, http.StatusBadRequest, "start_date is required (YYYY-MM-DD)")
		return
	}
	end, ok := parseDateYMD(req.EndDate)
	if !ok {
		corecontrollers.WriteError(w, http.StatusBadRequest, "end_date is required (YYYY-MM-DD)")
		return
	}
	if end.Before(start) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "end_date must be on or after start_date")
		return
	}
	payDate, ok := parseOptionalDateYMD(w, req.PayDate)
	if !ok {
		return
	}
	row := models.PayrollPeriod{
		TenantID:  tid,
		Name:      strings.TrimSpace(req.Name),
		Code:      strings.TrimSpace(req.Code),
		StartDate: start,
		EndDate:   end,
		PayDate:   payDate,
		Status:    models.PayrollPeriodStatusOpen,
		IsActive:  true,
	}
	if req.Status != "" {
		row.Status = models.PayrollPeriodStatus(req.Status)
	}
	if req.IsActive != nil {
		row.IsActive = *req.IsActive
	}
	if err := c.DB.Create(&row).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "failed to create period: "+err.Error())
		return
	}
	c.payrollAudit(tid, "payroll_period", &row.ID, "Created", "", string(row.Status), "", userIDPtr(r))
	corecontrollers.WriteJSON(w, http.StatusCreated, row)
}

func (c Construct) GetPayrollPeriod(w http.ResponseWriter, r *http.Request) {
	row, ok := c.payrollPeriodFromPath(w, r)
	if !ok {
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, row)
}

func (c Construct) UpdatePayrollPeriod(w http.ResponseWriter, r *http.Request) {
	prev, ok := c.payrollPeriodFromPath(w, r)
	if !ok {
		return
	}
	if prev.Status == models.PayrollPeriodStatusClosed {
		corecontrollers.WriteError(w, http.StatusBadRequest, "closed payroll periods cannot be modified")
		return
	}
	var req payrollPeriodRequest
	if !corecontrollers.DecodeJSON(r, &req) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	oldStatus := string(prev.Status)
	updates := map[string]any{}
	if strings.TrimSpace(req.Name) != "" {
		updates["name"] = strings.TrimSpace(req.Name)
	}
	if strings.TrimSpace(req.Code) != "" {
		updates["code"] = strings.TrimSpace(req.Code)
	}
	if strings.TrimSpace(req.StartDate) != "" {
		t, ok := parseDateYMD(req.StartDate)
		if !ok {
			corecontrollers.WriteError(w, http.StatusBadRequest, "start_date must be YYYY-MM-DD")
			return
		}
		updates["start_date"] = t
	}
	if strings.TrimSpace(req.EndDate) != "" {
		t, ok := parseDateYMD(req.EndDate)
		if !ok {
			corecontrollers.WriteError(w, http.StatusBadRequest, "end_date must be YYYY-MM-DD")
			return
		}
		updates["end_date"] = t
	}
	if strings.TrimSpace(req.PayDate) != "" {
		pd, ok := parseOptionalDateYMD(w, req.PayDate)
		if !ok {
			return
		}
		if pd == nil {
			updates["pay_date"] = nil
		} else {
			updates["pay_date"] = pd
		}
	}
	if req.Status != "" {
		updates["status"] = models.PayrollPeriodStatus(req.Status)
	}
	if req.IsActive != nil {
		updates["is_active"] = *req.IsActive
	}
	if prev.Status == models.PayrollPeriodStatusLocked {
		delete(updates, "start_date")
		delete(updates, "end_date")
		delete(updates, "code")
	}
	if _, ok := updates["start_date"]; ok {
		if c.periodHasBlockingRuns(prev.ID) {
			corecontrollers.WriteError(w, http.StatusBadRequest, "cannot change period start date while a submitted or approved payroll run exists")
			return
		}
	}
	if _, ok := updates["end_date"]; ok {
		if c.periodHasBlockingRuns(prev.ID) {
			corecontrollers.WriteError(w, http.StatusBadRequest, "cannot change period end date while a submitted or approved payroll run exists")
			return
		}
	}
	if _, ok := updates["code"]; ok {
		if c.periodHasBlockingRuns(prev.ID) {
			corecontrollers.WriteError(w, http.StatusBadRequest, "cannot change period code while a submitted or approved payroll run exists")
			return
		}
	}
	if len(updates) == 0 {
		corecontrollers.WriteError(w, http.StatusBadRequest, "no fields to update")
		return
	}
	if err := c.DB.Model(&prev).Updates(updates).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "failed to update period: "+err.Error())
		return
	}
	c.DB.First(&prev, "id = ?", prev.ID)
	c.payrollAudit(prev.TenantID, "payroll_period", &prev.ID, "Updated", oldStatus, string(prev.Status), "", userIDPtr(r))
	corecontrollers.WriteJSON(w, http.StatusOK, prev)
}

func (c Construct) payrollPeriodFromPath(w http.ResponseWriter, r *http.Request) (models.PayrollPeriod, bool) {
	tid, ok := tenantFromRequest(w, r)
	if !ok {
		return models.PayrollPeriod{}, false
	}
	id, err := uuid.Parse(mux.Vars(r)["id"])
	if err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid period id")
		return models.PayrollPeriod{}, false
	}
	var row models.PayrollPeriod
	if err := c.DB.Where("tenant_id = ? AND id = ?", tid, id).First(&row).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusNotFound, "period not found")
		return models.PayrollPeriod{}, false
	}
	return row, true
}

func (c Construct) periodHasBlockingRuns(periodID uuid.UUID) bool {
	var n int64
	c.DB.Model(&models.PayrollRun{}).
		Where("period_id = ? AND status NOT IN ?", periodID, []models.PayrollRunStatus{
			models.PayrollRunStatusDraft,
			models.PayrollRunStatusCancelled,
		}).Count(&n)
	return n > 0
}
