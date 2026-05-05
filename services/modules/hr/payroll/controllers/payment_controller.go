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

type createPaymentRequest struct {
	PayrollRunItemID uuid.UUID `json:"payroll_run_item_id"`
	Amount           float64   `json:"amount"`
	Currency         string    `json:"currency"`
	PaymentMethod    string    `json:"payment_method"`
	PaymentReference string    `json:"payment_reference"`
}

func (c Construct) CreatePayrollPayment(w http.ResponseWriter, r *http.Request) {
	tid, ok := tenantFromRequest(w, r)
	if !ok {
		return
	}
	var req createPaymentRequest
	if !corecontrollers.DecodeJSON(r, &req) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.PayrollRunItemID == uuid.Nil || req.Amount <= 0 {
		corecontrollers.WriteError(w, http.StatusBadRequest, "payroll_run_item_id and positive amount are required")
		return
	}
	var item models.PayrollRunItem
	if err := c.DB.Where("tenant_id = ? AND id = ?", tid, req.PayrollRunItemID).First(&item).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "payroll run item not found")
		return
	}
	var run models.PayrollRun
	if err := c.DB.Where("tenant_id = ? AND id = ?", tid, item.PayrollRunID).First(&run).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "payroll run not found")
		return
	}
	if run.Status != models.PayrollRunStatusApproved && run.Status != models.PayrollRunStatusPaid {
		corecontrollers.WriteError(w, http.StatusBadRequest, "payroll run must be approved before recording payments")
		return
	}
	var allocated float64
	c.DB.Model(&models.PayrollPayment{}).
		Where("tenant_id = ? AND payroll_run_item_id = ? AND status IN ?", tid, item.ID, []string{"Paid", "Pending"}).
		Select("COALESCE(SUM(amount),0)").
		Scan(&allocated)
	if allocated+req.Amount > item.NetPay+1e-6 {
		corecontrollers.WriteError(w, http.StatusBadRequest, "payment amounts exceed net pay for this line item")
		return
	}
	cur := strings.ToUpper(strings.TrimSpace(req.Currency))
	if cur == "" {
		cur = item.Currency
	}
	row := models.PayrollPayment{
		TenantID:         tid,
		PayrollRunID:     item.PayrollRunID,
		PayrollRunItemID: item.ID,
		EmployeeID:       item.EmployeeID,
		Amount:           req.Amount,
		Currency:         cur,
		PaymentMethod:    strings.TrimSpace(req.PaymentMethod),
		PaymentReference: strings.TrimSpace(req.PaymentReference),
		Status:           "Pending",
	}
	if err := c.DB.Create(&row).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "failed to create payment: "+err.Error())
		return
	}
	c.payrollAudit(tid, "payroll_payment", &row.ID, "Created", "", row.Status, "", userIDPtr(r))
	corecontrollers.WriteJSON(w, http.StatusCreated, row)
}

func (c Construct) ListPayrollPayments(w http.ResponseWriter, r *http.Request) {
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
	if st := strings.TrimSpace(r.URL.Query().Get("status")); st != "" {
		q = q.Where("status = ?", st)
	}
	var rows []models.PayrollPayment
	if err := q.Order("created_at DESC").Find(&rows).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to list payments")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, rows)
}

func (c Construct) MarkPaymentPaid(w http.ResponseWriter, r *http.Request) {
	tid, ok := tenantFromRequest(w, r)
	if !ok {
		return
	}
	id, err := uuid.Parse(mux.Vars(r)["id"])
	if err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid payment id")
		return
	}
	type body struct {
		PaymentReference string `json:"payment_reference"`
		PaymentMethod    string `json:"payment_method"`
	}
	var b body
	_ = corecontrollers.DecodeJSON(r, &b)
	var row models.PayrollPayment
	if err := c.DB.Where("tenant_id = ? AND id = ?", tid, id).First(&row).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusNotFound, "payment not found")
		return
	}
	if row.Status == "Paid" {
		corecontrollers.WriteJSON(w, http.StatusOK, row)
		return
	}
	now := time.Now().UTC()
	u := map[string]any{
		"status":            "Paid",
		"paid_at":           now,
		"payment_reference": strings.TrimSpace(b.PaymentReference),
		"payment_method":    strings.TrimSpace(b.PaymentMethod),
	}
	if err := c.DB.Model(&row).Updates(u).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to update payment")
		return
	}
	c.DB.First(&row, "id = ?", row.ID)
	c.payrollAudit(tid, "payroll_payment", &row.ID, "Paid", "Pending", row.Status, "", userIDPtr(r))
	corecontrollers.WriteJSON(w, http.StatusOK, row)
}
