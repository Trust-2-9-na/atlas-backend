package controllers

import (
	"net/http"
	"strings"

	corecontrollers "atlas-erp/services/core/controllers"
	"atlas-erp/services/core/middlewares"
	"atlas-erp/services/modules/hr/attendance/models"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
)

type geofenceLocationRequest struct {
	Name         string  `json:"name"`
	Latitude     float64 `json:"latitude"`
	Longitude    float64 `json:"longitude"`
	RadiusMeters int     `json:"radius_meters"`
	IsActive     *bool   `json:"is_active,omitempty"`
	Notes        string  `json:"notes"`
}

func (c Construct) ListGeofenceLocations(w http.ResponseWriter, r *http.Request) {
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
		query = query.Where("LOWER(name) LIKE ? OR LOWER(notes) LIKE ?", like, like)
	}

	var locations []models.GeofenceLocation
	if err := query.Order("name ASC").Find(&locations).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to list geofence locations")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, locations)
}

func (c Construct) CreateGeofenceLocation(w http.ResponseWriter, r *http.Request) {
	if !middlewares.TenantHRStaffFromClaims(middlewares.GetUserClaims(r)) {
		corecontrollers.WriteError(w, http.StatusForbidden, "HR or tenant administrator access required")
		return
	}
	tenantID := middlewares.GetTenantID(r)
	if tenantID == uuid.Nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "tenant context missing")
		return
	}
	var req geofenceLocationRequest
	if !corecontrollers.DecodeJSON(r, &req) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if !validateGeofenceLocationRequest(w, &req) {
		return
	}
	location := models.GeofenceLocation{
		TenantID:     tenantID,
		Name:         strings.TrimSpace(req.Name),
		Latitude:     req.Latitude,
		Longitude:    req.Longitude,
		RadiusMeters: req.RadiusMeters,
		IsActive:     boolDefault(req.IsActive, true),
		Notes:        strings.TrimSpace(req.Notes),
	}
	if err := c.DB.Create(&location).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "failed to create geofence location: "+err.Error())
		return
	}
	corecontrollers.WriteJSON(w, http.StatusCreated, location)
}

func (c Construct) GetGeofenceLocation(w http.ResponseWriter, r *http.Request) {
	location, ok := c.geofenceLocationFromRequest(w, r)
	if !ok {
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, location)
}

func (c Construct) UpdateGeofenceLocation(w http.ResponseWriter, r *http.Request) {
	if !middlewares.TenantHRStaffFromClaims(middlewares.GetUserClaims(r)) {
		corecontrollers.WriteError(w, http.StatusForbidden, "HR or tenant administrator access required")
		return
	}
	location, ok := c.geofenceLocationFromRequest(w, r)
	if !ok {
		return
	}
	var req geofenceLocationRequest
	if !corecontrollers.DecodeJSON(r, &req) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if !validateGeofenceLocationRequest(w, &req) {
		return
	}
	updates := map[string]any{
		"name":          strings.TrimSpace(req.Name),
		"latitude":      req.Latitude,
		"longitude":     req.Longitude,
		"radius_meters": req.RadiusMeters,
		"notes":         strings.TrimSpace(req.Notes),
	}
	if req.IsActive != nil {
		updates["is_active"] = *req.IsActive
	}
	if err := c.DB.Model(&location).Updates(updates).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "failed to update geofence location: "+err.Error())
		return
	}
	if err := c.DB.First(&location, "id = ?", location.ID).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to reload geofence location")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, location)
}

func (c Construct) DeleteGeofenceLocation(w http.ResponseWriter, r *http.Request) {
	if !middlewares.TenantHRStaffFromClaims(middlewares.GetUserClaims(r)) {
		corecontrollers.WriteError(w, http.StatusForbidden, "HR or tenant administrator access required")
		return
	}
	location, ok := c.geofenceLocationFromRequest(w, r)
	if !ok {
		return
	}
	if err := c.DB.Delete(&location).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to delete geofence location")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (c Construct) geofenceLocationFromRequest(w http.ResponseWriter, r *http.Request) (models.GeofenceLocation, bool) {
	tenantID := middlewares.GetTenantID(r)
	id, err := uuid.Parse(mux.Vars(r)["id"])
	if tenantID == uuid.Nil || err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid geofence location id")
		return models.GeofenceLocation{}, false
	}
	var location models.GeofenceLocation
	if err := c.DB.Where("tenant_id = ? AND id = ?", tenantID, id).First(&location).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusNotFound, "geofence location not found")
		return models.GeofenceLocation{}, false
	}
	return location, true
}

func validateGeofenceLocationRequest(w http.ResponseWriter, req *geofenceLocationRequest) bool {
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		corecontrollers.WriteError(w, http.StatusBadRequest, "name is required")
		return false
	}
	if req.Latitude < -90 || req.Latitude > 90 {
		corecontrollers.WriteError(w, http.StatusBadRequest, "latitude must be between -90 and 90")
		return false
	}
	if req.Longitude < -180 || req.Longitude > 180 {
		corecontrollers.WriteError(w, http.StatusBadRequest, "longitude must be between -180 and 180")
		return false
	}
	if req.RadiusMeters <= 0 {
		req.RadiusMeters = 250
	}
	return true
}
