package routes

import (
	"net/http"

	"atlas-erp/services/core/middlewares"
	"atlas-erp/services/modules/hr/payroll/controllers"

	"github.com/gorilla/mux"
	"gorm.io/gorm"
)

func RegisterRoutes(router *mux.Router, db *gorm.DB) {
	c := controllers.Construct{DB: db}

	router.HandleFunc("/payroll/me/payslips", c.ListMyPayslips).Methods(http.MethodGet)
	router.HandleFunc("/payroll/me/payslips/{id}", c.GetMyPayslip).Methods(http.MethodGet)

	staff := router.PathPrefix("/payroll").Subrouter()
	staff.Use(middlewares.RequireTenantHRStaff)

	staff.HandleFunc("", c.Status).Methods(http.MethodGet)

	staff.HandleFunc("/audit-log", c.ListPayrollAuditLogs).Methods(http.MethodGet)

	staff.HandleFunc("/periods", c.ListPayrollPeriods).Methods(http.MethodGet)
	staff.HandleFunc("/periods", c.CreatePayrollPeriod).Methods(http.MethodPost)
	staff.HandleFunc("/periods/{id}", c.GetPayrollPeriod).Methods(http.MethodGet)
	staff.HandleFunc("/periods/{id}", c.UpdatePayrollPeriod).Methods(http.MethodPut, http.MethodPatch)

	staff.HandleFunc("/salary-components", c.ListSalaryComponents).Methods(http.MethodGet)
	staff.HandleFunc("/salary-components", c.CreateSalaryComponent).Methods(http.MethodPost)
	staff.HandleFunc("/salary-components/{id}", c.GetSalaryComponent).Methods(http.MethodGet)
	staff.HandleFunc("/salary-components/{id}", c.UpdateSalaryComponent).Methods(http.MethodPut, http.MethodPatch)
	staff.HandleFunc("/salary-components/{id}", c.DeleteSalaryComponent).Methods(http.MethodDelete)

	staff.HandleFunc("/compensations", c.ListEmployeeCompensations).Methods(http.MethodGet)
	staff.HandleFunc("/compensations", c.CreateEmployeeCompensation).Methods(http.MethodPost)
	staff.HandleFunc("/compensations/{id}", c.GetEmployeeCompensation).Methods(http.MethodGet)
	staff.HandleFunc("/compensations/{id}", c.UpdateEmployeeCompensation).Methods(http.MethodPut, http.MethodPatch)
	staff.HandleFunc("/compensations/{id}/components", c.ListCompensationComponents).Methods(http.MethodGet)
	staff.HandleFunc("/compensations/{id}/components", c.CreateCompensationComponent).Methods(http.MethodPost)

	staff.HandleFunc("/compensation-components/{id}", c.UpdateCompensationComponent).Methods(http.MethodPut, http.MethodPatch)
	staff.HandleFunc("/compensation-components/{id}", c.DeleteCompensationComponent).Methods(http.MethodDelete)

	staff.HandleFunc("/adjustments", c.ListPayrollAdjustments).Methods(http.MethodGet)
	staff.HandleFunc("/adjustments", c.CreatePayrollAdjustment).Methods(http.MethodPost)
	staff.HandleFunc("/adjustments/{id}/approve", c.ApprovePayrollAdjustment).Methods(http.MethodPost, http.MethodPatch)

	staff.HandleFunc("/runs", c.ListPayrollRuns).Methods(http.MethodGet)
	staff.HandleFunc("/runs", c.CreatePayrollRun).Methods(http.MethodPost)
	staff.HandleFunc("/runs/{id}/compute", c.ComputePayrollRun).Methods(http.MethodPost)
	staff.HandleFunc("/runs/{id}/submit", c.SubmitPayrollRun).Methods(http.MethodPost)
	staff.HandleFunc("/runs/{id}/approve", c.ApprovePayrollRun).Methods(http.MethodPost)
	staff.HandleFunc("/runs/{id}/cancel", c.CancelPayrollRun).Methods(http.MethodPost)
	staff.HandleFunc("/runs/{id}/mark-paid", c.MarkPayrollRunPaid).Methods(http.MethodPost)
	staff.HandleFunc("/runs/{id}/generate-payslips", c.GeneratePayslipsForRun).Methods(http.MethodPost)
	staff.HandleFunc("/runs/{id}/export", c.ExportPayrollRunItems).Methods(http.MethodGet)
	staff.HandleFunc("/runs/{id}/items/{item_id}/components", c.ListPayrollRunItemComponents).Methods(http.MethodGet)
	staff.HandleFunc("/runs/{id}/items/{item_id}", c.GetPayrollRunItem).Methods(http.MethodGet)
	staff.HandleFunc("/runs/{id}/items", c.ListPayrollRunItems).Methods(http.MethodGet)
	staff.HandleFunc("/runs/{id}", c.GetPayrollRun).Methods(http.MethodGet)

	staff.HandleFunc("/payments", c.CreatePayrollPayment).Methods(http.MethodPost)
	staff.HandleFunc("/payments", c.ListPayrollPayments).Methods(http.MethodGet)
	staff.HandleFunc("/payments/{id}/mark-paid", c.MarkPaymentPaid).Methods(http.MethodPost, http.MethodPatch)

	staff.HandleFunc("/payslips", c.ListPayslips).Methods(http.MethodGet)
	staff.HandleFunc("/payslips/{id}", c.GetPayslip).Methods(http.MethodGet)
}
