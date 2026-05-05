package controllers

import (
	"net/http"
	"strings"
	"time"

	corecontrollers "atlas-erp/services/core/controllers"
	"atlas-erp/services/core/middlewares"
	attendancemodels "atlas-erp/services/modules/hr/attendance/models"
	"atlas-erp/services/modules/hr/hraccess"
	"atlas-erp/services/modules/hr/leave_management/models"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
	"gorm.io/gorm"
)

type leaveRequestBody struct {
	EmployeeID    uuid.UUID `json:"employee_id"`
	LeaveTypeID   uuid.UUID `json:"leave_type_id"`
	StartDate     string    `json:"start_date"`
	EndDate       string    `json:"end_date"`
	TotalDays     float64   `json:"total_days"`
	Reason        string    `json:"reason"`
	IsHalfDay     bool      `json:"is_half_day"`
	HalfDayType   string    `json:"half_day_type"`
	Notes         string    `json:"notes"`
	AttachmentURL string    `json:"attachment_url"`
}

type leaveDecisionRequest struct {
	Reason string `json:"reason"`
	Notes  string `json:"notes"`
}

func (c Construct) ListLeaveRequests(w http.ResponseWriter, r *http.Request) {
	tenantID := middlewares.GetTenantID(r)
	if tenantID == uuid.Nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "tenant context missing")
		return
	}
	query := c.leaveRequestQuery(r, tenantID)
	claims := middlewares.GetUserClaims(r)
	if middlewares.TenantHRStaffFromClaims(claims) {
		// see all tenant requests for full HR admins
	} else if claims != nil && claims.HasEffectivePermission("hr.leave.approve_team") {
		userUUID, err := uuid.Parse(middlewares.GetUserUUID(r))
		if err != nil {
			corecontrollers.WriteError(w, http.StatusForbidden, "access denied")
			return
		}
		mgrEmp, okMgr := hraccess.EmployeeUUIDForUser(c.DB, tenantID, userUUID)
		if !okMgr {
			corecontrollers.WriteError(w, http.StatusForbidden, "employee profile required")
			return
		}
		reports := hraccess.DirectReportEmployeeUUIDs(c.DB, tenantID, mgrEmp)
		ids := make([]uuid.UUID, 0, len(reports)+1)
		ids = append(ids, mgrEmp)
		ids = append(ids, reports...)
		query = query.Where("employee_id IN ?", ids)
	} else {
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
	}
	var rows []models.LeaveRequest
	if err := query.Order("created_at DESC").Find(&rows).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to list leave requests")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, rows)
}

func (c Construct) CreateLeaveRequest(w http.ResponseWriter, r *http.Request) {
	tenantID := middlewares.GetTenantID(r)
	appliedBy, _ := uuid.Parse(middlewares.GetUserUUID(r))
	if tenantID == uuid.Nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "tenant context missing")
		return
	}
	var forceEmp *uuid.UUID
	if !middlewares.TenantHRStaffFromClaims(middlewares.GetUserClaims(r)) {
		empID, okEmp := hraccess.EmployeeUUIDForUser(c.DB, tenantID, appliedBy)
		if !okEmp {
			corecontrollers.WriteError(w, http.StatusForbidden, "employee profile required")
			return
		}
		forceEmp = &empID
	}
	row, ok := c.leaveRequestFromBody(w, r, tenantID, forceEmp)
	if !ok {
		return
	}
	row.AppliedBy = &appliedBy
	if row.Status == "" {
		row.Status = models.LeaveRequestStatusPending
	}
	if err := c.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&row).Error; err != nil {
			return err
		}
		if err := c.updatePendingBalance(tx, row, row.TotalDays); err != nil {
			return err
		}
		return c.createLeaveAudit(tx, row, "", string(row.Status), "Created", "")
	}); err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to create leave request")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusCreated, row)
}

func (c Construct) GetLeaveRequest(w http.ResponseWriter, r *http.Request) {
	row, ok := c.leaveRequestFromRequest(w, r)
	if !ok {
		return
	}
	claims := middlewares.GetUserClaims(r)
	tenantID := middlewares.GetTenantID(r)
	if middlewares.TenantHRStaffFromClaims(claims) {
		corecontrollers.WriteJSON(w, http.StatusOK, row)
		return
	}
	userUUID, err := uuid.Parse(middlewares.GetUserUUID(r))
	if err != nil {
		corecontrollers.WriteError(w, http.StatusForbidden, "access denied")
		return
	}
	selfEmpID, okSelf := hraccess.EmployeeUUIDForUser(c.DB, tenantID, userUUID)
	if !okSelf {
		corecontrollers.WriteError(w, http.StatusForbidden, "employee profile required")
		return
	}
	if row.EmployeeID == selfEmpID {
		corecontrollers.WriteJSON(w, http.StatusOK, row)
		return
	}
	if claims != nil && claims.HasEffectivePermission("hr.leave.approve_team") &&
		hraccess.CanApproveLeaveAsDelegate(c.DB, tenantID, userUUID, row.EmployeeID) {
		corecontrollers.WriteJSON(w, http.StatusOK, row)
		return
	}
	corecontrollers.WriteError(w, http.StatusForbidden, "access denied")
}

func (c Construct) CancelLeaveRequest(w http.ResponseWriter, r *http.Request) {
	c.decideLeaveRequest(w, r, models.LeaveRequestStatusCancelled)
}

func (c Construct) ApproveLeaveRequest(w http.ResponseWriter, r *http.Request) {
	c.decideLeaveRequest(w, r, models.LeaveRequestStatusApproved)
}

func (c Construct) RejectLeaveRequest(w http.ResponseWriter, r *http.Request) {
	c.decideLeaveRequest(w, r, models.LeaveRequestStatusRejected)
}

func (c Construct) decideLeaveRequest(w http.ResponseWriter, r *http.Request, nextStatus models.LeaveRequestStatus) {
	row, ok := c.leaveRequestFromRequest(w, r)
	if !ok {
		return
	}
	claims := middlewares.GetUserClaims(r)
	isHR := middlewares.TenantHRStaffFromClaims(claims)
	if nextStatus == models.LeaveRequestStatusApproved || nextStatus == models.LeaveRequestStatusRejected {
		tenantID := middlewares.GetTenantID(r)
		actorUUID, err := uuid.Parse(middlewares.GetUserUUID(r))
		if err != nil {
			corecontrollers.WriteError(w, http.StatusForbidden, "access denied")
			return
		}
		if !isHR {
			okDelegate := claims != nil && claims.HasEffectivePermission("hr.leave.approve_team") &&
				hraccess.CanApproveLeaveAsDelegate(c.DB, tenantID, actorUUID, row.EmployeeID)
			if !okDelegate {
				corecontrollers.WriteError(w, http.StatusForbidden, "approval permission required")
				return
			}
		}
	} else if nextStatus == models.LeaveRequestStatusCancelled {
		if !isHR {
			tenantID := middlewares.GetTenantID(r)
			userUUID, err := uuid.Parse(middlewares.GetUserUUID(r))
			if err != nil {
				corecontrollers.WriteError(w, http.StatusForbidden, "access denied")
				return
			}
			empID, okEmp := hraccess.EmployeeUUIDForUser(c.DB, tenantID, userUUID)
			if !okEmp || row.EmployeeID != empID {
				corecontrollers.WriteError(w, http.StatusForbidden, "you may only cancel your own leave requests")
				return
			}
		}
	}
	if row.Status != models.LeaveRequestStatusPending {
		corecontrollers.WriteError(w, http.StatusBadRequest, "only pending leave requests can be changed")
		return
	}
	var req leaveDecisionRequest
	_ = corecontrollers.DecodeJSON(r, &req)
	actorID, _ := uuid.Parse(middlewares.GetUserUUID(r))
	oldStatus := row.Status
	now := time.Now().UTC()
	err := c.DB.Transaction(func(tx *gorm.DB) error {
		updates := map[string]any{"status": nextStatus}
		if nextStatus == models.LeaveRequestStatusApproved {
			updates["approved_by"] = actorID
			updates["approved_at"] = now
		}
		if nextStatus == models.LeaveRequestStatusRejected {
			updates["rejected_reason"] = strings.TrimSpace(req.Reason)
		}
		if err := tx.Model(&row).Updates(updates).Error; err != nil {
			return err
		}
		if err := c.updatePendingBalance(tx, row, -row.TotalDays); err != nil {
			return err
		}
		if nextStatus == models.LeaveRequestStatusApproved {
			if err := c.updateUsedBalance(tx, row, row.TotalDays); err != nil {
				return err
			}
			if err := c.markAttendanceOnLeave(tx, row); err != nil {
				return err
			}
		}
		return c.createLeaveAudit(tx, row, string(oldStatus), string(nextStatus), string(nextStatus), strings.TrimSpace(req.Notes))
	})
	if err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to update leave request")
		return
	}
	c.DB.First(&row, "id = ?", row.ID)
	corecontrollers.WriteJSON(w, http.StatusOK, row)
}

func (c Construct) ListLeaveAuditLogs(w http.ResponseWriter, r *http.Request) {
	if !middlewares.TenantHRStaffFromClaims(middlewares.GetUserClaims(r)) {
		corecontrollers.WriteError(w, http.StatusForbidden, "HR or tenant administrator access required")
		return
	}
	tenantID := middlewares.GetTenantID(r)
	if tenantID == uuid.Nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "tenant context missing")
		return
	}
	query := c.DB.Where("tenant_id = ?", tenantID)
	if requestID := strings.TrimSpace(r.URL.Query().Get("request_id")); requestID != "" {
		if parsed, err := uuid.Parse(requestID); err == nil {
			query = query.Where("request_id = ?", parsed)
		}
	}
	if employeeID := strings.TrimSpace(r.URL.Query().Get("employee_id")); employeeID != "" {
		if parsed, err := uuid.Parse(employeeID); err == nil {
			query = query.Where("employee_id = ?", parsed)
		}
	}
	var rows []models.LeaveAuditLog
	if err := query.Order("performed_at DESC").Find(&rows).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to list leave audit logs")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, rows)
}

func (c Construct) leaveRequestFromBody(w http.ResponseWriter, r *http.Request, tenantID uuid.UUID, forceEmployeeID *uuid.UUID) (models.LeaveRequest, bool) {
	var req leaveRequestBody
	if !corecontrollers.DecodeJSON(r, &req) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid request body")
		return models.LeaveRequest{}, false
	}
	if forceEmployeeID != nil {
		req.EmployeeID = *forceEmployeeID
	}
	if !c.employeeExists(tenantID, req.EmployeeID) || !c.leaveTypeExists(tenantID, req.LeaveTypeID) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "employee or leave type not found")
		return models.LeaveRequest{}, false
	}
	start, ok := parseDateOnly(w, req.StartDate, "start_date")
	if !ok {
		return models.LeaveRequest{}, false
	}
	end, ok := parseDateOnly(w, req.EndDate, "end_date")
	if !ok {
		return models.LeaveRequest{}, false
	}
	if end.Before(start) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "end_date cannot be before start_date")
		return models.LeaveRequest{}, false
	}
	totalDays := req.TotalDays
	if totalDays <= 0 {
		totalDays = end.Sub(start).Hours()/24 + 1
	}
	return models.LeaveRequest{
		TenantID:      tenantID,
		EmployeeID:    req.EmployeeID,
		LeaveTypeID:   req.LeaveTypeID,
		StartDate:     start,
		EndDate:       end,
		TotalDays:     totalDays,
		Reason:        strings.TrimSpace(req.Reason),
		Status:        models.LeaveRequestStatusPending,
		IsHalfDay:     req.IsHalfDay,
		HalfDayType:   strings.TrimSpace(req.HalfDayType),
		Notes:         strings.TrimSpace(req.Notes),
		AttachmentURL: strings.TrimSpace(req.AttachmentURL),
	}, true
}

func (c Construct) leaveRequestFromRequest(w http.ResponseWriter, r *http.Request) (models.LeaveRequest, bool) {
	tenantID := middlewares.GetTenantID(r)
	id, err := uuid.Parse(mux.Vars(r)["id"])
	if tenantID == uuid.Nil || err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid leave request id")
		return models.LeaveRequest{}, false
	}
	var row models.LeaveRequest
	if err := c.DB.Where("tenant_id = ? AND id = ?", tenantID, id).First(&row).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusNotFound, "leave request not found")
		return models.LeaveRequest{}, false
	}
	return row, true
}

func (c Construct) leaveRequestQuery(r *http.Request, tenantID uuid.UUID) *gorm.DB {
	query := c.DB.Where("tenant_id = ?", tenantID)
	if status := strings.TrimSpace(r.URL.Query().Get("status")); status != "" {
		query = query.Where("status = ?", status)
	}
	if employeeID := strings.TrimSpace(r.URL.Query().Get("employee_id")); employeeID != "" {
		if parsed, err := uuid.Parse(employeeID); err == nil {
			query = query.Where("employee_id = ?", parsed)
		}
	}
	if start := strings.TrimSpace(r.URL.Query().Get("start_date")); start != "" {
		if parsed, err := time.Parse("2006-01-02", start); err == nil {
			query = query.Where("end_date >= ?", parsed)
		}
	}
	if end := strings.TrimSpace(r.URL.Query().Get("end_date")); end != "" {
		if parsed, err := time.Parse("2006-01-02", end); err == nil {
			query = query.Where("start_date <= ?", parsed)
		}
	}
	return query
}

func (c Construct) updatePendingBalance(tx *gorm.DB, row models.LeaveRequest, delta float64) error {
	return tx.Model(&models.LeaveBalance{}).
		Where("tenant_id = ? AND employee_id = ? AND leave_type_id = ? AND year = ?", row.TenantID, row.EmployeeID, row.LeaveTypeID, row.StartDate.Year()).
		Update("pending_days", gorm.Expr("pending_days + ?", delta)).Error
}

func (c Construct) updateUsedBalance(tx *gorm.DB, row models.LeaveRequest, delta float64) error {
	return tx.Model(&models.LeaveBalance{}).
		Where("tenant_id = ? AND employee_id = ? AND leave_type_id = ? AND year = ?", row.TenantID, row.EmployeeID, row.LeaveTypeID, row.StartDate.Year()).
		Update("used_days", gorm.Expr("used_days + ?", delta)).Error
}

func (c Construct) markAttendanceOnLeave(tx *gorm.DB, row models.LeaveRequest) error {
	for day := row.StartDate; !day.After(row.EndDate); day = day.AddDate(0, 0, 1) {
		attendance := attendancemodels.EmployeeAttendance{
			TenantID:       row.TenantID,
			EmployeeID:     row.EmployeeID,
			AttendanceDate: day,
			DaySegment:     1,
			Status:         attendancemodels.AttendanceStatusOnLeave,
			ScanMethod:     "Leave",
			Notes:          "Leave request " + row.ID.String(),
		}
		if err := tx.Where("tenant_id = ? AND employee_id = ? AND attendance_date = ? AND day_segment = ?", row.TenantID, row.EmployeeID, day, 1).Assign(attendance).FirstOrCreate(&attendance).Error; err != nil {
			return err
		}
	}
	return nil
}

func (c Construct) createLeaveAudit(tx *gorm.DB, row models.LeaveRequest, oldStatus, newStatus, action, notes string) error {
	requestID := row.ID
	employeeID := row.EmployeeID
	return tx.Create(&models.LeaveAuditLog{
		TenantID:    row.TenantID,
		RequestID:   &requestID,
		EmployeeID:  &employeeID,
		Action:      action,
		OldStatus:   oldStatus,
		NewStatus:   newStatus,
		Notes:       notes,
		PerformedAt: time.Now().UTC(),
	}).Error
}

func parseDateOnly(w http.ResponseWriter, value, field string) (time.Time, bool) {
	parsed, err := time.Parse("2006-01-02", strings.TrimSpace(value))
	if err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, field+" must be YYYY-MM-DD")
		return time.Time{}, false
	}
	return parsed, true
}
