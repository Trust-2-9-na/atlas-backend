package routes

import (
	"net/http"

	"atlas-erp/services/modules/hr/leave_management/controllers"

	"github.com/gorilla/mux"
	"gorm.io/gorm"
)

func RegisterRoutes(router *mux.Router, db *gorm.DB) {
	c := controllers.Construct{DB: db}

	router.HandleFunc("/leave-management", c.Status).Methods(http.MethodGet)

	router.HandleFunc("/leave-management/types", c.ListLeaveTypes).Methods(http.MethodGet)
	router.HandleFunc("/leave-management/types", c.CreateLeaveType).Methods(http.MethodPost)
	router.HandleFunc("/leave-management/types/{id}", c.GetLeaveType).Methods(http.MethodGet)
	router.HandleFunc("/leave-management/types/{id}", c.UpdateLeaveType).Methods(http.MethodPut, http.MethodPatch)
	router.HandleFunc("/leave-management/types/{id}", c.DeleteLeaveType).Methods(http.MethodDelete)

	router.HandleFunc("/leave-management/balances", c.ListLeaveBalances).Methods(http.MethodGet)
	router.HandleFunc("/leave-management/balances", c.UpsertLeaveBalance).Methods(http.MethodPost, http.MethodPut)

	router.HandleFunc("/leave-management/requests", c.ListLeaveRequests).Methods(http.MethodGet)
	router.HandleFunc("/leave-management/requests", c.CreateLeaveRequest).Methods(http.MethodPost)
	router.HandleFunc("/leave-management/requests/{id}", c.GetLeaveRequest).Methods(http.MethodGet)
	router.HandleFunc("/leave-management/requests/{id}/approve", c.ApproveLeaveRequest).Methods(http.MethodPost, http.MethodPatch)
	router.HandleFunc("/leave-management/requests/{id}/reject", c.RejectLeaveRequest).Methods(http.MethodPost, http.MethodPatch)
	router.HandleFunc("/leave-management/requests/{id}/cancel", c.CancelLeaveRequest).Methods(http.MethodPost, http.MethodPatch)

	router.HandleFunc("/leave-management/audit-logs", c.ListLeaveAuditLogs).Methods(http.MethodGet)
	router.HandleFunc("/leave-management/reports/summary", c.LeaveSummaryReport).Methods(http.MethodGet)
	router.HandleFunc("/leave-management/reports/summary/export", c.ExportLeaveSummary).Methods(http.MethodGet)
	router.HandleFunc("/leave-management/reports/requests/export", c.ExportLeaveRequests).Methods(http.MethodGet)
}
