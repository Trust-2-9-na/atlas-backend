package controllers

import (
	"bytes"
	"encoding/csv"
	"net/http"
	"strconv"

	corecontrollers "atlas-erp/services/core/controllers"
	"atlas-erp/services/modules/hr/payroll/models"
)

func (c Construct) ExportPayrollRunItems(w http.ResponseWriter, r *http.Request) {
	run, ok := c.payrollRunFromPath(w, r)
	if !ok {
		return
	}
	var items []models.PayrollRunItem
	if err := c.DB.Where("tenant_id = ? AND payroll_run_id = ?", run.TenantID, run.ID).Order("employee_id").Find(&items).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to export")
		return
	}
	var buf bytes.Buffer
	wr := csv.NewWriter(&buf)
	_ = wr.Write([]string{"employee_id", "base_salary", "gross_pay", "total_earnings", "total_deductions", "tax_amount", "net_pay", "currency"})
	for _, it := range items {
		_ = wr.Write([]string{
			it.EmployeeID.String(),
			strconv.FormatFloat(it.BaseSalary, 'f', 2, 64),
			strconv.FormatFloat(it.GrossPay, 'f', 2, 64),
			strconv.FormatFloat(it.TotalEarnings, 'f', 2, 64),
			strconv.FormatFloat(it.TotalDeductions, 'f', 2, 64),
			strconv.FormatFloat(it.TaxAmount, 'f', 2, 64),
			strconv.FormatFloat(it.NetPay, 'f', 2, 64),
			it.Currency,
		})
	}
	wr.Flush()
	w.Header().Set("Content-Type", "text/csv")
	w.Header().Set("Content-Disposition", `attachment; filename="payroll-run-items.csv"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
}
