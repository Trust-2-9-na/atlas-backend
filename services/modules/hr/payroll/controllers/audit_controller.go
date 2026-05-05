package controllers

import (
	"net/http"
	"strings"

	corecontrollers "atlas-erp/services/core/controllers"
	"atlas-erp/services/modules/hr/payroll/models"
)

func (c Construct) ListPayrollAuditLogs(w http.ResponseWriter, r *http.Request) {
	tid, ok := tenantFromRequest(w, r)
	if !ok {
		return
	}
	q := c.DB.Where("tenant_id = ?", tid)
	if res := strings.TrimSpace(r.URL.Query().Get("resource")); res != "" {
		q = q.Where("resource = ?", res)
	}
	var rows []models.PayrollAuditLog
	if err := q.Order("performed_at DESC").Limit(500).Find(&rows).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to list audit log")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, rows)
}
