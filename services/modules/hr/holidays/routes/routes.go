package routes

import (
	"net/http"

	"atlas-erp/services/modules/hr/holidays/controllers"

	"github.com/gorilla/mux"
	"gorm.io/gorm"
)

func RegisterRoutes(router *mux.Router, db *gorm.DB) {
	c := controllers.Construct{DB: db}

	router.HandleFunc("/holidays/ping", c.Status).Methods(http.MethodGet)
	router.HandleFunc("/holidays/calendar-settings", c.GetTenantCalendarSettings).Methods(http.MethodGet)
	router.HandleFunc("/holidays/calendar-settings", c.UpsertTenantCalendarSettings).Methods(http.MethodPut, http.MethodPatch)
	router.HandleFunc("/holidays", c.ListCompanyHolidays).Methods(http.MethodGet)
	router.HandleFunc("/holidays", c.CreateCompanyHoliday).Methods(http.MethodPost)
	router.HandleFunc("/holidays/import-public", c.ImportPublicHolidays).Methods(http.MethodPost)

	router.HandleFunc("/holidays/{id}", c.GetCompanyHoliday).Methods(http.MethodGet)
	router.HandleFunc("/holidays/{id}", c.UpdateCompanyHoliday).Methods(http.MethodPut, http.MethodPatch)
	router.HandleFunc("/holidays/{id}", c.DeleteCompanyHoliday).Methods(http.MethodDelete)
}
