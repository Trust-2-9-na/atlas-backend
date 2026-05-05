package routes

import (
	"net/http"

	"atlas-erp/services/core/middlewares"
	attendancecontrollers "atlas-erp/services/modules/hr/attendance/controllers"
	"atlas-erp/services/modules/hr/employee_biodata/controllers"

	"github.com/gorilla/mux"
	"gorm.io/gorm"
)

func RegisterRoutes(router *mux.Router, db *gorm.DB) {
	c := controllers.Construct{DB: db}
	attendanceC := attendancecontrollers.Construct{DB: db}

	router.HandleFunc("/employee-biodata", c.Status).Methods(http.MethodGet)

	// Self-service profile (linked employees.user_id)
	router.HandleFunc("/employee-biodata/employees/me", c.GetMyEmployeeProfile).Methods(http.MethodGet)
	router.HandleFunc("/employee-biodata/employees/me", c.UpdateMyEmployeeProfile).Methods(http.MethodPatch, http.MethodPut)
	router.HandleFunc("/employee-biodata/employees/me/profile-completion", c.GetMyProfileCompletion).Methods(http.MethodGet)
	router.HandleFunc("/employee-biodata/employees/me/profile-photo", c.UploadMyProfilePhoto).Methods(http.MethodPost)
	router.HandleFunc("/employee-biodata/profile-photos/{filename}", c.ServeEmployeeProfilePhoto).Methods(http.MethodGet)

	// Employee-owned supporting rows (controller enforces employee_id matches JWT user)
	router.HandleFunc("/employee-biodata/employees/{employee_id}/addresses", c.ListEmployeeAddresses).Methods(http.MethodGet)
	router.HandleFunc("/employee-biodata/employees/{employee_id}/addresses", c.CreateEmployeeAddress).Methods(http.MethodPost)
	router.HandleFunc("/employee-biodata/employees/{employee_id}/addresses/{address_id}", c.UpdateEmployeeAddress).Methods(http.MethodPatch, http.MethodPut)
	router.HandleFunc("/employee-biodata/employees/{employee_id}/addresses/{address_id}", c.DeleteEmployeeAddress).Methods(http.MethodDelete)

	router.HandleFunc("/employee-biodata/employees/{employee_id}/banks", c.ListEmployeeBanks).Methods(http.MethodGet)
	router.HandleFunc("/employee-biodata/employees/{employee_id}/banks", c.CreateEmployeeBank).Methods(http.MethodPost)
	router.HandleFunc("/employee-biodata/employees/{employee_id}/banks/{bank_id}", c.UpdateEmployeeBank).Methods(http.MethodPatch, http.MethodPut)
	router.HandleFunc("/employee-biodata/employees/{employee_id}/banks/{bank_id}", c.DeleteEmployeeBank).Methods(http.MethodDelete)

	router.HandleFunc("/employee-biodata/employees/{employee_id}/education", c.ListEmployeeEducation).Methods(http.MethodGet)
	router.HandleFunc("/employee-biodata/employees/{employee_id}/education", c.CreateEmployeeEducation).Methods(http.MethodPost)
	router.HandleFunc("/employee-biodata/employees/{employee_id}/education/{education_id}", c.UpdateEmployeeEducation).Methods(http.MethodPatch, http.MethodPut)
	router.HandleFunc("/employee-biodata/employees/{employee_id}/education/{education_id}", c.DeleteEmployeeEducation).Methods(http.MethodDelete)

	router.HandleFunc("/employee-biodata/employees/{employee_id}/experience", c.ListEmployeeExperience).Methods(http.MethodGet)
	router.HandleFunc("/employee-biodata/employees/{employee_id}/experience", c.CreateEmployeeExperience).Methods(http.MethodPost)
	router.HandleFunc("/employee-biodata/employees/{employee_id}/experience/{experience_id}", c.UpdateEmployeeExperience).Methods(http.MethodPatch, http.MethodPut)
	router.HandleFunc("/employee-biodata/employees/{employee_id}/experience/{experience_id}", c.DeleteEmployeeExperience).Methods(http.MethodDelete)

	router.HandleFunc("/employee-biodata/employees/{employee_id}/documents", c.ListEmployeeDocuments).Methods(http.MethodGet)
	router.HandleFunc("/employee-biodata/employees/{employee_id}/documents", c.CreateEmployeeDocument).Methods(http.MethodPost)
	router.HandleFunc("/employee-biodata/employees/{employee_id}/documents/{document_id}", c.UpdateEmployeeDocument).Methods(http.MethodPatch, http.MethodPut)
	router.HandleFunc("/employee-biodata/employees/{employee_id}/documents/{document_id}", c.DeleteEmployeeDocument).Methods(http.MethodDelete)

	router.HandleFunc("/employee-biodata/employees/{employee_id}/cards", c.ListEmployeeCards).Methods(http.MethodGet)

	staff := router.PathPrefix("/employee-biodata").Subrouter()
	staff.Use(middlewares.RequireTenantHRStaff)

	staff.HandleFunc("/geocode-place", attendanceC.GeocodePlace).Methods(http.MethodPost)

	staff.HandleFunc("/employees", c.ListEmployees).Methods(http.MethodGet)
	staff.HandleFunc("/employees", c.CreateEmployee).Methods(http.MethodPost)
	staff.HandleFunc("/employees/suspend", c.BulkSuspendEmployees).Methods(http.MethodPost, http.MethodPatch)
	staff.HandleFunc("/employees/lift-suspension", c.BulkLiftEmployeeSuspension).Methods(http.MethodPost, http.MethodPatch)
	staff.HandleFunc("/employees/terminate", c.TerminateEmployees).Methods(http.MethodPost, http.MethodPatch)
	staff.HandleFunc("/employees/resign", c.ResignEmployees).Methods(http.MethodPost, http.MethodPatch)
	staff.HandleFunc("/employees/retire", c.RetireEmployees).Methods(http.MethodPost, http.MethodPatch)
	staff.HandleFunc("/employees/{id}/profile-photo", c.UploadEmployeeProfilePhoto).Methods(http.MethodPost)
	staff.HandleFunc("/employees/{id}", c.GetEmployee).Methods(http.MethodGet)
	staff.HandleFunc("/employees/{id}", c.UpdateEmployee).Methods(http.MethodPatch, http.MethodPut)
	staff.HandleFunc("/employees/{id}", c.DeleteEmployee).Methods(http.MethodDelete)
	staff.HandleFunc("/employees/{id}/profile-completion", c.GetEmployeeProfileCompletion).Methods(http.MethodGet)

	staff.HandleFunc("/employees/{employee_id}/cards/regenerate", c.RegenerateEmployeeCard).Methods(http.MethodPost)
	staff.HandleFunc("/employees/{employee_id}/cards/{card_id}/revoke", c.RevokeEmployeeCard).Methods(http.MethodPost, http.MethodPatch)

	staff.HandleFunc("/departments", c.ListDepartments).Methods(http.MethodGet)
	staff.HandleFunc("/departments", c.CreateDepartment).Methods(http.MethodPost)
	staff.HandleFunc("/departments/{id}", c.GetDepartment).Methods(http.MethodGet)
	staff.HandleFunc("/departments/{id}", c.UpdateDepartment).Methods(http.MethodPatch, http.MethodPut)
	staff.HandleFunc("/departments/{id}", c.DeleteDepartment).Methods(http.MethodDelete)

	staff.HandleFunc("/branches", c.ListBranches).Methods(http.MethodGet)
	staff.HandleFunc("/branches", c.CreateBranch).Methods(http.MethodPost)
	staff.HandleFunc("/branches/{id}", c.GetBranch).Methods(http.MethodGet)
	staff.HandleFunc("/branches/{id}", c.UpdateBranch).Methods(http.MethodPatch, http.MethodPut)
	staff.HandleFunc("/branches/{id}", c.DeleteBranch).Methods(http.MethodDelete)
}
