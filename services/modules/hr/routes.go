package hr

import (
	"atlas-erp/services/core/middlewares"
	assetinventoryroutes "atlas-erp/services/modules/hr/asset_inventory/routes"
	attendanceroutes "atlas-erp/services/modules/hr/attendance/routes"
	employeebiodataroutes "atlas-erp/services/modules/hr/employee_biodata/routes"
	leavemanagementroutes "atlas-erp/services/modules/hr/leave_management/routes"
	payrollroutes "atlas-erp/services/modules/hr/payroll/routes"
	holidayroutes "atlas-erp/services/modules/hr/holidays/routes"

	"github.com/gorilla/mux"
	"gorm.io/gorm"
)

func RegisterRoutes(router *mux.Router, db *gorm.DB) {
	hrRouter := router.PathPrefix("/hr").Subrouter()
	hrRouter.Use(middlewares.RequireModule(db, "hr"))

	employeebiodataroutes.RegisterRoutes(hrRouter, db)
	attendanceroutes.RegisterRoutes(hrRouter, db)
	leavemanagementroutes.RegisterRoutes(hrRouter, db)
	payrollroutes.RegisterRoutes(hrRouter, db)
	assetinventoryroutes.RegisterRoutes(hrRouter, db)
	holidayroutes.RegisterRoutes(hrRouter, db)
}
