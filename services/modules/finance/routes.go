package finance

import (
	"net/http"

	corecontrollers "atlas-erp/services/core/controllers"
	"atlas-erp/services/core/middlewares"

	"github.com/gorilla/mux"
	"gorm.io/gorm"
)

func RegisterRoutes(router *mux.Router, db *gorm.DB) {
	financeRouter := router.PathPrefix("/finance").Subrouter()
	financeRouter.Use(middlewares.RequireModule(db, "finance"))
	financeRouter.HandleFunc("", moduleStatus("finance")).Methods(http.MethodGet)
}

func moduleStatus(module string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		corecontrollers.WriteJSON(w, http.StatusOK, map[string]string{
			"module": module,
			"status": "ready",
		})
	}
}
