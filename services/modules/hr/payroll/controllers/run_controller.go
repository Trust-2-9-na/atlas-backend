package controllers

import (
	"errors"
	"net/http"
	"strings"
	"time"

	corecontrollers "atlas-erp/services/core/controllers"
	"atlas-erp/services/modules/hr/payroll/models"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
	"gorm.io/gorm"
)

var errNoPayrollItems = errors.New("payroll run has no items")

type payrollRunCreateRequest struct {
	PeriodID  uuid.UUID `json:"period_id"`
	RunNumber string    `json:"run_number"`
	Currency  string    `json:"currency"`
	Notes     string    `json:"notes"`
}

func (c Construct) ListPayrollRuns(w http.ResponseWriter, r *http.Request) {
	tid, ok := tenantFromRequest(w, r)
	if !ok {
		return
	}
	q := c.DB.Where("tenant_id = ?", tid)
	if p := strings.TrimSpace(r.URL.Query().Get("period_id")); p != "" {
		if id, err := uuid.Parse(p); err == nil {
			q = q.Where("period_id = ?", id)
		}
	}
	if st := strings.TrimSpace(r.URL.Query().Get("status")); st != "" {
		q = q.Where("status = ?", st)
	}
	var rows []models.PayrollRun
	if err := q.Order("created_at DESC").Find(&rows).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to list payroll runs")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, rows)
}

func (c Construct) CreatePayrollRun(w http.ResponseWriter, r *http.Request) {
	tid, ok := tenantFromRequest(w, r)
	if !ok {
		return
	}
	var req payrollRunCreateRequest
	if !corecontrollers.DecodeJSON(r, &req) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.PeriodID == uuid.Nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "period_id is required")
		return
	}
	if strings.TrimSpace(req.RunNumber) == "" {
		corecontrollers.WriteError(w, http.StatusBadRequest, "run_number is required")
		return
	}
	var period models.PayrollPeriod
	if err := c.DB.Where("tenant_id = ? AND id = ?", tid, req.PeriodID).First(&period).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "period not found")
		return
	}
	if period.Status == models.PayrollPeriodStatusClosed {
		corecontrollers.WriteError(w, http.StatusBadRequest, "cannot create run on a closed period")
		return
	}
	if period.Status == models.PayrollPeriodStatusLocked {
		corecontrollers.WriteError(w, http.StatusBadRequest, "cannot create run on a locked period")
		return
	}
	row := models.PayrollRun{
		TenantID:  tid,
		PeriodID:  req.PeriodID,
		RunNumber: strings.TrimSpace(req.RunNumber),
		Status:    models.PayrollRunStatusDraft,
		Currency:  strings.ToUpper(stringDefault(req.Currency, "USD")),
		Notes:     strings.TrimSpace(req.Notes),
	}
	if err := c.DB.Create(&row).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "failed to create run: "+err.Error())
		return
	}
	c.payrollAudit(tid, "payroll_run", &row.ID, "Created", "", string(row.Status), row.Notes, userIDPtr(r))
	corecontrollers.WriteJSON(w, http.StatusCreated, row)
}

func (c Construct) GetPayrollRun(w http.ResponseWriter, r *http.Request) {
	row, ok := c.payrollRunFromPath(w, r)
	if !ok {
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, row)
}

func (c Construct) ComputePayrollRun(w http.ResponseWriter, r *http.Request) {
	run, period, ok := c.payrollRunWithPeriod(w, r)
	if !ok {
		return
	}
	if run.Status != models.PayrollRunStatusDraft {
		corecontrollers.WriteError(w, http.StatusBadRequest, "only draft runs can be recomputed")
		return
	}
	if period.Status == models.PayrollPeriodStatusClosed || period.Status == models.PayrollPeriodStatusLocked {
		corecontrollers.WriteError(w, http.StatusBadRequest, "cannot compute payroll for a closed or locked period")
		return
	}
	err := c.DB.Transaction(func(tx *gorm.DB) error {
		var locked models.PayrollRun
		if err := tx.Where("tenant_id = ? AND id = ?", run.TenantID, run.ID).First(&locked).Error; err != nil {
			return err
		}
		return c.computePayrollRunTx(tx, locked, period)
	})
	if err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to compute payroll run")
		return
	}
	c.DB.First(&run, "id = ?", run.ID)
	c.payrollAudit(run.TenantID, "payroll_run", &run.ID, "Computed", string(models.PayrollRunStatusDraft), string(run.Status), "", userIDPtr(r))
	corecontrollers.WriteJSON(w, http.StatusOK, run)
}

func (c Construct) SubmitPayrollRun(w http.ResponseWriter, r *http.Request) {
	c.transitionPayrollRun(w, r, models.PayrollRunStatusSubmitted, []models.PayrollRunStatus{models.PayrollRunStatusDraft})
}

func (c Construct) ApprovePayrollRun(w http.ResponseWriter, r *http.Request) {
	c.transitionPayrollRun(w, r, models.PayrollRunStatusApproved, []models.PayrollRunStatus{models.PayrollRunStatusSubmitted})
}

func (c Construct) CancelPayrollRun(w http.ResponseWriter, r *http.Request) {
	c.transitionPayrollRun(w, r, models.PayrollRunStatusCancelled, []models.PayrollRunStatus{models.PayrollRunStatusDraft, models.PayrollRunStatusSubmitted})
}

func (c Construct) MarkPayrollRunPaid(w http.ResponseWriter, r *http.Request) {
	run, _, ok := c.payrollRunWithPeriod(w, r)
	if !ok {
		return
	}
	if run.Status != models.PayrollRunStatusApproved {
		corecontrollers.WriteError(w, http.StatusBadRequest, "only approved runs can be marked paid")
		return
	}
	type paidBody struct {
		PaymentMethod    string `json:"payment_method"`
		PaymentReference string `json:"payment_reference"`
	}
	var body paidBody
	_ = corecontrollers.DecodeJSON(r, &body)
	paymentRef := strings.TrimSpace(body.PaymentReference)
	actor := userIDPtr(r)
	now := time.Now().UTC()
	err := c.DB.Transaction(func(tx *gorm.DB) error {
		var items []models.PayrollRunItem
		if err := tx.Where("tenant_id = ? AND payroll_run_id = ?", run.TenantID, run.ID).Find(&items).Error; err != nil {
			return err
		}
		if len(items) == 0 {
			return errNoPayrollItems
		}
		for _, it := range items {
			var paidSum, pendSum float64
			tx.Model(&models.PayrollPayment{}).
				Where("tenant_id = ? AND payroll_run_item_id = ? AND status = ?", run.TenantID, it.ID, "Paid").
				Select("COALESCE(SUM(amount),0)").
				Scan(&paidSum)
			tx.Model(&models.PayrollPayment{}).
				Where("tenant_id = ? AND payroll_run_item_id = ? AND status = ?", run.TenantID, it.ID, "Pending").
				Select("COALESCE(SUM(amount),0)").
				Scan(&pendSum)
			rem := it.NetPay - paidSum - pendSum
			if rem <= 1e-6 {
				continue
			}
			p := models.PayrollPayment{
				TenantID:         run.TenantID,
				PayrollRunID:     run.ID,
				PayrollRunItemID: it.ID,
				EmployeeID:       it.EmployeeID,
				Amount:           rem,
				Currency:         it.Currency,
				PaymentMethod:    strings.TrimSpace(body.PaymentMethod),
				PaymentReference: strings.TrimSpace(body.PaymentReference),
				Status:           "Paid",
				PaidAt:           &now,
			}
			if err := tx.Create(&p).Error; err != nil {
				return err
			}
		}
		return tx.Model(&run).Updates(map[string]any{
			"status": models.PayrollRunStatusPaid,
		}).Error
	})
	if err != nil {
		if errors.Is(err, errNoPayrollItems) {
			corecontrollers.WriteError(w, http.StatusBadRequest, "run has no payroll items; compute first")
			return
		}
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to mark run paid")
		return
	}
	c.DB.First(&run, "id = ?", run.ID)
	c.payrollAudit(run.TenantID, "payroll_run", &run.ID, "Paid", string(models.PayrollRunStatusApproved), string(run.Status), paymentRef, actor)
	corecontrollers.WriteJSON(w, http.StatusOK, run)
}

func (c Construct) ListPayrollRunItems(w http.ResponseWriter, r *http.Request) {
	run, ok := c.payrollRunFromPath(w, r)
	if !ok {
		return
	}
	var items []models.PayrollRunItem
	if err := c.DB.Where("tenant_id = ? AND payroll_run_id = ?", run.TenantID, run.ID).Order("employee_id").Find(&items).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to list run items")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, items)
}

func (c Construct) GetPayrollRunItem(w http.ResponseWriter, r *http.Request) {
	item, ok := c.payrollRunItemFromPath(w, r)
	if !ok {
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, item)
}

func (c Construct) ListPayrollRunItemComponents(w http.ResponseWriter, r *http.Request) {
	item, ok := c.payrollRunItemFromPath(w, r)
	if !ok {
		return
	}
	var lines []models.PayrollRunItemComponent
	if err := c.DB.Where("tenant_id = ? AND payroll_run_item_id = ?", item.TenantID, item.ID).Find(&lines).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to list components")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, lines)
}

func (c Construct) payrollRunFromPath(w http.ResponseWriter, r *http.Request) (models.PayrollRun, bool) {
	tid, ok := tenantFromRequest(w, r)
	if !ok {
		return models.PayrollRun{}, false
	}
	id, err := uuid.Parse(mux.Vars(r)["id"])
	if err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid run id")
		return models.PayrollRun{}, false
	}
	var row models.PayrollRun
	if err := c.DB.Where("tenant_id = ? AND id = ?", tid, id).First(&row).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusNotFound, "payroll run not found")
		return models.PayrollRun{}, false
	}
	return row, true
}

func (c Construct) payrollRunWithPeriod(w http.ResponseWriter, r *http.Request) (models.PayrollRun, models.PayrollPeriod, bool) {
	run, ok := c.payrollRunFromPath(w, r)
	if !ok {
		return models.PayrollRun{}, models.PayrollPeriod{}, false
	}
	var period models.PayrollPeriod
	if err := c.DB.Where("tenant_id = ? AND id = ?", run.TenantID, run.PeriodID).First(&period).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "period not found")
		return models.PayrollRun{}, models.PayrollPeriod{}, false
	}
	return run, period, true
}

func (c Construct) payrollRunItemFromPath(w http.ResponseWriter, r *http.Request) (models.PayrollRunItem, bool) {
	run, ok := c.payrollRunFromPath(w, r)
	if !ok {
		return models.PayrollRunItem{}, false
	}
	iid, err := uuid.Parse(mux.Vars(r)["item_id"])
	if err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid item id")
		return models.PayrollRunItem{}, false
	}
	var item models.PayrollRunItem
	if err := c.DB.Where("tenant_id = ? AND payroll_run_id = ? AND id = ?", run.TenantID, run.ID, iid).First(&item).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusNotFound, "run item not found")
		return models.PayrollRunItem{}, false
	}
	return item, true
}

func (c Construct) transitionPayrollRun(w http.ResponseWriter, r *http.Request, to models.PayrollRunStatus, from []models.PayrollRunStatus) {
	run, _, ok := c.payrollRunWithPeriod(w, r)
	if !ok {
		return
	}
	allowed := false
	for _, f := range from {
		if run.Status == f {
			allowed = true
			break
		}
	}
	if !allowed {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid status transition")
		return
	}
	old := string(run.Status)
	updates := map[string]any{"status": to}
	actor := userIDPtr(r)
	now := time.Now().UTC()
	switch to {
	case models.PayrollRunStatusSubmitted:
		var count int64
		c.DB.Model(&models.PayrollRunItem{}).Where("payroll_run_id = ?", run.ID).Count(&count)
		if count == 0 {
			corecontrollers.WriteError(w, http.StatusBadRequest, "compute the run before submitting")
			return
		}
		updates["submitted_by"] = actor
		updates["submitted_at"] = now
	case models.PayrollRunStatusApproved:
		updates["approved_by"] = actor
		updates["approved_at"] = now
	}
	if err := c.DB.Model(&run).Updates(updates).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to update run")
		return
	}
	c.DB.First(&run, "id = ?", run.ID)
	c.payrollAudit(run.TenantID, "payroll_run", &run.ID, string(to), old, string(run.Status), "", actor)
	corecontrollers.WriteJSON(w, http.StatusOK, run)
}
