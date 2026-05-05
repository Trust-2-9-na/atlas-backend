package routes

import (
	"net/http"

	"atlas-erp/services/modules/sales/customers/controllers"

	"github.com/gorilla/mux"
	"gorm.io/gorm"
)

func RegisterRoutes(router *mux.Router, db *gorm.DB) {
	c := controllers.Construct{DB: db}

	router.HandleFunc("/customers", c.ListCustomers).Methods(http.MethodGet)
	router.HandleFunc("/customers", c.CreateCustomer).Methods(http.MethodPost)
	router.HandleFunc("/customers/{id}", c.GetCustomer).Methods(http.MethodGet)
	router.HandleFunc("/customers/{id}", c.UpdateCustomer).Methods(http.MethodPatch, http.MethodPut)
	router.HandleFunc("/customers/{id}", c.DeleteCustomer).Methods(http.MethodDelete)
}
