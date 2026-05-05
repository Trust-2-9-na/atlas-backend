package controllers

import (
	"net/http"
	"strings"

	corecontrollers "atlas-erp/services/core/controllers"
	"atlas-erp/services/core/middlewares"
	coremodels "atlas-erp/services/core/models"
	attendancemodels "atlas-erp/services/modules/hr/attendance/models"
	"atlas-erp/services/modules/hr/employee_biodata/models"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
	"gorm.io/gorm"
)

type profileCompletionResponse struct {
	IsComplete    bool     `json:"is_complete"`
	MissingFields []string `json:"missing_fields"`
}

func (c Construct) GetEmployeeProfileCompletion(w http.ResponseWriter, r *http.Request) {
	employee, ok := c.employeeFromRequest(w, r)
	if !ok {
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, employeeProfileCompletion(employee, true))
}

func (c Construct) GetMyProfileCompletion(w http.ResponseWriter, r *http.Request) {
	employee, ok := c.employeeFromCurrentUser(w, r)
	if !ok {
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, employeeProfileCompletion(employee, false))
}

func (c Construct) TerminateEmployees(w http.ResponseWriter, r *http.Request) {
	c.bulkSetEmploymentStatus(w, r, models.EmploymentStatusTerminated, false, true, "terminated")
}

func (c Construct) ResignEmployees(w http.ResponseWriter, r *http.Request) {
	c.bulkSetEmploymentStatus(w, r, models.EmploymentStatusResigned, false, true, "resigned")
}

func (c Construct) RetireEmployees(w http.ResponseWriter, r *http.Request) {
	c.bulkSetEmploymentStatus(w, r, models.EmploymentStatusRetired, false, true, "retired")
}

func (c Construct) bulkSetEmploymentStatus(w http.ResponseWriter, r *http.Request, status models.EmploymentStatus, isActive bool, disableUsers bool, responseStatus string) {
	employees, req, ok := c.employeesFromLifecycleRequest(w, r)
	if !ok {
		return
	}

	if err := c.DB.Transaction(func(tx *gorm.DB) error {
		for _, employee := range employees {
			if err := tx.Model(&employee).Updates(map[string]any{
				"employment_status": status,
				"is_active":         isActive,
			}).Error; err != nil {
				return err
			}
			if disableUsers && employee.UserID != nil {
				if err := tx.Model(&coremodels.User{}).Where("id = ?", *employee.UserID).Update("status", coremodels.UserStatusDisabled).Error; err != nil {
					return err
				}
				if err := tx.Model(&coremodels.Session{}).Where("user_id = ? AND is_active = ?", *employee.UserID, true).Update("is_active", false).Error; err != nil {
					return err
				}
			}
		}
		return nil
	}); err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to update employee lifecycle")
		return
	}

	corecontrollers.WriteJSON(w, http.StatusOK, map[string]any{
		"employee_ids": uniqueUUIDs(req.EmployeeIDs),
		"count":        len(uniqueUUIDs(req.EmployeeIDs)),
		"reason":       strings.TrimSpace(req.Reason),
		"status":       responseStatus,
	})
}

func (c Construct) ListEmployeeCards(w http.ResponseWriter, r *http.Request) {
	employee, ok := c.employeeFromRouteEmployeeID(w, r)
	if !ok {
		return
	}
	var cards []attendancemodels.EmployeeCard
	if err := c.DB.Where("tenant_id = ? AND employee_id = ?", employee.TenantID, employee.ID).Order("created_at DESC").Find(&cards).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to list employee cards")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, cards)
}

func (c Construct) RegenerateEmployeeCard(w http.ResponseWriter, r *http.Request) {
	employee, ok := c.employeeFromRouteEmployeeID(w, r)
	if !ok {
		return
	}
	card, err := newEmployeeQRCard(employee.TenantID, employee.ID)
	if err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to generate employee card")
		return
	}
	if err := c.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&attendancemodels.EmployeeCard{}).Where("tenant_id = ? AND employee_id = ? AND is_active = ?", employee.TenantID, employee.ID, true).Update("is_active", false).Error; err != nil {
			return err
		}
		return tx.Create(&card).Error
	}); err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to regenerate employee card")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusCreated, card)
}

func (c Construct) RevokeEmployeeCard(w http.ResponseWriter, r *http.Request) {
	employee, ok := c.employeeFromRouteEmployeeID(w, r)
	if !ok {
		return
	}
	cardID, err := uuid.Parse(mux.Vars(r)["card_id"])
	if err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid card id")
		return
	}
	var card attendancemodels.EmployeeCard
	if err := c.DB.Where("tenant_id = ? AND employee_id = ? AND id = ?", employee.TenantID, employee.ID, cardID).First(&card).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusNotFound, "employee card not found")
		return
	}
	if err := c.DB.Model(&card).Update("is_active", false).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to revoke employee card")
		return
	}
	card.IsActive = false
	corecontrollers.WriteJSON(w, http.StatusOK, card)
}

func (c Construct) employeesFromLifecycleRequest(w http.ResponseWriter, r *http.Request) ([]models.Employee, bulkEmployeeLifecycleRequest, bool) {
	tenantID := middlewares.GetTenantID(r)
	if tenantID == uuid.Nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "tenant context missing")
		return nil, bulkEmployeeLifecycleRequest{}, false
	}
	var req bulkEmployeeLifecycleRequest
	if !corecontrollers.DecodeJSON(r, &req) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid request body")
		return nil, req, false
	}
	employeeIDs := uniqueUUIDs(req.EmployeeIDs)
	if len(employeeIDs) == 0 {
		corecontrollers.WriteError(w, http.StatusBadRequest, "employee_ids is required")
		return nil, req, false
	}
	var employees []models.Employee
	if err := c.DB.Where("tenant_id = ? AND id IN ?", tenantID, employeeIDs).Find(&employees).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to load employees")
		return nil, req, false
	}
	if len(employees) != len(employeeIDs) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "one or more employees were not found")
		return nil, req, false
	}
	return employees, req, true
}

func employeeProfileCompletion(employee models.Employee, staffProfileCompletion bool) profileCompletionResponse {
	missing := make([]string, 0)
	if strings.TrimSpace(employee.FirstName) == "" {
		missing = append(missing, "first_name")
	}
	if strings.TrimSpace(employee.LastName) == "" {
		missing = append(missing, "last_name")
	}
	if strings.TrimSpace(employee.NationalID) == "" {
		missing = append(missing, "national_id")
	}
	if employee.DateOfBirth == nil {
		missing = append(missing, "date_of_birth")
	}
	if strings.TrimSpace(employee.Gender) == "" {
		missing = append(missing, "gender")
	}
	if strings.TrimSpace(employee.PhoneNumber) == "" {
		missing = append(missing, "phone_number")
	}
	if strings.TrimSpace(employee.EmergencyContactName) == "" {
		missing = append(missing, "emergency_contact_name")
	}
	if strings.TrimSpace(employee.EmergencyContactPhone) == "" {
		missing = append(missing, "emergency_contact_phone")
	}
	missingPhoto := strings.TrimSpace(employee.ProfilePhotoURL) == ""
	if missingPhoto && (staffProfileCompletion || employee.CanUpdatePhoto) {
		missing = append(missing, "profile_photo_url")
	}
	return profileCompletionResponse{
		IsComplete:    len(missing) == 0,
		MissingFields: missing,
	}
}
