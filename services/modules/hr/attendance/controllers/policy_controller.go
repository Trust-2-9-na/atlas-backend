package controllers

import (
	"net/http"
	"strings"

	corecontrollers "atlas-erp/services/core/controllers"
	"atlas-erp/services/core/middlewares"
	"atlas-erp/services/modules/hr/attendance/models"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
	"gorm.io/gorm"
)

type attendancePolicyRequest struct {
	Name                        string  `json:"name"`
	Description                 string  `json:"description"`
	WorkHoursPerDay             float64 `json:"work_hours_per_day"`
	LateGracePeriodMinutes      int     `json:"late_grace_period_minutes"`
	EarlyDepartureGraceMinutes  int     `json:"early_departure_grace_minutes"`
	DefaultScanMethod           string  `json:"default_scan_method"`
	EnforceGeofencing           bool    `json:"enforce_geofencing"`
	DefaultGeofenceRadiusMeters int     `json:"default_geofence_radius_meters"`
	AllowOutsideGeofence        bool    `json:"allow_outside_geofence"`
	RequireSelfie               bool    `json:"require_selfie"`
	RequireGPS                  *bool   `json:"require_gps,omitempty"`
	IsActive                    *bool   `json:"is_active,omitempty"`
	IsDefault                   bool    `json:"is_default"`
}

func (c Construct) ListAttendancePolicies(w http.ResponseWriter, r *http.Request) {
	tenantID := middlewares.GetTenantID(r)
	if tenantID == uuid.Nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "tenant context missing")
		return
	}

	query := c.DB.Where("tenant_id = ?", tenantID)
	if active := strings.TrimSpace(r.URL.Query().Get("is_active")); active != "" {
		query = query.Where("is_active = ?", active == "true")
	}
	if search := strings.TrimSpace(r.URL.Query().Get("search")); search != "" {
		like := "%" + strings.ToLower(search) + "%"
		query = query.Where("LOWER(name) LIKE ? OR LOWER(description) LIKE ?", like, like)
	}

	var policies []models.AttendancePolicy
	if err := query.Order("is_default DESC, name ASC").Find(&policies).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to list attendance policies")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, policies)
}

func (c Construct) CreateAttendancePolicy(w http.ResponseWriter, r *http.Request) {
	if !middlewares.TenantHRStaffFromClaims(middlewares.GetUserClaims(r)) {
		corecontrollers.WriteError(w, http.StatusForbidden, "HR or tenant administrator access required")
		return
	}
	tenantID := middlewares.GetTenantID(r)
	if tenantID == uuid.Nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "tenant context missing")
		return
	}

	var req attendancePolicyRequest
	if !corecontrollers.DecodeJSON(r, &req) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if !validateAttendancePolicyRequest(w, &req) {
		return
	}

	policy := models.AttendancePolicy{
		TenantID:                    tenantID,
		Name:                        strings.TrimSpace(req.Name),
		Description:                 strings.TrimSpace(req.Description),
		WorkHoursPerDay:             req.WorkHoursPerDay,
		LateGracePeriodMinutes:      req.LateGracePeriodMinutes,
		EarlyDepartureGraceMinutes:  req.EarlyDepartureGraceMinutes,
		DefaultScanMethod:           strings.TrimSpace(req.DefaultScanMethod),
		EnforceGeofencing:           req.EnforceGeofencing,
		DefaultGeofenceRadiusMeters: req.DefaultGeofenceRadiusMeters,
		AllowOutsideGeofence:        req.AllowOutsideGeofence,
		RequireSelfie:               req.RequireSelfie,
		RequireGPS:                  boolDefault(req.RequireGPS, true),
		IsActive:                    boolDefault(req.IsActive, true),
		IsDefault:                   req.IsDefault,
	}
	if err := c.DB.Transaction(func(tx *gorm.DB) error {
		if policy.IsDefault {
			if err := tx.Model(&models.AttendancePolicy{}).Where("tenant_id = ?", tenantID).Update("is_default", false).Error; err != nil {
				return err
			}
		}
		return tx.Create(&policy).Error
	}); err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "failed to create attendance policy: "+err.Error())
		return
	}

	corecontrollers.WriteJSON(w, http.StatusCreated, policy)
}

func (c Construct) GetAttendancePolicy(w http.ResponseWriter, r *http.Request) {
	policy, ok := c.attendancePolicyFromRequest(w, r)
	if !ok {
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, policy)
}

func (c Construct) UpdateAttendancePolicy(w http.ResponseWriter, r *http.Request) {
	if !middlewares.TenantHRStaffFromClaims(middlewares.GetUserClaims(r)) {
		corecontrollers.WriteError(w, http.StatusForbidden, "HR or tenant administrator access required")
		return
	}
	policy, ok := c.attendancePolicyFromRequest(w, r)
	if !ok {
		return
	}

	var req attendancePolicyRequest
	if !corecontrollers.DecodeJSON(r, &req) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if !validateAttendancePolicyRequest(w, &req) {
		return
	}

	updates := map[string]any{
		"name":                           strings.TrimSpace(req.Name),
		"description":                    strings.TrimSpace(req.Description),
		"work_hours_per_day":             req.WorkHoursPerDay,
		"late_grace_period_minutes":      req.LateGracePeriodMinutes,
		"early_departure_grace_minutes":  req.EarlyDepartureGraceMinutes,
		"default_scan_method":            strings.TrimSpace(req.DefaultScanMethod),
		"enforce_geofencing":             req.EnforceGeofencing,
		"default_geofence_radius_meters": req.DefaultGeofenceRadiusMeters,
		"allow_outside_geofence":         req.AllowOutsideGeofence,
		"require_selfie":                 req.RequireSelfie,
		"require_gps":                    boolDefault(req.RequireGPS, true),
		"is_default":                     req.IsDefault,
	}
	if req.IsActive != nil {
		updates["is_active"] = *req.IsActive
	}

	if err := c.DB.Transaction(func(tx *gorm.DB) error {
		if req.IsDefault {
			if err := tx.Model(&models.AttendancePolicy{}).Where("tenant_id = ? AND id <> ?", policy.TenantID, policy.ID).Update("is_default", false).Error; err != nil {
				return err
			}
		}
		return tx.Model(&policy).Updates(updates).Error
	}); err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "failed to update attendance policy: "+err.Error())
		return
	}
	if err := c.DB.First(&policy, "id = ?", policy.ID).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to reload attendance policy")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, policy)
}

func (c Construct) DeleteAttendancePolicy(w http.ResponseWriter, r *http.Request) {
	if !middlewares.TenantHRStaffFromClaims(middlewares.GetUserClaims(r)) {
		corecontrollers.WriteError(w, http.StatusForbidden, "HR or tenant administrator access required")
		return
	}
	policy, ok := c.attendancePolicyFromRequest(w, r)
	if !ok {
		return
	}
	if policy.IsDefault {
		corecontrollers.WriteError(w, http.StatusBadRequest, "default attendance policy cannot be deleted")
		return
	}
	if err := c.DB.Delete(&policy).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to delete attendance policy")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (c Construct) attendancePolicyFromRequest(w http.ResponseWriter, r *http.Request) (models.AttendancePolicy, bool) {
	tenantID := middlewares.GetTenantID(r)
	id, err := uuid.Parse(mux.Vars(r)["id"])
	if tenantID == uuid.Nil || err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid attendance policy id")
		return models.AttendancePolicy{}, false
	}
	var policy models.AttendancePolicy
	if err := c.DB.Where("tenant_id = ? AND id = ?", tenantID, id).First(&policy).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusNotFound, "attendance policy not found")
		return models.AttendancePolicy{}, false
	}
	return policy, true
}

func validateAttendancePolicyRequest(w http.ResponseWriter, req *attendancePolicyRequest) bool {
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		corecontrollers.WriteError(w, http.StatusBadRequest, "name is required")
		return false
	}
	if req.WorkHoursPerDay <= 0 {
		req.WorkHoursPerDay = 8
	}
	if req.LateGracePeriodMinutes < 0 || req.EarlyDepartureGraceMinutes < 0 {
		corecontrollers.WriteError(w, http.StatusBadRequest, "grace periods cannot be negative")
		return false
	}
	if req.DefaultScanMethod = strings.TrimSpace(req.DefaultScanMethod); req.DefaultScanMethod == "" {
		req.DefaultScanMethod = "QR"
	}
	if req.DefaultGeofenceRadiusMeters <= 0 {
		req.DefaultGeofenceRadiusMeters = 200
	}
	return true
}

func boolDefault(value *bool, fallback bool) bool {
	if value == nil {
		return fallback
	}
	return *value
}
