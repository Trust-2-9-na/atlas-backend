package controllers

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	corecontrollers "atlas-erp/services/core/controllers"
	"atlas-erp/services/core/middlewares"
	coremodels "atlas-erp/services/core/models"
	"atlas-erp/services/core/utils"
	attendancemodels "atlas-erp/services/modules/hr/attendance/models"
	"atlas-erp/services/modules/hr/employee_biodata/models"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
	"gorm.io/gorm"
)

type Construct struct {
	DB *gorm.DB
}

type createEmployeeRequest struct {
	EmployeeNumber        *string                 `json:"employee_number,omitempty"`
	InviteEmail           string                  `json:"invite_email"`
	NationalID            string                  `json:"national_id"`
	NationalIDType        string                  `json:"national_id_type"`
	FirstName             string                  `json:"first_name"`
	MiddleName            string                  `json:"middle_name"`
	LastName              string                  `json:"last_name"`
	DateOfBirth           string                  `json:"date_of_birth"`
	Gender                string                  `json:"gender"`
	MaritalStatus         string                  `json:"marital_status"`
	Nationality           string                  `json:"nationality"`
	Religion              string                  `json:"religion"`
	PersonalEmail         string                  `json:"personal_email"`
	WorkEmail             string                  `json:"work_email"`
	PhoneNumber           string                  `json:"phone_number"`
	EmergencyContactName  string                  `json:"emergency_contact_name"`
	EmergencyContactPhone string                  `json:"emergency_contact_phone"`
	EmploymentStatus      models.EmploymentStatus `json:"employment_status"`
	EmploymentType        string                  `json:"employment_type"`
	HireDate              string                  `json:"hire_date"`
	ConfirmationDate      string                  `json:"confirmation_date"`
	TerminationDate       string                  `json:"termination_date"`
	JobTitle              string                  `json:"job_title"`
	DepartmentID          *uuid.UUID              `json:"department_id,omitempty"`
	BranchID              *uuid.UUID              `json:"branch_id,omitempty"`
	ManagerID             *uuid.UUID              `json:"manager_id,omitempty"`
	AllowSelfService      *bool                   `json:"allow_self_service,omitempty"`
	CanUpdateContact      *bool                   `json:"can_update_contact,omitempty"`
	CanUpdatePhoto        *bool                   `json:"can_update_photo,omitempty"`
	ProfilePhotoURL       string                  `json:"profile_photo_url"`
	SignatureURL          string                  `json:"signature_url"`
	IsActive              *bool                   `json:"is_active,omitempty"`
}

type updateEmployeeRequest struct {
	EmployeeNumber        *string                  `json:"employee_number,omitempty"`
	NationalID            *string                  `json:"national_id,omitempty"`
	NationalIDType        *string                  `json:"national_id_type,omitempty"`
	FirstName             *string                  `json:"first_name,omitempty"`
	MiddleName            *string                  `json:"middle_name,omitempty"`
	LastName              *string                  `json:"last_name,omitempty"`
	DateOfBirth           *string                  `json:"date_of_birth,omitempty"`
	Gender                *string                  `json:"gender,omitempty"`
	MaritalStatus         *string                  `json:"marital_status,omitempty"`
	Nationality           *string                  `json:"nationality,omitempty"`
	Religion              *string                  `json:"religion,omitempty"`
	PersonalEmail         *string                  `json:"personal_email,omitempty"`
	WorkEmail             *string                  `json:"work_email,omitempty"`
	PhoneNumber           *string                  `json:"phone_number,omitempty"`
	EmergencyContactName  *string                  `json:"emergency_contact_name,omitempty"`
	EmergencyContactPhone *string                  `json:"emergency_contact_phone,omitempty"`
	EmploymentStatus      *models.EmploymentStatus `json:"employment_status,omitempty"`
	EmploymentType        *string                  `json:"employment_type,omitempty"`
	HireDate              *string                  `json:"hire_date,omitempty"`
	ConfirmationDate      *string                  `json:"confirmation_date,omitempty"`
	TerminationDate       *string                  `json:"termination_date,omitempty"`
	JobTitle              *string                  `json:"job_title,omitempty"`
	DepartmentID          *uuid.UUID               `json:"department_id,omitempty"`
	BranchID              *uuid.UUID               `json:"branch_id,omitempty"`
	ManagerID             *uuid.UUID               `json:"manager_id,omitempty"`
	AllowSelfService      *bool                    `json:"allow_self_service,omitempty"`
	CanUpdateContact      *bool                    `json:"can_update_contact,omitempty"`
	CanUpdatePhoto        *bool                    `json:"can_update_photo,omitempty"`
	ProfilePhotoURL       *string                  `json:"profile_photo_url,omitempty"`
	SignatureURL          *string                  `json:"signature_url,omitempty"`
	IsActive              *bool                    `json:"is_active,omitempty"`
}

type employeeLifecycleRequest struct {
	Reason string `json:"reason"`
}

type bulkEmployeeLifecycleRequest struct {
	EmployeeIDs []uuid.UUID `json:"employee_ids"`
	Reason      string      `json:"reason"`
}

type employeeQRPayload struct {
	Version    int       `json:"version"`
	Type       string    `json:"type"`
	TenantID   uuid.UUID `json:"tenant_id"`
	EmployeeID uuid.UUID `json:"employee_id"`
	CardUID    string    `json:"card_uid"`
}

func (c Construct) Status(w http.ResponseWriter, r *http.Request) {
	corecontrollers.WriteJSON(w, http.StatusOK, map[string]string{
		"module":    "hr",
		"submodule": "employee_biodata",
		"status":    "ready",
	})
}

func (c Construct) ListEmployees(w http.ResponseWriter, r *http.Request) {
	tenantID := middlewares.GetTenantID(r)
	if tenantID == uuid.Nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "tenant context missing")
		return
	}

	query := c.DB.Where("tenant_id = ?", tenantID)
	if status := strings.TrimSpace(r.URL.Query().Get("employment_status")); status != "" {
		query = query.Where("employment_status = ?", status)
	}
	if departmentID := strings.TrimSpace(r.URL.Query().Get("department_id")); departmentID != "" {
		parsed, err := uuid.Parse(departmentID)
		if err != nil {
			corecontrollers.WriteError(w, http.StatusBadRequest, "invalid department_id")
			return
		}
		query = query.Where("department_id = ?", parsed)
	}
	if branchID := strings.TrimSpace(r.URL.Query().Get("branch_id")); branchID != "" {
		parsed, err := uuid.Parse(branchID)
		if err != nil {
			corecontrollers.WriteError(w, http.StatusBadRequest, "invalid branch_id")
			return
		}
		query = query.Where("branch_id = ?", parsed)
	}
	if search := strings.TrimSpace(r.URL.Query().Get("search")); search != "" {
		like := "%" + strings.ToLower(search) + "%"
		query = query.Where(
			"LOWER(first_name) LIKE ? OR LOWER(last_name) LIKE ? OR LOWER(employee_code) LIKE ? OR LOWER(work_email) LIKE ?",
			like,
			like,
			like,
			like,
		)
	}

	var employees []models.Employee
	if err := query.Order("created_at DESC").Find(&employees).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to list employees")
		return
	}

	corecontrollers.WriteJSON(w, http.StatusOK, employees)
}

func (c Construct) CreateEmployee(w http.ResponseWriter, r *http.Request) {
	tenantID := middlewares.GetTenantID(r)
	userID, err := uuid.Parse(middlewares.GetUserUUID(r))
	if tenantID == uuid.Nil || err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "tenant or user context missing")
		return
	}

	var req createEmployeeRequest
	if !corecontrollers.DecodeJSON(r, &req) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	hireDate, ok := requiredDate(w, req.HireDate, "hire_date")
	if !ok {
		return
	}
	dateOfBirth, ok := optionalDate(w, req.DateOfBirth, "date_of_birth")
	if !ok {
		return
	}
	confirmationDate, ok := optionalDate(w, req.ConfirmationDate, "confirmation_date")
	if !ok {
		return
	}
	terminationDate, ok := optionalDate(w, req.TerminationDate, "termination_date")
	if !ok {
		return
	}
	if !c.validateEmployeeRequest(w, tenantID, uuid.Nil, req.FirstName, req.LastName, req.PersonalEmail, req.WorkEmail, req.EmploymentStatus, req.DepartmentID, req.BranchID, req.ManagerID) {
		return
	}
	inviteEmail := employeeInviteEmail(req.InviteEmail, req.WorkEmail, req.PersonalEmail)
	if inviteEmail == "" || !utils.IsValidEmail(inviteEmail) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invite_email or work_email is required and must be valid")
		return
	}

	employee := models.Employee{
		TenantID:              tenantID,
		EmployeeNumber:        cleanStringPtr(req.EmployeeNumber),
		NationalID:            strings.TrimSpace(req.NationalID),
		NationalIDType:        strings.TrimSpace(req.NationalIDType),
		FirstName:             strings.TrimSpace(req.FirstName),
		MiddleName:            strings.TrimSpace(req.MiddleName),
		LastName:              strings.TrimSpace(req.LastName),
		DateOfBirth:           dateOfBirth,
		Gender:                strings.TrimSpace(req.Gender),
		MaritalStatus:         strings.TrimSpace(req.MaritalStatus),
		Nationality:           defaultString(req.Nationality, "Zambia"),
		Religion:              strings.TrimSpace(req.Religion),
		PersonalEmail:         strings.TrimSpace(req.PersonalEmail),
		WorkEmail:             strings.TrimSpace(req.WorkEmail),
		PhoneNumber:           strings.TrimSpace(req.PhoneNumber),
		EmergencyContactName:  strings.TrimSpace(req.EmergencyContactName),
		EmergencyContactPhone: strings.TrimSpace(req.EmergencyContactPhone),
		EmploymentStatus:      defaultEmploymentStatus(req.EmploymentStatus),
		EmploymentType:        strings.TrimSpace(req.EmploymentType),
		HireDate:              hireDate,
		ConfirmationDate:      confirmationDate,
		TerminationDate:       terminationDate,
		JobTitle:              strings.TrimSpace(req.JobTitle),
		DepartmentID:          req.DepartmentID,
		BranchID:              req.BranchID,
		ManagerID:             req.ManagerID,
		AllowSelfService:      boolDefault(req.AllowSelfService, true),
		CanUpdateContact:      boolDefault(req.CanUpdateContact, true),
		CanUpdatePhoto:        boolDefault(req.CanUpdatePhoto, true),
		ProfilePhotoURL:       strings.TrimSpace(req.ProfilePhotoURL),
		SignatureURL:          strings.TrimSpace(req.SignatureURL),
		IsActive:              boolDefault(req.IsActive, true),
		CreatedBy:             &userID,
		UpdatedBy:             &userID,
	}

	var inviteToken string
	var invite any
	var employeeCard attendancemodels.EmployeeCard
	err = c.DB.Transaction(func(tx *gorm.DB) error {
		inviteController := corecontrollers.Construct{DB: tx}
		createdInvite, token, err := inviteController.CreateUserInvite(tenantID, inviteEmail, employeeFullName(employee), "employee", &userID)
		if err != nil {
			return err
		}
		employee.UserID = &createdInvite.UserID
		if err := tx.Create(&employee).Error; err != nil {
			return err
		}
		card, err := newEmployeeQRCard(tenantID, employee.ID)
		if err != nil {
			return err
		}
		if err := tx.Create(&card).Error; err != nil {
			return err
		}
		invite = createdInvite
		inviteToken = token
		employeeCard = card
		return nil
	})
	if err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "failed to create employee invite: "+err.Error())
		return
	}

	response := map[string]any{
		"employee": employee,
		"qr_card":  employeeCard,
		"invite":   invite,
		"token":    inviteToken,
	}
	if emailErr := corecontrollers.SendInviteEmail(inviteEmail, inviteToken); emailErr != nil {
		response["email_error"] = emailErr.Error()
	}

	corecontrollers.WriteJSON(w, http.StatusCreated, response)
}

func (c Construct) GetEmployee(w http.ResponseWriter, r *http.Request) {
	employee, ok := c.employeeFromRequest(w, r)
	if !ok {
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, employee)
}

func (c Construct) GetMyEmployeeProfile(w http.ResponseWriter, r *http.Request) {
	employee, ok := c.employeeFromCurrentUser(w, r)
	if !ok {
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, employee)
}

func (c Construct) UpdateMyEmployeeProfile(w http.ResponseWriter, r *http.Request) {
	employee, ok := c.employeeFromCurrentUser(w, r)
	if !ok {
		return
	}

	var req updateEmployeeRequest
	if !corecontrollers.DecodeJSON(r, &req) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	updates := map[string]any{"updated_by": *employee.UserID}
	if req.NationalID != nil {
		updates["national_id"] = strings.TrimSpace(*req.NationalID)
	}
	if req.NationalIDType != nil {
		updates["national_id_type"] = strings.TrimSpace(*req.NationalIDType)
	}
	if req.DateOfBirth != nil {
		date, ok := optionalDate(w, *req.DateOfBirth, "date_of_birth")
		if !ok {
			return
		}
		updates["date_of_birth"] = date
	}
	if req.Gender != nil {
		updates["gender"] = strings.TrimSpace(*req.Gender)
	}
	if req.MaritalStatus != nil {
		updates["marital_status"] = strings.TrimSpace(*req.MaritalStatus)
	}
	if req.Nationality != nil {
		updates["nationality"] = defaultString(*req.Nationality, "Zambia")
	}
	if req.Religion != nil {
		updates["religion"] = strings.TrimSpace(*req.Religion)
	}
	if req.PersonalEmail != nil {
		email := strings.TrimSpace(*req.PersonalEmail)
		if email != "" && !utils.IsValidEmail(email) {
			corecontrollers.WriteError(w, http.StatusBadRequest, "personal_email must be valid")
			return
		}
		updates["personal_email"] = email
	}
	if req.PhoneNumber != nil {
		updates["phone_number"] = strings.TrimSpace(*req.PhoneNumber)
	}
	if req.EmergencyContactName != nil {
		updates["emergency_contact_name"] = strings.TrimSpace(*req.EmergencyContactName)
	}
	if req.EmergencyContactPhone != nil {
		updates["emergency_contact_phone"] = strings.TrimSpace(*req.EmergencyContactPhone)
	}
	if req.ProfilePhotoURL != nil && employee.CanUpdatePhoto {
		updates["profile_photo_url"] = strings.TrimSpace(*req.ProfilePhotoURL)
	}
	if req.SignatureURL != nil {
		updates["signature_url"] = strings.TrimSpace(*req.SignatureURL)
	}
	if len(updates) == 1 {
		corecontrollers.WriteError(w, http.StatusBadRequest, "no profile fields provided")
		return
	}

	if err := c.DB.Model(&employee).Updates(updates).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to update employee profile")
		return
	}
	if err := c.DB.First(&employee, "id = ?", employee.ID).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to reload employee profile")
		return
	}

	corecontrollers.WriteJSON(w, http.StatusOK, employee)
}

func (c Construct) UpdateEmployee(w http.ResponseWriter, r *http.Request) {
	employee, ok := c.employeeFromRequest(w, r)
	if !ok {
		return
	}
	userID, err := uuid.Parse(middlewares.GetUserUUID(r))
	if err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "user context missing")
		return
	}

	var req updateEmployeeRequest
	if !corecontrollers.DecodeJSON(r, &req) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	updates := map[string]any{"updated_by": userID}
	if req.EmployeeNumber != nil {
		updates["employee_code"] = cleanStringPtr(req.EmployeeNumber)
	}
	if req.NationalID != nil {
		updates["national_id"] = strings.TrimSpace(*req.NationalID)
	}
	if req.NationalIDType != nil {
		updates["national_id_type"] = strings.TrimSpace(*req.NationalIDType)
	}
	if req.FirstName != nil {
		firstName := strings.TrimSpace(*req.FirstName)
		if firstName == "" {
			corecontrollers.WriteError(w, http.StatusBadRequest, "first_name is required")
			return
		}
		updates["first_name"] = firstName
	}
	if req.MiddleName != nil {
		updates["middle_name"] = strings.TrimSpace(*req.MiddleName)
	}
	if req.LastName != nil {
		lastName := strings.TrimSpace(*req.LastName)
		if lastName == "" {
			corecontrollers.WriteError(w, http.StatusBadRequest, "last_name is required")
			return
		}
		updates["last_name"] = lastName
	}
	if req.DateOfBirth != nil {
		date, ok := optionalDate(w, *req.DateOfBirth, "date_of_birth")
		if !ok {
			return
		}
		updates["date_of_birth"] = date
	}
	if req.Gender != nil {
		updates["gender"] = strings.TrimSpace(*req.Gender)
	}
	if req.MaritalStatus != nil {
		updates["marital_status"] = strings.TrimSpace(*req.MaritalStatus)
	}
	if req.Nationality != nil {
		updates["nationality"] = defaultString(*req.Nationality, "Zambia")
	}
	if req.Religion != nil {
		updates["religion"] = strings.TrimSpace(*req.Religion)
	}
	if req.PersonalEmail != nil {
		email := strings.TrimSpace(*req.PersonalEmail)
		if email != "" && !utils.IsValidEmail(email) {
			corecontrollers.WriteError(w, http.StatusBadRequest, "personal_email must be valid")
			return
		}
		updates["personal_email"] = email
	}
	if req.WorkEmail != nil {
		email := strings.TrimSpace(*req.WorkEmail)
		if email != "" && !utils.IsValidEmail(email) {
			corecontrollers.WriteError(w, http.StatusBadRequest, "work_email must be valid")
			return
		}
		updates["work_email"] = email
	}
	if req.PhoneNumber != nil {
		updates["phone_number"] = strings.TrimSpace(*req.PhoneNumber)
	}
	if req.EmergencyContactName != nil {
		updates["emergency_contact_name"] = strings.TrimSpace(*req.EmergencyContactName)
	}
	if req.EmergencyContactPhone != nil {
		updates["emergency_contact_phone"] = strings.TrimSpace(*req.EmergencyContactPhone)
	}
	if req.EmploymentStatus != nil {
		if !isValidEmploymentStatus(*req.EmploymentStatus) {
			corecontrollers.WriteError(w, http.StatusBadRequest, "invalid employment_status")
			return
		}
		updates["employment_status"] = *req.EmploymentStatus
	}
	if req.EmploymentType != nil {
		updates["employment_type"] = strings.TrimSpace(*req.EmploymentType)
	}
	if req.HireDate != nil {
		date, ok := requiredDate(w, *req.HireDate, "hire_date")
		if !ok {
			return
		}
		updates["hire_date"] = date
	}
	if req.ConfirmationDate != nil {
		date, ok := optionalDate(w, *req.ConfirmationDate, "confirmation_date")
		if !ok {
			return
		}
		updates["confirmation_date"] = date
	}
	if req.TerminationDate != nil {
		date, ok := optionalDate(w, *req.TerminationDate, "termination_date")
		if !ok {
			return
		}
		updates["termination_date"] = date
	}
	if req.JobTitle != nil {
		updates["job_title"] = strings.TrimSpace(*req.JobTitle)
	}
	if req.DepartmentID != nil {
		if !c.departmentExists(employee.TenantID, *req.DepartmentID) {
			corecontrollers.WriteError(w, http.StatusBadRequest, "department not found")
			return
		}
		updates["department_id"] = *req.DepartmentID
	}
	if req.BranchID != nil {
		if !c.branchExists(employee.TenantID, *req.BranchID) {
			corecontrollers.WriteError(w, http.StatusBadRequest, "branch not found")
			return
		}
		updates["branch_id"] = *req.BranchID
	}
	if req.ManagerID != nil {
		if *req.ManagerID == employee.ID {
			corecontrollers.WriteError(w, http.StatusBadRequest, "employee cannot manage themselves")
			return
		}
		if !c.employeeExists(employee.TenantID, *req.ManagerID) {
			corecontrollers.WriteError(w, http.StatusBadRequest, "manager not found")
			return
		}
		updates["manager_id"] = *req.ManagerID
	}
	if req.AllowSelfService != nil {
		updates["allow_self_service"] = *req.AllowSelfService
	}
	if req.CanUpdateContact != nil {
		updates["can_update_contact"] = *req.CanUpdateContact
	}
	if req.CanUpdatePhoto != nil {
		updates["can_update_photo"] = *req.CanUpdatePhoto
	}
	if req.ProfilePhotoURL != nil {
		updates["profile_photo_url"] = strings.TrimSpace(*req.ProfilePhotoURL)
	}
	if req.SignatureURL != nil {
		updates["signature_url"] = strings.TrimSpace(*req.SignatureURL)
	}
	if req.IsActive != nil {
		updates["is_active"] = *req.IsActive
	}
	if len(updates) == 1 {
		corecontrollers.WriteError(w, http.StatusBadRequest, "no employee fields provided")
		return
	}

	nextDept := employee.DepartmentID
	if req.DepartmentID != nil {
		nextDept = req.DepartmentID
	}
	nextBranch := employee.BranchID
	if req.BranchID != nil {
		nextBranch = req.BranchID
	}
	if !c.enforceEmployeeDeptBranchAlignment(w, employee.TenantID, nextDept, nextBranch) {
		return
	}

	if err := c.DB.Model(&employee).Updates(updates).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to update employee")
		return
	}
	if err := c.DB.First(&employee, "id = ?", employee.ID).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to reload employee")
		return
	}

	corecontrollers.WriteJSON(w, http.StatusOK, employee)
}

func (c Construct) DeleteEmployee(w http.ResponseWriter, r *http.Request) {
	corecontrollers.WriteError(w, http.StatusMethodNotAllowed, "employees cannot be deleted; suspend, terminate, or deactivate the employee instead")
}

func (c Construct) SuspendEmployee(w http.ResponseWriter, r *http.Request) {
	employee, ok := c.employeeFromRequest(w, r)
	if !ok {
		return
	}
	var req employeeLifecycleRequest
	_ = corecontrollers.DecodeJSON(r, &req)

	if err := c.setEmployeeSuspension(employee, true); err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to suspend employee")
		return
	}

	if err := c.DB.First(&employee, "id = ?", employee.ID).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to reload employee")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, map[string]any{
		"employee": employee,
		"reason":   strings.TrimSpace(req.Reason),
		"status":   "suspended",
	})
}

func (c Construct) LiftEmployeeSuspension(w http.ResponseWriter, r *http.Request) {
	employee, ok := c.employeeFromRequest(w, r)
	if !ok {
		return
	}
	var req employeeLifecycleRequest
	_ = corecontrollers.DecodeJSON(r, &req)

	if err := c.setEmployeeSuspension(employee, false); err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to lift employee suspension")
		return
	}

	if err := c.DB.First(&employee, "id = ?", employee.ID).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to reload employee")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, map[string]any{
		"employee": employee,
		"reason":   strings.TrimSpace(req.Reason),
		"status":   "active",
	})
}

func (c Construct) BulkSuspendEmployees(w http.ResponseWriter, r *http.Request) {
	c.bulkSetEmployeeSuspension(w, r, true)
}

func (c Construct) BulkLiftEmployeeSuspension(w http.ResponseWriter, r *http.Request) {
	c.bulkSetEmployeeSuspension(w, r, false)
}

func (c Construct) bulkSetEmployeeSuspension(w http.ResponseWriter, r *http.Request, suspended bool) {
	tenantID := middlewares.GetTenantID(r)
	if tenantID == uuid.Nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "tenant context missing")
		return
	}

	var req bulkEmployeeLifecycleRequest
	if !corecontrollers.DecodeJSON(r, &req) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	employeeIDs := uniqueUUIDs(req.EmployeeIDs)
	if len(employeeIDs) == 0 {
		corecontrollers.WriteError(w, http.StatusBadRequest, "employee_ids is required")
		return
	}

	var employees []models.Employee
	if err := c.DB.Where("tenant_id = ? AND id IN ?", tenantID, employeeIDs).Find(&employees).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to load employees")
		return
	}
	if len(employees) != len(employeeIDs) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "one or more employees were not found")
		return
	}

	if err := c.DB.Transaction(func(tx *gorm.DB) error {
		for _, employee := range employees {
			if err := c.setEmployeeSuspensionWithDB(tx, employee, suspended); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to update employee suspension")
		return
	}

	status := "active"
	if suspended {
		status = "suspended"
	}
	corecontrollers.WriteJSON(w, http.StatusOK, map[string]any{
		"employee_ids": employeeIDs,
		"count":        len(employeeIDs),
		"reason":       strings.TrimSpace(req.Reason),
		"status":       status,
	})
}

func (c Construct) setEmployeeSuspension(employee models.Employee, suspended bool) error {
	return c.DB.Transaction(func(tx *gorm.DB) error {
		return c.setEmployeeSuspensionWithDB(tx, employee, suspended)
	})
}

func (c Construct) setEmployeeSuspensionWithDB(tx *gorm.DB, employee models.Employee, suspended bool) error {
	employeeStatus := models.EmploymentStatusActive
	userStatus := coremodels.UserStatusActive
	isActive := true
	if suspended {
		employeeStatus = models.EmploymentStatusSuspended
		userStatus = coremodels.UserStatusDisabled
		isActive = false
	}

	if err := tx.Model(&employee).Updates(map[string]any{
		"employment_status": employeeStatus,
		"is_active":         isActive,
	}).Error; err != nil {
		return err
	}
	if employee.UserID == nil {
		return nil
	}
	if err := tx.Model(&coremodels.User{}).Where("id = ?", *employee.UserID).Update("status", userStatus).Error; err != nil {
		return err
	}
	if suspended {
		return tx.Model(&coremodels.Session{}).Where("user_id = ? AND is_active = ?", *employee.UserID, true).Update("is_active", false).Error
	}
	return nil
}

func (c Construct) employeeFromRequest(w http.ResponseWriter, r *http.Request) (models.Employee, bool) {
	tenantID := middlewares.GetTenantID(r)
	if tenantID == uuid.Nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "tenant context missing")
		return models.Employee{}, false
	}

	id, err := uuid.Parse(mux.Vars(r)["id"])
	if err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid employee id")
		return models.Employee{}, false
	}

	var employee models.Employee
	if err := c.DB.Where("id = ? AND tenant_id = ?", id, tenantID).First(&employee).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusNotFound, "employee not found")
		return models.Employee{}, false
	}

	return employee, true
}

func (c Construct) employeeFromCurrentUser(w http.ResponseWriter, r *http.Request) (models.Employee, bool) {
	tenantID := middlewares.GetTenantID(r)
	userID, err := uuid.Parse(middlewares.GetUserUUID(r))
	if tenantID == uuid.Nil || err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "tenant or user context missing")
		return models.Employee{}, false
	}

	var employee models.Employee
	if err := c.DB.Where("tenant_id = ? AND user_id = ?", tenantID, userID).First(&employee).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusNotFound, "employee profile not found")
		return models.Employee{}, false
	}

	return employee, true
}

func (c Construct) validateEmployeeRequest(w http.ResponseWriter, tenantID, employeeID uuid.UUID, firstName, lastName, personalEmail, workEmail string, status models.EmploymentStatus, departmentID, branchID, managerID *uuid.UUID) bool {
	if strings.TrimSpace(firstName) == "" {
		corecontrollers.WriteError(w, http.StatusBadRequest, "first_name is required")
		return false
	}
	if strings.TrimSpace(lastName) == "" {
		corecontrollers.WriteError(w, http.StatusBadRequest, "last_name is required")
		return false
	}
	if personalEmail = strings.TrimSpace(personalEmail); personalEmail != "" && !utils.IsValidEmail(personalEmail) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "personal_email must be valid")
		return false
	}
	if workEmail = strings.TrimSpace(workEmail); workEmail != "" && !utils.IsValidEmail(workEmail) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "work_email must be valid")
		return false
	}
	if status != "" && !isValidEmploymentStatus(status) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid employment_status")
		return false
	}
	if departmentID != nil && !c.departmentExists(tenantID, *departmentID) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "department not found")
		return false
	}
	if branchID != nil && !c.branchExists(tenantID, *branchID) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "branch not found")
		return false
	}
	if !c.enforceEmployeeDeptBranchAlignment(w, tenantID, departmentID, branchID) {
		return false
	}
	if managerID != nil {
		if *managerID == employeeID {
			corecontrollers.WriteError(w, http.StatusBadRequest, "employee cannot manage themselves")
			return false
		}
		if !c.employeeExists(tenantID, *managerID) {
			corecontrollers.WriteError(w, http.StatusBadRequest, "manager not found")
			return false
		}
	}
	return true
}

func (c Construct) enforceEmployeeDeptBranchAlignment(w http.ResponseWriter, tenantID uuid.UUID, departmentID, branchID *uuid.UUID) bool {
	if departmentID == nil {
		return true
	}
	var dept models.Department
	if err := c.DB.Where("tenant_id = ? AND id = ?", tenantID, *departmentID).First(&dept).Error; err != nil {
		return true
	}
	if dept.BranchID == nil {
		return true
	}
	if branchID == nil || *branchID != *dept.BranchID {
		corecontrollers.WriteError(w, http.StatusBadRequest, "employee branch_id must match the department's branch")
		return false
	}
	return true
}

func (c Construct) departmentExists(tenantID, id uuid.UUID) bool {
	var count int64
	c.DB.Model(&models.Department{}).Where("tenant_id = ? AND id = ?", tenantID, id).Count(&count)
	return count > 0
}

func (c Construct) branchExists(tenantID, id uuid.UUID) bool {
	var count int64
	c.DB.Model(&models.Branch{}).Where("tenant_id = ? AND id = ?", tenantID, id).Count(&count)
	return count > 0
}

func (c Construct) employeeExists(tenantID, id uuid.UUID) bool {
	var count int64
	c.DB.Model(&models.Employee{}).Where("tenant_id = ? AND id = ?", tenantID, id).Count(&count)
	return count > 0
}

func requiredDate(w http.ResponseWriter, value, field string) (time.Time, bool) {
	parsed, err := parseDate(value)
	if err != nil || parsed == nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, field+" is required and must be YYYY-MM-DD")
		return time.Time{}, false
	}
	return *parsed, true
}

func optionalDate(w http.ResponseWriter, value, field string) (*time.Time, bool) {
	parsed, err := parseDate(value)
	if err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, field+" must be YYYY-MM-DD")
		return nil, false
	}
	return parsed, true
}

func parseDate(value string) (*time.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	parsed, err := time.Parse("2006-01-02", value)
	if err == nil {
		return &parsed, nil
	}
	parsed, err = time.Parse(time.RFC3339, value)
	if err != nil {
		return nil, err
	}
	return &parsed, nil
}

func cleanStringPtr(value *string) *string {
	if value == nil {
		return nil
	}
	cleaned := strings.TrimSpace(*value)
	if cleaned == "" {
		return nil
	}
	return &cleaned
}

func uniqueUUIDs(values []uuid.UUID) []uuid.UUID {
	seen := make(map[uuid.UUID]bool, len(values))
	result := make([]uuid.UUID, 0, len(values))
	for _, value := range values {
		if value == uuid.Nil || seen[value] {
			continue
		}
		seen[value] = true
		result = append(result, value)
	}
	return result
}

func newEmployeeQRCard(tenantID, employeeID uuid.UUID) (attendancemodels.EmployeeCard, error) {
	cardUID, err := newEmployeeCardUID()
	if err != nil {
		return attendancemodels.EmployeeCard{}, err
	}
	payload, err := json.Marshal(employeeQRPayload{
		Version:    1,
		Type:       "employee_attendance_qr",
		TenantID:   tenantID,
		EmployeeID: employeeID,
		CardUID:    cardUID,
	})
	if err != nil {
		return attendancemodels.EmployeeCard{}, err
	}
	now := time.Now()
	return attendancemodels.EmployeeCard{
		TenantID:   tenantID,
		EmployeeID: employeeID,
		CardType:   "QR",
		CardUID:    cardUID,
		QRData:     string(payload),
		IsActive:   true,
		IssuedDate: &now,
	}, nil
}

func newEmployeeCardUID() (string, error) {
	bytes := make([]byte, 24)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return "emp_" + hex.EncodeToString(bytes), nil
}

func employeeInviteEmail(inviteEmail, workEmail, personalEmail string) string {
	if email := strings.TrimSpace(inviteEmail); email != "" {
		return email
	}
	if email := strings.TrimSpace(workEmail); email != "" {
		return email
	}
	return strings.TrimSpace(personalEmail)
}

func employeeFullName(employee models.Employee) string {
	parts := []string{employee.FirstName, employee.MiddleName, employee.LastName}
	cleaned := make([]string, 0, len(parts))
	for _, part := range parts {
		if part = strings.TrimSpace(part); part != "" {
			cleaned = append(cleaned, part)
		}
	}
	return strings.Join(cleaned, " ")
}

func defaultString(value, fallback string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return fallback
	}
	return value
}

func boolDefault(value *bool, fallback bool) bool {
	if value == nil {
		return fallback
	}
	return *value
}

func defaultEmploymentStatus(status models.EmploymentStatus) models.EmploymentStatus {
	if status == "" {
		return models.EmploymentStatusActive
	}
	return status
}

func isValidEmploymentStatus(status models.EmploymentStatus) bool {
	switch status {
	case models.EmploymentStatusActive,
		models.EmploymentStatusInactive,
		models.EmploymentStatusSuspended,
		models.EmploymentStatusTerminated,
		models.EmploymentStatusResigned,
		models.EmploymentStatusRetired,
		models.EmploymentStatusOnLeave,
		models.EmploymentStatusProbation:
		return true
	default:
		return false
	}
}
