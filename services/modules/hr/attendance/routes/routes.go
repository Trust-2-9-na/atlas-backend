package routes

import (
	"net/http"

	"atlas-erp/services/modules/hr/attendance/controllers"

	"github.com/gorilla/mux"
	"gorm.io/gorm"
)

func RegisterRoutes(router *mux.Router, db *gorm.DB) {
	c := controllers.Construct{DB: db}

	router.HandleFunc("/attendance", c.Status).Methods(http.MethodGet)

	router.HandleFunc("/attendance/policies", c.ListAttendancePolicies).Methods(http.MethodGet)
	router.HandleFunc("/attendance/policies", c.CreateAttendancePolicy).Methods(http.MethodPost)
	router.HandleFunc("/attendance/policies/{id}", c.GetAttendancePolicy).Methods(http.MethodGet)
	router.HandleFunc("/attendance/policies/{id}", c.UpdateAttendancePolicy).Methods(http.MethodPatch, http.MethodPut)
	router.HandleFunc("/attendance/policies/{id}", c.DeleteAttendancePolicy).Methods(http.MethodDelete)

	router.HandleFunc("/attendance/geofence-locations", c.ListGeofenceLocations).Methods(http.MethodGet)
	router.HandleFunc("/attendance/geofence-locations", c.CreateGeofenceLocation).Methods(http.MethodPost)
	router.HandleFunc("/attendance/geofence-locations/{id}", c.GetGeofenceLocation).Methods(http.MethodGet)
	router.HandleFunc("/attendance/geofence-locations/{id}", c.UpdateGeofenceLocation).Methods(http.MethodPatch, http.MethodPut)
	router.HandleFunc("/attendance/geofence-locations/{id}", c.DeleteGeofenceLocation).Methods(http.MethodDelete)
	router.HandleFunc("/attendance/geocode-place", c.GeocodePlace).Methods(http.MethodPost)

	router.HandleFunc("/attendance/selfies", c.UploadAttendanceSelfie).Methods(http.MethodPost)
	router.HandleFunc("/attendance/selfies/{filename}", c.ServeAttendanceSelfie).Methods(http.MethodGet)

	router.HandleFunc("/attendance/clock", c.ClockAttendance).Methods(http.MethodPost)
	router.HandleFunc("/attendance/records", c.ListAttendanceRecords).Methods(http.MethodGet)
	router.HandleFunc("/attendance/history", c.GetEmployeeAttendanceHistory).Methods(http.MethodGet)
	router.HandleFunc("/attendance/offline-sync", c.SyncOfflineAttendance).Methods(http.MethodPost)
	router.HandleFunc("/attendance/corrections", c.CorrectAttendance).Methods(http.MethodPost, http.MethodPatch)
	router.HandleFunc("/attendance/reports/summary", c.AttendanceSummaryReport).Methods(http.MethodGet)
	router.HandleFunc("/attendance/reports/summary/export", c.ExportAttendanceSummary).Methods(http.MethodGet)
	router.HandleFunc("/attendance/reports/records/export", c.ExportAttendanceRecords).Methods(http.MethodGet)
}
