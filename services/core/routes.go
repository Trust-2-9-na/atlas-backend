package core

import (
	"net/http"
	"time"

	"atlas-erp/services/core/controllers"
	logjobs "atlas-erp/services/core/jobs/logs"
	notificationjobs "atlas-erp/services/core/jobs/notifications"
	"atlas-erp/services/core/middlewares"

	"github.com/gorilla/mux"
	"gorm.io/gorm"
)

func RegisterAuthRoutes(router *mux.Router, db *gorm.DB) {
	c := controllers.Construct{DB: db}
	authLimiter := middlewares.RateLimit(10, time.Minute)
	strictAuthLimiter := middlewares.RateLimit(5, time.Minute)

	router.HandleFunc("/signup", c.Signup).Methods(http.MethodPost)
	router.Handle("/accept-invite", strictAuthLimiter(http.HandlerFunc(c.AcceptInvite))).Methods(http.MethodPost)
	router.Handle("/login", strictAuthLimiter(http.HandlerFunc(c.Login))).Methods(http.MethodPost)
	router.Handle("/refresh", authLimiter(http.HandlerFunc(c.Refresh))).Methods(http.MethodPost)
	router.Handle("/forgot-password", strictAuthLimiter(http.HandlerFunc(c.ForgotPassword))).Methods(http.MethodPost)
	router.Handle("/reset-password", strictAuthLimiter(http.HandlerFunc(c.ResetPassword))).Methods(http.MethodPost)

	brandingLimiter := middlewares.RateLimit(120, time.Minute)
	router.Handle("/tenant-branding/{slug}", brandingLimiter(http.HandlerFunc(c.TenantLoginBrandingBySlug))).Methods(http.MethodGet)
	router.Handle("/tenant-branding-by-host", brandingLimiter(http.HandlerFunc(c.TenantLoginBrandingByHost))).Methods(http.MethodGet)

	protected := router.NewRoute().Subrouter()
	protected.Use(middlewares.AuthMiddleware)
	protected.HandleFunc("/me", c.Me).Methods(http.MethodGet)
	protected.HandleFunc("/change-password", c.ChangePassword).Methods(http.MethodPost)
	protected.HandleFunc("/logout", c.Logout).Methods(http.MethodPost)
	protected.HandleFunc("/logout-all", c.LogoutAll).Methods(http.MethodPost)
	protected.HandleFunc("/sessions", c.ListSessions).Methods(http.MethodGet)
	protected.HandleFunc("/sessions/{id}", c.RevokeSession).Methods(http.MethodDelete)
}

func RegisterSystemRoutes(router *mux.Router, db *gorm.DB) {
	c := controllers.Construct{DB: db}
	logs := logjobs.NewController(db)
	p := func(keys ...string) func(http.Handler) http.Handler {
		return middlewares.RequirePlatformPermission(db, keys...)
	}

	router.Handle("/modules/registry", p("system.modules")(http.HandlerFunc(c.ListModuleRegistry))).Methods(http.MethodGet)
	router.Handle("/modules/stats", p("system.modules")(http.HandlerFunc(c.ListModuleStats))).Methods(http.MethodGet)

	router.Handle("/permissions/catalog", p("system.roles")(http.HandlerFunc(c.ListPermissionCatalog))).Methods(http.MethodGet)

	router.Handle("/roles", p("system.roles")(http.HandlerFunc(c.ListSystemRoles))).Methods(http.MethodGet)
	router.Handle("/roles", p("system.roles")(http.HandlerFunc(c.CreateSystemRole))).Methods(http.MethodPost)
	router.Handle("/roles/{id}", p("system.roles")(http.HandlerFunc(c.PatchSystemRole))).Methods(http.MethodPatch, http.MethodPut)
	router.Handle("/roles/{id}", p("system.roles")(http.HandlerFunc(c.DeleteSystemRole))).Methods(http.MethodDelete)

	router.Handle("/tenants/{id}/subscription", p("system.subscriptions")(http.HandlerFunc(c.PatchTenantSubscription))).Methods(http.MethodPatch, http.MethodPut)
	router.Handle("/tenants/{id}/modules", p("system.tenants")(http.HandlerFunc(c.SetTenantModules))).Methods(http.MethodPost, http.MethodPut, http.MethodPatch)
	router.Handle("/tenants/{id}/invite-admin", p("system.tenants")(http.HandlerFunc(c.InviteTenantAdmin))).Methods(http.MethodPost)
	router.Handle("/tenants/{id}", p("system.tenants")(http.HandlerFunc(c.GetTenantDetail))).Methods(http.MethodGet)
	router.Handle("/tenants/{id}", p("system.tenants")(http.HandlerFunc(c.PatchTenant))).Methods(http.MethodPatch, http.MethodPut)
	router.Handle("/tenants", p("system.tenants")(http.HandlerFunc(c.CreateTenant))).Methods(http.MethodPost)
	router.Handle("/tenants", p("system.tenants")(http.HandlerFunc(c.ListTenants))).Methods(http.MethodGet)

	router.Handle("/users/{id}/status", p("system.users")(http.HandlerFunc(c.UpdateSystemUserStatus))).Methods(http.MethodPatch, http.MethodPut)
	router.Handle("/users/{id}/roles", p("system.users")(http.HandlerFunc(c.UpdateSystemUserRoles))).Methods(http.MethodPatch, http.MethodPut)
	router.Handle("/users/{id}", p("system.users")(http.HandlerFunc(c.GetSystemUser))).Methods(http.MethodGet)
	router.Handle("/users/{id}", p("system.users")(http.HandlerFunc(c.UpdateSystemUser))).Methods(http.MethodPatch, http.MethodPut)
	router.Handle("/users/{id}", p("system.users")(http.HandlerFunc(c.DeleteSystemUser))).Methods(http.MethodDelete)
	router.Handle("/users", p("system.users")(http.HandlerFunc(c.ListSystemUsers))).Methods(http.MethodGet)
	router.Handle("/users", p("system.users")(http.HandlerFunc(c.CreateSystemUser))).Methods(http.MethodPost)

	router.Handle("/logs/export", p("system.audit")(http.HandlerFunc(logs.ExportAuditLogsCSV))).Methods(http.MethodGet)
	router.Handle("/logs", p("system.audit")(http.HandlerFunc(logs.GetAuditLogs))).Methods(http.MethodGet)
	router.Handle("/logs/{id}", p("system.audit")(http.HandlerFunc(logs.GetAuditLog))).Methods(http.MethodGet)
}

func RegisterTenantRoutes(router *mux.Router, db *gorm.DB) {
	c := controllers.Construct{DB: db}
	notifications := notificationjobs.NewController(db)
	logs := logjobs.NewController(db)

	router.HandleFunc("/modules", c.ListTenantModules).Methods(http.MethodGet)

	orgRouter := router.PathPrefix("/organization").Subrouter()
	orgRouter.Use(middlewares.TenantOrgRolesAccess)
	orgRouter.HandleFunc("/permissions/catalog", c.ListTenantAssignablePermissions).Methods(http.MethodGet)
	orgRouter.HandleFunc("/roles", c.ListTenantOrganizationRoles).Methods(http.MethodGet)
	orgRouter.HandleFunc("/roles", c.CreateTenantOrganizationRole).Methods(http.MethodPost)
	orgRouter.HandleFunc("/roles/{id}", c.PatchTenantOrganizationRole).Methods(http.MethodPatch, http.MethodPut)
	orgRouter.HandleFunc("/roles/{id}", c.DeleteTenantOrganizationRole).Methods(http.MethodDelete)

	notificationsRouter := router.PathPrefix("/notifications").Subrouter()
	notificationsRouter.HandleFunc("", notifications.GetUserNotifications).Methods(http.MethodGet)
	notificationsRouter.HandleFunc("/{id}/read", notifications.MarkNotificationAsRead).Methods(http.MethodPost, http.MethodPatch)
	notificationsRouter.HandleFunc("/read-all", notifications.MarkAllNotificationsAsRead).Methods(http.MethodPost, http.MethodPatch)

	notificationAdminRouter := notificationsRouter.NewRoute().Subrouter()
	notificationAdminRouter.Use(middlewares.TenantAdminMiddleware)
	notificationAdminRouter.HandleFunc("", notifications.SendUserNotification).Methods(http.MethodPost)
	notificationAdminRouter.HandleFunc("/tenant", notifications.SendTenantNotification).Methods(http.MethodPost)

	logsRouter := router.PathPrefix("/logs").Subrouter()
	logsRouter.Use(middlewares.TenantAdminMiddleware)
	logsRouter.HandleFunc("", logs.GetAuditLogs).Methods(http.MethodGet)
	logsRouter.HandleFunc("", logs.CreateAuditLog).Methods(http.MethodPost)
	logsRouter.HandleFunc("/{id}", logs.GetAuditLog).Methods(http.MethodGet)

	usersRouter := router.PathPrefix("/users").Subrouter()
	usersRouter.Use(middlewares.TenantAdminMiddleware)
	usersRouter.HandleFunc("", c.ListTenantUsers).Methods(http.MethodGet)
	usersRouter.HandleFunc("", c.CreateTenantUser).Methods(http.MethodPost)
	usersRouter.HandleFunc("/invite", c.InviteTenantUser).Methods(http.MethodPost)
	usersRouter.HandleFunc("/{id}", c.GetTenantUser).Methods(http.MethodGet)
	usersRouter.HandleFunc("/{id}", c.UpdateTenantUser).Methods(http.MethodPatch, http.MethodPut)
	usersRouter.HandleFunc("/{id}", c.DeleteTenantUser).Methods(http.MethodDelete)
	usersRouter.HandleFunc("/{id}/status", c.UpdateTenantUserStatus).Methods(http.MethodPatch, http.MethodPut)
	usersRouter.HandleFunc("/{id}/roles", c.UpdateTenantUserRoles).Methods(http.MethodPatch, http.MethodPut)
}
