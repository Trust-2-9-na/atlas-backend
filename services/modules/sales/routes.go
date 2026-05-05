package sales

import (
	"atlas-erp/services/core/middlewares"
	customerroutes "atlas-erp/services/modules/sales/customers/routes"

	"github.com/gorilla/mux"
	"gorm.io/gorm"
)

func RegisterRoutes(router *mux.Router, db *gorm.DB) {
	salesRouter := router.PathPrefix("/sales").Subrouter()
	salesRouter.Use(middlewares.RequireModule(db, "sales"))

	customerroutes.RegisterRoutes(salesRouter, db)
}
