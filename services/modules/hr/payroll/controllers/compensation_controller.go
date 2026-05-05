package controllers

import (
	"net/http"
	"strings"

	corecontrollers "atlas-erp/services/core/controllers"
	"atlas-erp/services/modules/hr/payroll/models"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
)

type compensationRequest struct {
	EmployeeID       uuid.UUID `json:"employee_id"`
	PayFrequency     string    `json:"pay_frequency"`
	BaseSalary       float64   `json:"base_salary"`
	Currency         string    `json:"currency"`
	EffectiveFrom    string    `json:"effective_from"`
	EffectiveTo      string    `json:"effective_to"`
	PaymentMethod    string    `json:"payment_method"`
	BankName         string    `json:"bank_name"`
	AccountNumber    string    `json:"account_number"`
	AccountName      string    `json:"account_name"`
	TaxIdentifier    string    `json:"tax_identifier"`
	SocialSecurityNo string    `json:"social_security_no"`
	IsActive         *bool     `json:"is_active,omitempty"`
}

type compensationComponentRequest struct {
	SalaryComponentID uuid.UUID `json:"salary_component_id"`
	Amount            float64   `json:"amount"`
	CalculationType   string    `json:"calculation_type"`
	Formula           string    `json:"formula"`
	EffectiveFrom     string    `json:"effective_from"`
	EffectiveTo       string    `json:"effective_to"`
	IsActive          *bool     `json:"is_active,omitempty"`
}

func (c Construct) ListEmployeeCompensations(w http.ResponseWriter, r *http.Request) {
	tid, ok := tenantFromRequest(w, r)
	if !ok {
		return
	}
	q := c.DB.Where("tenant_id = ?", tid)
	if e := strings.TrimSpace(r.URL.Query().Get("employee_id")); e != "" {
		if id, err := uuid.Parse(e); err == nil {
			q = q.Where("employee_id = ?", id)
		}
	}
	if active := strings.TrimSpace(r.URL.Query().Get("is_active")); active != "" {
		q = q.Where("is_active = ?", active == "true")
	}
	var rows []models.EmployeeCompensation
	if err := q.Order("effective_from DESC").Find(&rows).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to list compensations")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, rows)
}

func (c Construct) CreateEmployeeCompensation(w http.ResponseWriter, r *http.Request) {
	tid, ok := tenantFromRequest(w, r)
	if !ok {
		return
	}
	var req compensationRequest
	if !corecontrollers.DecodeJSON(r, &req) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.EmployeeID == uuid.Nil || !c.employeeExists(tid, req.EmployeeID) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "valid employee_id is required")
		return
	}
	effFrom, ok := parseDateYMD(req.EffectiveFrom)
	if !ok {
		corecontrollers.WriteError(w, http.StatusBadRequest, "effective_from is required (YYYY-MM-DD)")
		return
	}
	effTo, ok := parseOptionalDateYMD(w, req.EffectiveTo)
	if !ok {
		return
	}
	row := models.EmployeeCompensation{
		TenantID:         tid,
		EmployeeID:       req.EmployeeID,
		PayFrequency:     stringDefault(req.PayFrequency, "Monthly"),
		BaseSalary:       req.BaseSalary,
		Currency:         stringDefault(strings.ToUpper(req.Currency), "USD"),
		EffectiveFrom:    effFrom,
		EffectiveTo:      effTo,
		PaymentMethod:    strings.TrimSpace(req.PaymentMethod),
		BankName:         strings.TrimSpace(req.BankName),
		AccountNumber:    strings.TrimSpace(req.AccountNumber),
		AccountName:      strings.TrimSpace(req.AccountName),
		TaxIdentifier:    strings.TrimSpace(req.TaxIdentifier),
		SocialSecurityNo: strings.TrimSpace(req.SocialSecurityNo),
		IsActive:         true,
		CreatedBy:        userIDPtr(r),
	}
	if req.IsActive != nil {
		row.IsActive = *req.IsActive
	}
	if err := c.DB.Create(&row).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "failed to create compensation: "+err.Error())
		return
	}
	corecontrollers.WriteJSON(w, http.StatusCreated, row)
}

func (c Construct) GetEmployeeCompensation(w http.ResponseWriter, r *http.Request) {
	row, ok := c.compensationFromPath(w, r)
	if !ok {
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, row)
}

func (c Construct) UpdateEmployeeCompensation(w http.ResponseWriter, r *http.Request) {
	prev, ok := c.compensationFromPath(w, r)
	if !ok {
		return
	}
	var req compensationRequest
	if !corecontrollers.DecodeJSON(r, &req) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	u := map[string]any{}
	u["base_salary"] = req.BaseSalary
	if req.PayFrequency != "" {
		u["pay_frequency"] = strings.TrimSpace(req.PayFrequency)
	}
	if req.BaseSalary != 0 || strings.Contains(r.Header.Get("Content-Type"), "json") {
		// allow zero base salary explicitly — always update when payload decoded; use pointer in future
		u["base_salary"] = req.BaseSalary
	}
	if req.Currency != "" {
		u["currency"] = strings.ToUpper(strings.TrimSpace(req.Currency))
	}
	if strings.TrimSpace(req.EffectiveFrom) != "" {
		t, ok := parseDateYMD(req.EffectiveFrom)
		if !ok {
			corecontrollers.WriteError(w, http.StatusBadRequest, "effective_from must be YYYY-MM-DD")
			return
		}
		u["effective_from"] = t
	}
	if req.EffectiveTo != "" {
		t, ok := parseOptionalDateYMD(w, req.EffectiveTo)
		if !ok {
			return
		}
		u["effective_to"] = t
	}
	if req.PaymentMethod != "" {
		u["payment_method"] = strings.TrimSpace(req.PaymentMethod)
	}
	if req.BankName != "" {
		u["bank_name"] = strings.TrimSpace(req.BankName)
	}
	if req.AccountNumber != "" {
		u["account_number"] = strings.TrimSpace(req.AccountNumber)
	}
	if req.AccountName != "" {
		u["account_name"] = strings.TrimSpace(req.AccountName)
	}
	if req.TaxIdentifier != "" {
		u["tax_identifier"] = strings.TrimSpace(req.TaxIdentifier)
	}
	if req.SocialSecurityNo != "" {
		u["social_security_no"] = strings.TrimSpace(req.SocialSecurityNo)
	}
	if req.IsActive != nil {
		u["is_active"] = *req.IsActive
	}
	u["updated_by"] = userIDPtr(r)
	if err := c.DB.Model(&prev).Updates(u).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "failed to update: "+err.Error())
		return
	}
	c.DB.First(&prev, "id = ?", prev.ID)
	corecontrollers.WriteJSON(w, http.StatusOK, prev)
}

func (c Construct) compensationFromPath(w http.ResponseWriter, r *http.Request) (models.EmployeeCompensation, bool) {
	tid, ok := tenantFromRequest(w, r)
	if !ok {
		return models.EmployeeCompensation{}, false
	}
	id, err := uuid.Parse(mux.Vars(r)["id"])
	if err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid compensation id")
		return models.EmployeeCompensation{}, false
	}
	var row models.EmployeeCompensation
	if err := c.DB.Where("tenant_id = ? AND id = ?", tid, id).First(&row).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusNotFound, "compensation not found")
		return models.EmployeeCompensation{}, false
	}
	return row, true
}

func (c Construct) ListCompensationComponents(w http.ResponseWriter, r *http.Request) {
	comp, ok := c.compensationFromPath(w, r)
	if !ok {
		return
	}
	var rows []models.EmployeeCompensationComponent
	if err := c.DB.Where("tenant_id = ? AND compensation_id = ?", comp.TenantID, comp.ID).Order("effective_from DESC").Find(&rows).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to list components")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, rows)
}

func (c Construct) CreateCompensationComponent(w http.ResponseWriter, r *http.Request) {
	comp, ok := c.compensationFromPath(w, r)
	if !ok {
		return
	}
	var req compensationComponentRequest
	if !corecontrollers.DecodeJSON(r, &req) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.SalaryComponentID == uuid.Nil || !c.salaryComponentOwned(comp.TenantID, req.SalaryComponentID) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "valid salary_component_id is required")
		return
	}
	effFrom, ok := parseDateYMD(req.EffectiveFrom)
	if !ok {
		corecontrollers.WriteError(w, http.StatusBadRequest, "effective_from is required (YYYY-MM-DD)")
		return
	}
	effTo, ok := parseOptionalDateYMD(w, req.EffectiveTo)
	if !ok {
		return
	}
	row := models.EmployeeCompensationComponent{
		TenantID:          comp.TenantID,
		EmployeeID:        comp.EmployeeID,
		CompensationID:    comp.ID,
		SalaryComponentID: req.SalaryComponentID,
		Amount:            req.Amount,
		CalculationType:   stringDefault(req.CalculationType, "Fixed"),
		Formula:           strings.TrimSpace(req.Formula),
		EffectiveFrom:     effFrom,
		EffectiveTo:       effTo,
		IsActive:          true,
	}
	if req.IsActive != nil {
		row.IsActive = *req.IsActive
	}
	if err := c.DB.Create(&row).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "failed to create line: "+err.Error())
		return
	}
	corecontrollers.WriteJSON(w, http.StatusCreated, row)
}

func (c Construct) UpdateCompensationComponent(w http.ResponseWriter, r *http.Request) {
	row, ok := c.compensationComponentFromPath(w, r)
	if !ok {
		return
	}
	var req compensationComponentRequest
	if !corecontrollers.DecodeJSON(r, &req) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	u := map[string]any{}
	if req.SalaryComponentID != uuid.Nil && c.salaryComponentOwned(row.TenantID, req.SalaryComponentID) {
		u["salary_component_id"] = req.SalaryComponentID
	}
	u["amount"] = req.Amount
	if req.CalculationType != "" {
		u["calculation_type"] = strings.TrimSpace(req.CalculationType)
	}
	if req.Formula != "" {
		u["formula"] = strings.TrimSpace(req.Formula)
	}
	if strings.TrimSpace(req.EffectiveFrom) != "" {
		t, ok := parseDateYMD(req.EffectiveFrom)
		if !ok {
			corecontrollers.WriteError(w, http.StatusBadRequest, "effective_from must be YYYY-MM-DD")
			return
		}
		u["effective_from"] = t
	}
	if req.EffectiveTo != "" {
		t, ok := parseOptionalDateYMD(w, req.EffectiveTo)
		if !ok {
			return
		}
		u["effective_to"] = t
	}
	if req.IsActive != nil {
		u["is_active"] = *req.IsActive
	}
	if err := c.DB.Model(&row).Updates(u).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "failed to update: "+err.Error())
		return
	}
	c.DB.First(&row, "id = ?", row.ID)
	corecontrollers.WriteJSON(w, http.StatusOK, row)
}

func (c Construct) DeleteCompensationComponent(w http.ResponseWriter, r *http.Request) {
	row, ok := c.compensationComponentFromPath(w, r)
	if !ok {
		return
	}
	if err := c.DB.Delete(&row).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to delete")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (c Construct) compensationComponentFromPath(w http.ResponseWriter, r *http.Request) (models.EmployeeCompensationComponent, bool) {
	tid, ok := tenantFromRequest(w, r)
	if !ok {
		return models.EmployeeCompensationComponent{}, false
	}
	id, err := uuid.Parse(mux.Vars(r)["id"])
	if err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid id")
		return models.EmployeeCompensationComponent{}, false
	}
	var row models.EmployeeCompensationComponent
	if err := c.DB.Where("tenant_id = ? AND id = ?", tid, id).First(&row).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusNotFound, "compensation component not found")
		return models.EmployeeCompensationComponent{}, false
	}
	return row, true
}

func (c Construct) salaryComponentOwned(tenantID, salaryComponentID uuid.UUID) bool {
	var n int64
	c.DB.Model(&models.SalaryComponent{}).Where("tenant_id = ? AND id = ?", tenantID, salaryComponentID).Count(&n)
	return n > 0
}

func stringDefault(value, fallback string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return fallback
	}
	return value
}
