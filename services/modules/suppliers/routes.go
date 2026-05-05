package suppliers

import (
	"net/http"

	corecontrollers "atlas-erp/services/core/controllers"
	"atlas-erp/services/core/middlewares"

	"github.com/gorilla/mux"
	"gorm.io/gorm"
)

func RegisterRoutes(router *mux.Router, db *gorm.DB) {
	suppliersRouter := router.PathPrefix("/suppliers").Subrouter()
	suppliersRouter.Use(middlewares.RequireModule(db, "suppliers"))
	suppliersRouter.HandleFunc("", moduleStatus("suppliers")).Methods(http.MethodGet)
}

func moduleStatus(module string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		corecontrollers.WriteJSON(w, http.StatusOK, map[string]string{
			"module": module,
			"status": "ready",
		})
	}
}
