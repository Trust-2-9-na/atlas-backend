package services

import (
	"net/http"

	"atlas-erp/libs/handlers"
	"atlas-erp/services/core"
	"atlas-erp/services/core/controllers"
	"atlas-erp/services/core/middlewares"
	"atlas-erp/services/modules/finance"
	"atlas-erp/services/modules/hr"
	"atlas-erp/services/modules/inventory"
	"atlas-erp/services/modules/projects"
	"atlas-erp/services/modules/sales"
	"atlas-erp/services/modules/suppliers"

	"github.com/gorilla/mux"
	"gorm.io/gorm"
)

func (s *Server) RegisterRoutes() *mux.Router {
	router := mux.NewRouter()
	router.NotFoundHandler = http.HandlerFunc(handlers.NotFound)
	router.MethodNotAllowedHandler = http.HandlerFunc(handlers.MethodNotAllowed)

	router.HandleFunc("/health", s.healthHandler).Methods(http.MethodGet)

	router.HandleFunc("/api/public/tenant-logos/{filename}", controllers.ServeTenantPublicLogo).Methods(http.MethodGet)

	authRouter := router.PathPrefix("/api/auth").Subrouter()
	core.RegisterAuthRoutes(authRouter, s.db.DB())

	systemRouter := router.PathPrefix("/api/system").Subrouter()
	systemRouter.Use(middlewares.AuthMiddleware)
	systemRouter.Use(middlewares.SystemAdminMiddleware)
	systemRouter.Use(middlewares.SystemDBMiddleware(s.db.DB()))
	core.RegisterSystemRoutes(systemRouter, s.db.DB())

	tenantRouter := router.PathPrefix("/tenant/{slug}/api").Subrouter()
	tenantRouter.Use(middlewares.NewTenantMiddleware(s.db.DB()))
	tenantRouter.Use(middlewares.AuthMiddleware)
	tenantRouter.Use(middlewares.TenantTokenMiddleware)
	core.RegisterTenantRoutes(tenantRouter, s.db.DB())
	registerModuleRoutes(tenantRouter, s.db.DB())

	customDomainRouter := router.PathPrefix("/api").Subrouter()
	customDomainRouter.Use(middlewares.NewTenantMiddleware(s.db.DB()))
	customDomainRouter.Use(middlewares.AuthMiddleware)
	customDomainRouter.Use(middlewares.TenantTokenMiddleware)
	core.RegisterTenantRoutes(customDomainRouter, s.db.DB())
	registerModuleRoutes(customDomainRouter, s.db.DB())

	return router
}

func registerModuleRoutes(router *mux.Router, db *gorm.DB) {
	sales.RegisterRoutes(router, db)
	inventory.RegisterRoutes(router, db)
	finance.RegisterRoutes(router, db)
	hr.RegisterRoutes(router, db)
	projects.RegisterRoutes(router, db)
	suppliers.RegisterRoutes(router, db)
}
