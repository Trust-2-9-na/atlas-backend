package controllers

import (
	"bytes"
	"encoding/csv"
	"net/http"
	"strconv"
	"sync"
	"time"

	corecontrollers "atlas-erp/services/core/controllers"
	"atlas-erp/services/core/middlewares"
	"atlas-erp/services/modules/hr/leave_management/models"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

func (c Construct) LeaveSummaryReport(w http.ResponseWriter, r *http.Request) {
	if !middlewares.TenantHRStaffFromClaims(middlewares.GetUserClaims(r)) {
		corecontrollers.WriteError(w, http.StatusForbidden, "HR or tenant administrator access required")
		return
	}
	tenantID := middlewares.GetTenantID(r)
	if tenantID == uuid.Nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "tenant context missing")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, c.leaveSummary(r, tenantID))
}

func (c Construct) ExportLeaveRequests(w http.ResponseWriter, r *http.Request) {
	if !middlewares.TenantHRStaffFromClaims(middlewares.GetUserClaims(r)) {
		corecontrollers.WriteError(w, http.StatusForbidden, "HR or tenant administrator access required")
		return
	}
	tenantID := middlewares.GetTenantID(r)
	if tenantID == uuid.Nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "tenant context missing")
		return
	}
	var rows []models.LeaveRequest
	if err := c.leaveRequestQuery(r, tenantID).Order("created_at DESC").Find(&rows).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to export leave requests")
		return
	}
	var buf bytes.Buffer
	writer := csv.NewWriter(&buf)
	_ = writer.Write([]string{"employee_id", "leave_type_id", "start_date", "end_date", "total_days", "status", "reason"})
	for _, row := range rows {
		_ = writer.Write([]string{
			row.EmployeeID.String(),
			row.LeaveTypeID.String(),
			row.StartDate.Format("2006-01-02"),
			row.EndDate.Format("2006-01-02"),
			strconv.FormatFloat(row.TotalDays, 'f', 2, 64),
			string(row.Status),
			row.Reason,
		})
	}
	writer.Flush()
	writeCSV(w, "leave-requests.csv", buf.Bytes())
}

func (c Construct) ExportLeaveSummary(w http.ResponseWriter, r *http.Request) {
	if !middlewares.TenantHRStaffFromClaims(middlewares.GetUserClaims(r)) {
		corecontrollers.WriteError(w, http.StatusForbidden, "HR or tenant administrator access required")
		return
	}
	tenantID := middlewares.GetTenantID(r)
	if tenantID == uuid.Nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "tenant context missing")
		return
	}
	summary := c.leaveSummary(r, tenantID)
	var buf bytes.Buffer
	writer := csv.NewWriter(&buf)
	_ = writer.Write([]string{"metric", "value"})
	for key, value := range summary {
		_ = writer.Write([]string{key, strconv.FormatInt(value, 10)})
	}
	writer.Flush()
	writeCSV(w, "leave-summary.csv", buf.Bytes())
}

func (c Construct) leaveSummary(r *http.Request, tenantID uuid.UUID) map[string]int64 {
	result := map[string]int64{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	count := func(key string, query *gorm.DB) {
		defer wg.Done()
		var value int64
		query.Count(&value)
		mu.Lock()
		result[key] = value
		mu.Unlock()
	}
	wg.Add(5)
	go count("requests", c.leaveRequestQuery(r, tenantID).Model(&models.LeaveRequest{}))
	go count("pending", c.leaveRequestQuery(r, tenantID).Model(&models.LeaveRequest{}).Where("status = ?", models.LeaveRequestStatusPending))
	go count("approved", c.leaveRequestQuery(r, tenantID).Model(&models.LeaveRequest{}).Where("status = ?", models.LeaveRequestStatusApproved))
	go count("rejected", c.leaveRequestQuery(r, tenantID).Model(&models.LeaveRequest{}).Where("status = ?", models.LeaveRequestStatusRejected))
	go count("cancelled", c.leaveRequestQuery(r, tenantID).Model(&models.LeaveRequest{}).Where("status = ?", models.LeaveRequestStatusCancelled))
	wg.Wait()
	return result
}

func writeCSV(w http.ResponseWriter, filename string, body []byte) {
	w.Header().Set("Content-Type", "text/csv")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

func dateOrNow(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.Format("2006-01-02")
}
