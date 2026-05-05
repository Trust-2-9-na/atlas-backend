package controllers

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	corecontrollers "atlas-erp/services/core/controllers"
	"atlas-erp/services/core/middlewares"
	"atlas-erp/services/modules/hr/payroll/models"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
)

func (c Construct) GeneratePayslipsForRun(w http.ResponseWriter, r *http.Request) {
	run, ok := c.payrollRunFromPath(w, r)
	if !ok {
		return
	}
	if run.Status != models.PayrollRunStatusSubmitted && run.Status != models.PayrollRunStatusApproved && run.Status != models.PayrollRunStatusPaid {
		corecontrollers.WriteError(w, http.StatusBadRequest, "submit or approve the run before issuing payslips")
		return
	}
	var items []models.PayrollRunItem
	if err := c.DB.Where("tenant_id = ? AND payroll_run_id = ?", run.TenantID, run.ID).Find(&items).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to load run items")
		return
	}
	issued := 0
	now := time.Now().UTC()
	for _, it := range items {
		var exists int64
		c.DB.Model(&models.Payslip{}).Where("tenant_id = ? AND payroll_run_item_id = ?", run.TenantID, it.ID).Count(&exists)
		if exists > 0 {
			continue
		}
		num := fmt.Sprintf("PS-%s-%s", strings.TrimSpace(run.RunNumber), it.ID.String())
		ps := models.Payslip{
			TenantID:         run.TenantID,
			PayrollRunID:     run.ID,
			PayrollRunItemID: it.ID,
			EmployeeID:       it.EmployeeID,
			PayslipNumber:    num,
			GrossPay:         it.GrossPay,
			TotalDeductions:  it.TotalDeductions + it.TaxAmount,
			NetPay:           it.NetPay,
			Currency:         it.Currency,
			IssuedAt:         &now,
		}
		if err := c.DB.Create(&ps).Error; err != nil {
			corecontrollers.WriteError(w, http.StatusBadRequest, "failed to create payslip: "+err.Error())
			return
		}
		issued++
	}
	c.payrollAudit(run.TenantID, "payroll_run", &run.ID, "GeneratePayslips", "", "", fmt.Sprintf("issued=%d", issued), userIDPtr(r))
	corecontrollers.WriteJSON(w, http.StatusOK, map[string]any{"generated_count": issued, "run_id": run.ID})
}

func (c Construct) ListPayslips(w http.ResponseWriter, r *http.Request) {
	tid, ok := tenantFromRequest(w, r)
	if !ok {
		return
	}
	q := c.DB.Where("tenant_id = ?", tid)
	if rid := strings.TrimSpace(r.URL.Query().Get("payroll_run_id")); rid != "" {
		if id, err := uuid.Parse(rid); err == nil {
			q = q.Where("payroll_run_id = ?", id)
		}
	}
	if e := strings.TrimSpace(r.URL.Query().Get("employee_id")); e != "" {
		if id, err := uuid.Parse(e); err == nil {
			q = q.Where("employee_id = ?", id)
		}
	}
	var rows []models.Payslip
	if err := q.Order("issued_at DESC").Find(&rows).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to list payslips")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, rows)
}

func (c Construct) GetPayslip(w http.ResponseWriter, r *http.Request) {
	tid, ok := tenantFromRequest(w, r)
	if !ok {
		return
	}
	id, err := uuid.Parse(mux.Vars(r)["id"])
	if err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid payslip id")
		return
	}
	var row models.Payslip
	if err := c.DB.Where("tenant_id = ? AND id = ?", tid, id).First(&row).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusNotFound, "payslip not found")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, row)
}

func (c Construct) ListMyPayslips(w http.ResponseWriter, r *http.Request) {
	tid, ok := tenantFromRequest(w, r)
	if !ok {
		return
	}
	uid, err := uuid.Parse(middlewares.GetUserUUID(r))
	if err != nil || uid == uuid.Nil {
		corecontrollers.WriteError(w, http.StatusUnauthorized, "user context missing")
		return
	}
	emp, ok := c.employeeByUserID(tid, uid)
	if !ok {
		corecontrollers.WriteError(w, http.StatusForbidden, "no employee profile linked to this account")
		return
	}
	var rows []models.Payslip
	if err := c.DB.Where("tenant_id = ? AND employee_id = ?", tid, emp.ID).Order("issued_at DESC").Find(&rows).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to list payslips")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, rows)
}

func (c Construct) GetMyPayslip(w http.ResponseWriter, r *http.Request) {
	tid, ok := tenantFromRequest(w, r)
	if !ok {
		return
	}
	uid, err := uuid.Parse(middlewares.GetUserUUID(r))
	if err != nil || uid == uuid.Nil {
		corecontrollers.WriteError(w, http.StatusUnauthorized, "user context missing")
		return
	}
	emp, ok := c.employeeByUserID(tid, uid)
	if !ok {
		corecontrollers.WriteError(w, http.StatusForbidden, "no employee profile linked to this account")
		return
	}
	id, err := uuid.Parse(mux.Vars(r)["id"])
	if err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid payslip id")
		return
	}
	var row models.Payslip
	if err := c.DB.Where("tenant_id = ? AND id = ? AND employee_id = ?", tid, id, emp.ID).First(&row).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusNotFound, "payslip not found")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, row)
}
