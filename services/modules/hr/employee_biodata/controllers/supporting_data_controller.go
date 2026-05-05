package controllers

import (
	"net/http"
	"strings"
	"time"

	corecontrollers "atlas-erp/services/core/controllers"
	"atlas-erp/services/core/middlewares"
	"atlas-erp/services/modules/hr/employee_biodata/models"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
	"gorm.io/gorm"
)

type addressRequest struct {
	AddressType  string `json:"address_type"`
	AddressLine1 string `json:"address_line_1"`
	AddressLine2 string `json:"address_line_2"`
	City         string `json:"city"`
	Province     string `json:"province"`
	Country      string `json:"country"`
	PostalCode   string `json:"postal_code"`
	IsPrimary    bool   `json:"is_primary"`
}

type bankRequest struct {
	BankName      string `json:"bank_name"`
	AccountNumber string `json:"account_number"`
	AccountName   string `json:"account_name"`
	BranchCode    string `json:"branch_code"`
	IsPrimary     bool   `json:"is_primary"`
	IsActive      *bool  `json:"is_active,omitempty"`
}

type educationRequest struct {
	Institution   string `json:"institution"`
	Qualification string `json:"qualification"`
	FieldOfStudy  string `json:"field_of_study"`
	StartDate     string `json:"start_date"`
	EndDate       string `json:"end_date"`
	IsHighest     bool   `json:"is_highest"`
}

type experienceRequest struct {
	CompanyName      string `json:"company_name"`
	Position         string `json:"position"`
	StartDate        string `json:"start_date"`
	EndDate          string `json:"end_date"`
	Responsibilities string `json:"responsibilities"`
}

type documentRequest struct {
	DocumentType string `json:"document_type"`
	FileURL      string `json:"file_url"`
	FileName     string `json:"file_name"`
	ExpiryDate   string `json:"expiry_date"`
	IsVerified   bool   `json:"is_verified"`
}

func (c Construct) ListEmployeeAddresses(w http.ResponseWriter, r *http.Request) {
	employee, ok := c.employeeFromRouteEmployeeID(w, r)
	if !ok {
		return
	}
	var rows []models.EmployeeAddress
	if err := c.DB.Where("tenant_id = ? AND employee_id = ?", employee.TenantID, employee.ID).Order("created_at DESC").Find(&rows).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to list employee addresses")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, rows)
}

func (c Construct) CreateEmployeeAddress(w http.ResponseWriter, r *http.Request) {
	employee, ok := c.employeeFromRouteEmployeeID(w, r)
	if !ok {
		return
	}
	var req addressRequest
	if !corecontrollers.DecodeJSON(r, &req) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if strings.TrimSpace(req.AddressType) == "" {
		corecontrollers.WriteError(w, http.StatusBadRequest, "address_type is required")
		return
	}
	row := models.EmployeeAddress{
		TenantID:     employee.TenantID,
		EmployeeID:   employee.ID,
		AddressType:  strings.TrimSpace(req.AddressType),
		AddressLine1: strings.TrimSpace(req.AddressLine1),
		AddressLine2: strings.TrimSpace(req.AddressLine2),
		City:         strings.TrimSpace(req.City),
		Province:     strings.TrimSpace(req.Province),
		Country:      defaultString(req.Country, "Zambia"),
		PostalCode:   strings.TrimSpace(req.PostalCode),
		IsPrimary:    req.IsPrimary,
	}
	if err := c.DB.Transaction(func(tx *gorm.DB) error {
		if row.IsPrimary {
			if err := tx.Model(&models.EmployeeAddress{}).Where("tenant_id = ? AND employee_id = ?", employee.TenantID, employee.ID).Update("is_primary", false).Error; err != nil {
				return err
			}
		}
		return tx.Create(&row).Error
	}); err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to create employee address")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusCreated, row)
}

func (c Construct) UpdateEmployeeAddress(w http.ResponseWriter, r *http.Request) {
	employee, row, ok := c.employeeAddressFromRequest(w, r)
	if !ok {
		return
	}
	var req addressRequest
	if !corecontrollers.DecodeJSON(r, &req) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if strings.TrimSpace(req.AddressType) == "" {
		corecontrollers.WriteError(w, http.StatusBadRequest, "address_type is required")
		return
	}
	updates := map[string]any{
		"address_type":   strings.TrimSpace(req.AddressType),
		"address_line1": strings.TrimSpace(req.AddressLine1),
		"address_line2": strings.TrimSpace(req.AddressLine2),
		"city":           strings.TrimSpace(req.City),
		"province":       strings.TrimSpace(req.Province),
		"country":        defaultString(req.Country, "Zambia"),
		"postal_code":    strings.TrimSpace(req.PostalCode),
		"is_primary":     req.IsPrimary,
	}
	if err := c.DB.Transaction(func(tx *gorm.DB) error {
		if req.IsPrimary {
			if err := tx.Model(&models.EmployeeAddress{}).Where("tenant_id = ? AND employee_id = ? AND id <> ?", employee.TenantID, employee.ID, row.ID).Update("is_primary", false).Error; err != nil {
				return err
			}
		}
		return tx.Model(&row).Updates(updates).Error
	}); err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to update employee address")
		return
	}
	c.DB.First(&row, "id = ?", row.ID)
	corecontrollers.WriteJSON(w, http.StatusOK, row)
}

func (c Construct) DeleteEmployeeAddress(w http.ResponseWriter, r *http.Request) {
	_, row, ok := c.employeeAddressFromRequest(w, r)
	if !ok {
		return
	}
	if err := c.DB.Delete(&row).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to delete employee address")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (c Construct) ListEmployeeBanks(w http.ResponseWriter, r *http.Request) {
	employee, ok := c.employeeFromRouteEmployeeID(w, r)
	if !ok {
		return
	}
	var rows []models.EmployeeBank
	if err := c.DB.Where("tenant_id = ? AND employee_id = ?", employee.TenantID, employee.ID).Order("created_at DESC").Find(&rows).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to list employee banks")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, rows)
}

func (c Construct) CreateEmployeeBank(w http.ResponseWriter, r *http.Request) {
	employee, ok := c.employeeFromRouteEmployeeID(w, r)
	if !ok {
		return
	}
	var req bankRequest
	if !corecontrollers.DecodeJSON(r, &req) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if strings.TrimSpace(req.BankName) == "" || strings.TrimSpace(req.AccountNumber) == "" {
		corecontrollers.WriteError(w, http.StatusBadRequest, "bank_name and account_number are required")
		return
	}
	row := models.EmployeeBank{
		TenantID:      employee.TenantID,
		EmployeeID:    employee.ID,
		BankName:      strings.TrimSpace(req.BankName),
		AccountNumber: strings.TrimSpace(req.AccountNumber),
		AccountName:   strings.TrimSpace(req.AccountName),
		BranchCode:    strings.TrimSpace(req.BranchCode),
		IsPrimary:     req.IsPrimary,
		IsActive:      boolDefault(req.IsActive, true),
	}
	if err := c.DB.Transaction(func(tx *gorm.DB) error {
		if row.IsPrimary {
			if err := tx.Model(&models.EmployeeBank{}).Where("tenant_id = ? AND employee_id = ?", employee.TenantID, employee.ID).Update("is_primary", false).Error; err != nil {
				return err
			}
		}
		return tx.Create(&row).Error
	}); err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to create employee bank")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusCreated, row)
}

func (c Construct) UpdateEmployeeBank(w http.ResponseWriter, r *http.Request) {
	employee, row, ok := c.employeeBankFromRequest(w, r)
	if !ok {
		return
	}
	var req bankRequest
	if !corecontrollers.DecodeJSON(r, &req) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if strings.TrimSpace(req.BankName) == "" || strings.TrimSpace(req.AccountNumber) == "" {
		corecontrollers.WriteError(w, http.StatusBadRequest, "bank_name and account_number are required")
		return
	}
	updates := map[string]any{
		"bank_name":      strings.TrimSpace(req.BankName),
		"account_number": strings.TrimSpace(req.AccountNumber),
		"account_name":   strings.TrimSpace(req.AccountName),
		"branch_code":    strings.TrimSpace(req.BranchCode),
		"is_primary":     req.IsPrimary,
	}
	if req.IsActive != nil {
		updates["is_active"] = *req.IsActive
	}
	if err := c.DB.Transaction(func(tx *gorm.DB) error {
		if req.IsPrimary {
			if err := tx.Model(&models.EmployeeBank{}).Where("tenant_id = ? AND employee_id = ? AND id <> ?", employee.TenantID, employee.ID, row.ID).Update("is_primary", false).Error; err != nil {
				return err
			}
		}
		return tx.Model(&row).Updates(updates).Error
	}); err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to update employee bank")
		return
	}
	c.DB.First(&row, "id = ?", row.ID)
	corecontrollers.WriteJSON(w, http.StatusOK, row)
}

func (c Construct) DeleteEmployeeBank(w http.ResponseWriter, r *http.Request) {
	_, row, ok := c.employeeBankFromRequest(w, r)
	if !ok {
		return
	}
	if err := c.DB.Delete(&row).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to delete employee bank")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (c Construct) ListEmployeeEducation(w http.ResponseWriter, r *http.Request) {
	employee, ok := c.employeeFromRouteEmployeeID(w, r)
	if !ok {
		return
	}
	var rows []models.EmployeeEducation
	if err := c.DB.Where("tenant_id = ? AND employee_id = ?", employee.TenantID, employee.ID).Order("start_date DESC").Find(&rows).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to list employee education")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, rows)
}

func (c Construct) CreateEmployeeEducation(w http.ResponseWriter, r *http.Request) {
	employee, ok := c.employeeFromRouteEmployeeID(w, r)
	if !ok {
		return
	}
	row, ok := c.educationFromBody(w, r, employee)
	if !ok {
		return
	}
	if err := c.DB.Create(&row).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to create employee education")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusCreated, row)
}

func (c Construct) UpdateEmployeeEducation(w http.ResponseWriter, r *http.Request) {
	employee, row, ok := c.employeeEducationFromRequest(w, r)
	if !ok {
		return
	}
	next, ok := c.educationFromBody(w, r, employee)
	if !ok {
		return
	}
	educationUpdates := map[string]any{
		"institution":    next.Institution,
		"qualification":  next.Qualification,
		"field_of_study": next.FieldOfStudy,
		"start_date":     next.StartDate,
		"end_date":       next.EndDate,
		"is_highest":     next.IsHighest,
	}
	if err := c.DB.Model(&row).Updates(educationUpdates).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to update employee education")
		return
	}
	c.DB.First(&row, "id = ?", row.ID)
	corecontrollers.WriteJSON(w, http.StatusOK, row)
}

func (c Construct) DeleteEmployeeEducation(w http.ResponseWriter, r *http.Request) {
	_, row, ok := c.employeeEducationFromRequest(w, r)
	if !ok {
		return
	}
	if err := c.DB.Delete(&row).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to delete employee education")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (c Construct) ListEmployeeExperience(w http.ResponseWriter, r *http.Request) {
	employee, ok := c.employeeFromRouteEmployeeID(w, r)
	if !ok {
		return
	}
	var rows []models.EmployeeExperience
	if err := c.DB.Where("tenant_id = ? AND employee_id = ?", employee.TenantID, employee.ID).Order("start_date DESC").Find(&rows).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to list employee experience")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, rows)
}

func (c Construct) CreateEmployeeExperience(w http.ResponseWriter, r *http.Request) {
	employee, ok := c.employeeFromRouteEmployeeID(w, r)
	if !ok {
		return
	}
	row, ok := c.experienceFromBody(w, r, employee)
	if !ok {
		return
	}
	if err := c.DB.Create(&row).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to create employee experience")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusCreated, row)
}

func (c Construct) UpdateEmployeeExperience(w http.ResponseWriter, r *http.Request) {
	employee, row, ok := c.employeeExperienceFromRequest(w, r)
	if !ok {
		return
	}
	next, ok := c.experienceFromBody(w, r, employee)
	if !ok {
		return
	}
	experienceUpdates := map[string]any{
		"company_name":     next.CompanyName,
		"position":         next.Position,
		"start_date":       next.StartDate,
		"end_date":         next.EndDate,
		"responsibilities": next.Responsibilities,
	}
	if err := c.DB.Model(&row).Updates(experienceUpdates).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to update employee experience")
		return
	}
	c.DB.First(&row, "id = ?", row.ID)
	corecontrollers.WriteJSON(w, http.StatusOK, row)
}

func (c Construct) DeleteEmployeeExperience(w http.ResponseWriter, r *http.Request) {
	_, row, ok := c.employeeExperienceFromRequest(w, r)
	if !ok {
		return
	}
	if err := c.DB.Delete(&row).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to delete employee experience")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (c Construct) ListEmployeeDocuments(w http.ResponseWriter, r *http.Request) {
	employee, ok := c.employeeFromRouteEmployeeID(w, r)
	if !ok {
		return
	}
	var rows []models.EmployeeDocument
	if err := c.DB.Where("tenant_id = ? AND employee_id = ?", employee.TenantID, employee.ID).Order("created_at DESC").Find(&rows).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to list employee documents")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, rows)
}

func (c Construct) CreateEmployeeDocument(w http.ResponseWriter, r *http.Request) {
	employee, ok := c.employeeFromRouteEmployeeID(w, r)
	if !ok {
		return
	}
	row, ok := c.documentFromBody(w, r, employee)
	if !ok {
		return
	}
	if err := c.DB.Create(&row).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to create employee document")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusCreated, row)
}

func (c Construct) UpdateEmployeeDocument(w http.ResponseWriter, r *http.Request) {
	employee, row, ok := c.employeeDocumentFromRequest(w, r)
	if !ok {
		return
	}
	next, ok := c.documentFromBody(w, r, employee)
	if !ok {
		return
	}
	if err := c.DB.Model(&row).Updates(next).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to update employee document")
		return
	}
	c.DB.First(&row, "id = ?", row.ID)
	corecontrollers.WriteJSON(w, http.StatusOK, row)
}

func (c Construct) DeleteEmployeeDocument(w http.ResponseWriter, r *http.Request) {
	_, row, ok := c.employeeDocumentFromRequest(w, r)
	if !ok {
		return
	}
	if err := c.DB.Delete(&row).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to delete employee document")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (c Construct) employeeFromRouteEmployeeID(w http.ResponseWriter, r *http.Request) (models.Employee, bool) {
	tenantID := middlewares.GetTenantID(r)
	employeeID, err := uuid.Parse(mux.Vars(r)["employee_id"])
	if tenantID == uuid.Nil || err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid employee id")
		return models.Employee{}, false
	}
	var employee models.Employee
	if err := c.DB.Where("tenant_id = ? AND id = ?", tenantID, employeeID).First(&employee).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusNotFound, "employee not found")
		return models.Employee{}, false
	}
	if middlewares.TenantHRStaffFromClaims(middlewares.GetUserClaims(r)) {
		return employee, true
	}
	userUUID, err := uuid.Parse(middlewares.GetUserUUID(r))
	if err != nil || employee.UserID == nil || *employee.UserID != userUUID {
		corecontrollers.WriteError(w, http.StatusForbidden, "you may only access your own employee record")
		return models.Employee{}, false
	}
	return employee, true
}

func (c Construct) employeeAddressFromRequest(w http.ResponseWriter, r *http.Request) (models.Employee, models.EmployeeAddress, bool) {
	employee, ok := c.employeeFromRouteEmployeeID(w, r)
	if !ok {
		return employee, models.EmployeeAddress{}, false
	}
	var row models.EmployeeAddress
	if !c.childFromRequest(w, r, employee, "address_id", &row) {
		return employee, row, false
	}
	return employee, row, true
}

func (c Construct) employeeBankFromRequest(w http.ResponseWriter, r *http.Request) (models.Employee, models.EmployeeBank, bool) {
	employee, ok := c.employeeFromRouteEmployeeID(w, r)
	if !ok {
		return employee, models.EmployeeBank{}, false
	}
	var row models.EmployeeBank
	if !c.childFromRequest(w, r, employee, "bank_id", &row) {
		return employee, row, false
	}
	return employee, row, true
}

func (c Construct) employeeEducationFromRequest(w http.ResponseWriter, r *http.Request) (models.Employee, models.EmployeeEducation, bool) {
	employee, ok := c.employeeFromRouteEmployeeID(w, r)
	if !ok {
		return employee, models.EmployeeEducation{}, false
	}
	var row models.EmployeeEducation
	if !c.childFromRequest(w, r, employee, "education_id", &row) {
		return employee, row, false
	}
	return employee, row, true
}

func (c Construct) employeeExperienceFromRequest(w http.ResponseWriter, r *http.Request) (models.Employee, models.EmployeeExperience, bool) {
	employee, ok := c.employeeFromRouteEmployeeID(w, r)
	if !ok {
		return employee, models.EmployeeExperience{}, false
	}
	var row models.EmployeeExperience
	if !c.childFromRequest(w, r, employee, "experience_id", &row) {
		return employee, row, false
	}
	return employee, row, true
}

func (c Construct) employeeDocumentFromRequest(w http.ResponseWriter, r *http.Request) (models.Employee, models.EmployeeDocument, bool) {
	employee, ok := c.employeeFromRouteEmployeeID(w, r)
	if !ok {
		return employee, models.EmployeeDocument{}, false
	}
	var row models.EmployeeDocument
	if !c.childFromRequest(w, r, employee, "document_id", &row) {
		return employee, row, false
	}
	return employee, row, true
}

func (c Construct) childFromRequest(w http.ResponseWriter, r *http.Request, employee models.Employee, key string, dest any) bool {
	id, err := uuid.Parse(mux.Vars(r)[key])
	if err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid "+key)
		return false
	}
	if err := c.DB.Where("tenant_id = ? AND employee_id = ? AND id = ?", employee.TenantID, employee.ID, id).First(dest).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusNotFound, "record not found")
		return false
	}
	return true
}

func (c Construct) educationFromBody(w http.ResponseWriter, r *http.Request, employee models.Employee) (models.EmployeeEducation, bool) {
	var req educationRequest
	if !corecontrollers.DecodeJSON(r, &req) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid request body")
		return models.EmployeeEducation{}, false
	}
	startDate, ok := optionalDate(w, req.StartDate, "start_date")
	if !ok {
		return models.EmployeeEducation{}, false
	}
	endDate, ok := optionalDate(w, req.EndDate, "end_date")
	if !ok {
		return models.EmployeeEducation{}, false
	}
	return models.EmployeeEducation{
		TenantID:      employee.TenantID,
		EmployeeID:    employee.ID,
		Institution:   strings.TrimSpace(req.Institution),
		Qualification: strings.TrimSpace(req.Qualification),
		FieldOfStudy:  strings.TrimSpace(req.FieldOfStudy),
		StartDate:     startDate,
		EndDate:       endDate,
		IsHighest:     req.IsHighest,
	}, true
}

func (c Construct) experienceFromBody(w http.ResponseWriter, r *http.Request, employee models.Employee) (models.EmployeeExperience, bool) {
	var req experienceRequest
	if !corecontrollers.DecodeJSON(r, &req) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid request body")
		return models.EmployeeExperience{}, false
	}
	startDate, ok := optionalDate(w, req.StartDate, "start_date")
	if !ok {
		return models.EmployeeExperience{}, false
	}
	endDate, ok := optionalDate(w, req.EndDate, "end_date")
	if !ok {
		return models.EmployeeExperience{}, false
	}
	return models.EmployeeExperience{
		TenantID:         employee.TenantID,
		EmployeeID:       employee.ID,
		CompanyName:      strings.TrimSpace(req.CompanyName),
		Position:         strings.TrimSpace(req.Position),
		StartDate:        startDate,
		EndDate:          endDate,
		Responsibilities: strings.TrimSpace(req.Responsibilities),
	}, true
}

func (c Construct) documentFromBody(w http.ResponseWriter, r *http.Request, employee models.Employee) (models.EmployeeDocument, bool) {
	var req documentRequest
	if !corecontrollers.DecodeJSON(r, &req) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid request body")
		return models.EmployeeDocument{}, false
	}
	if strings.TrimSpace(req.FileURL) == "" {
		corecontrollers.WriteError(w, http.StatusBadRequest, "file_url is required")
		return models.EmployeeDocument{}, false
	}
	expiryDate, ok := optionalDate(w, req.ExpiryDate, "expiry_date")
	if !ok {
		return models.EmployeeDocument{}, false
	}
	uploadedBy := employee.UserID
	return models.EmployeeDocument{
		TenantID:     employee.TenantID,
		EmployeeID:   employee.ID,
		DocumentType: strings.TrimSpace(req.DocumentType),
		FileURL:      strings.TrimSpace(req.FileURL),
		FileName:     strings.TrimSpace(req.FileName),
		ExpiryDate:   expiryDate,
		IsVerified:   req.IsVerified,
		UploadedBy:   uploadedBy,
		UploadedAt:   time.Now().UTC(),
	}, true
}
