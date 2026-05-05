package controllers

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	corecontrollers "atlas-erp/services/core/controllers"
	"atlas-erp/services/core/middlewares"
	employeemodels "atlas-erp/services/modules/hr/employee_biodata/models"
	"atlas-erp/services/modules/hr/hraccess"
	"atlas-erp/services/modules/hr/leave_management/models"

	"github.com/google/uuid"
)

type leaveBalanceRequest struct {
	EmployeeID       uuid.UUID `json:"employee_id"`
	LeaveTypeID      uuid.UUID `json:"leave_type_id"`
	Year             int       `json:"year"`
	EntitledDays     float64   `json:"entitled_days"`
	UsedDays         float64   `json:"used_days"`
	PendingDays      float64   `json:"pending_days"`
	CarryForwardDays float64   `json:"carry_forward_days"`
}

func (c Construct) ListLeaveBalances(w http.ResponseWriter, r *http.Request) {
	tenantID := middlewares.GetTenantID(r)
	if tenantID == uuid.Nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "tenant context missing")
		return
	}
	query := c.DB.Where("tenant_id = ?", tenantID)
	if !middlewares.TenantHRStaffFromClaims(middlewares.GetUserClaims(r)) {
		userUUID, err := uuid.Parse(middlewares.GetUserUUID(r))
		if err != nil {
			corecontrollers.WriteError(w, http.StatusForbidden, "access denied")
			return
		}
		empID, ok := hraccess.EmployeeUUIDForUser(c.DB, tenantID, userUUID)
		if !ok {
			corecontrollers.WriteError(w, http.StatusForbidden, "employee profile required")
			return
		}
		query = query.Where("employee_id = ?", empID)
	} else if employeeID := strings.TrimSpace(r.URL.Query().Get("employee_id")); employeeID != "" {
		if parsed, err := uuid.Parse(employeeID); err == nil {
			query = query.Where("employee_id = ?", parsed)
		}
	}
	if leaveTypeID := strings.TrimSpace(r.URL.Query().Get("leave_type_id")); leaveTypeID != "" {
		if parsed, err := uuid.Parse(leaveTypeID); err == nil {
			query = query.Where("leave_type_id = ?", parsed)
		}
	}
	if year := strings.TrimSpace(r.URL.Query().Get("year")); year != "" {
		if parsed, err := strconv.Atoi(year); err == nil {
			query = query.Where("year = ?", parsed)
		}
	}
	var rows []models.LeaveBalance
	if err := query.Order("year DESC, created_at DESC").Find(&rows).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to list leave balances")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, rows)
}

func (c Construct) UpsertLeaveBalance(w http.ResponseWriter, r *http.Request) {
	if !middlewares.TenantHRStaffFromClaims(middlewares.GetUserClaims(r)) {
		corecontrollers.WriteError(w, http.StatusForbidden, "HR or tenant administrator access required")
		return
	}
	tenantID := middlewares.GetTenantID(r)
	if tenantID == uuid.Nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "tenant context missing")
		return
	}
	var req leaveBalanceRequest
	if !corecontrollers.DecodeJSON(r, &req) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if !c.employeeExists(tenantID, req.EmployeeID) || !c.leaveTypeExists(tenantID, req.LeaveTypeID) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "employee or leave type not found")
		return
	}
	if req.Year == 0 {
		req.Year = time.Now().Year()
	}
	if req.EntitledDays < 0 || req.UsedDays < 0 || req.PendingDays < 0 || req.CarryForwardDays < 0 {
		corecontrollers.WriteError(w, http.StatusBadRequest, "balance values cannot be negative")
		return
	}
	balance := models.LeaveBalance{
		TenantID:         tenantID,
		EmployeeID:       req.EmployeeID,
		LeaveTypeID:      req.LeaveTypeID,
		Year:             req.Year,
		EntitledDays:     req.EntitledDays,
		UsedDays:         req.UsedDays,
		PendingDays:      req.PendingDays,
		CarryForwardDays: req.CarryForwardDays,
		LastUpdatedAt:    time.Now().UTC(),
	}
	if err := c.DB.Where("tenant_id = ? AND employee_id = ? AND leave_type_id = ? AND year = ?", tenantID, req.EmployeeID, req.LeaveTypeID, req.Year).Assign(balance).FirstOrCreate(&balance).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to save leave balance")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, balance)
}

func (c Construct) employeeExists(tenantID, employeeID uuid.UUID) bool {
	var count int64
	c.DB.Model(&employeemodels.Employee{}).Where("tenant_id = ? AND id = ?", tenantID, employeeID).Count(&count)
	return count > 0
}

func (c Construct) leaveTypeExists(tenantID, leaveTypeID uuid.UUID) bool {
	var count int64
	c.DB.Model(&models.LeaveType{}).Where("tenant_id = ? AND id = ?", tenantID, leaveTypeID).Count(&count)
	return count > 0
}
