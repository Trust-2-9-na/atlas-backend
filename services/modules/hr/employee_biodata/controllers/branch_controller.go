package controllers

import (
	"net/http"
	"strings"

	corecontrollers "atlas-erp/services/core/controllers"
	"atlas-erp/services/core/middlewares"
	"atlas-erp/services/modules/hr/employee_biodata/models"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
)

type branchRequest struct {
	Name                 string   `json:"name"`
	Latitude             *float64 `json:"latitude,omitempty"`
	Longitude            *float64 `json:"longitude,omitempty"`
	GeofenceRadiusMeters *int     `json:"geofence_radius_meters,omitempty"`
	Address              string   `json:"address"`
	IsActive             *bool    `json:"is_active,omitempty"`
}

// branchPatchRequest separates partial PATCH (omit geo fields without wiping DB) from full geo edits.
type branchPatchRequest struct {
	branchRequest
	TouchGeo bool `json:"touch_geo"`
}

func (c Construct) ListBranches(w http.ResponseWriter, r *http.Request) {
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
		query = query.Where("LOWER(name) LIKE ? OR LOWER(address) LIKE ?", like, like)
	}

	var branches []models.Branch
	if err := query.Order("name ASC").Find(&branches).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to list branches")
		return
	}

	corecontrollers.WriteJSON(w, http.StatusOK, branches)
}

func (c Construct) CreateBranch(w http.ResponseWriter, r *http.Request) {
	tenantID := middlewares.GetTenantID(r)
	if tenantID == uuid.Nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "tenant context missing")
		return
	}

	var req branchRequest
	if !corecontrollers.DecodeJSON(r, &req) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if !validateBranchRequest(w, req) {
		return
	}

	radius := branchGeofenceRadiusMeters(req)
	branch := models.Branch{
		TenantID:             tenantID,
		Name:                 strings.TrimSpace(req.Name),
		Latitude:             req.Latitude,
		Longitude:            req.Longitude,
		GeofenceRadiusMeters: radius,
		Address:              strings.TrimSpace(req.Address),
		IsActive:             boolDefault(req.IsActive, true),
	}
	if err := c.DB.Create(&branch).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "failed to create branch: "+err.Error())
		return
	}

	corecontrollers.WriteJSON(w, http.StatusCreated, branch)
}

func (c Construct) GetBranch(w http.ResponseWriter, r *http.Request) {
	branch, ok := c.branchFromRequest(w, r)
	if !ok {
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, branch)
}

func (c Construct) UpdateBranch(w http.ResponseWriter, r *http.Request) {
	branch, ok := c.branchFromRequest(w, r)
	if !ok {
		return
	}

	var req branchPatchRequest
	if !corecontrollers.DecodeJSON(r, &req) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if !validateBranchRequest(w, req.branchRequest) {
		return
	}

	updates := map[string]any{
		"name":    strings.TrimSpace(req.Name),
		"address": strings.TrimSpace(req.Address),
	}
	if req.TouchGeo {
		updates["latitude"] = req.Latitude
		updates["longitude"] = req.Longitude
		updates["geofence_radius_meters"] = branchGeofenceRadiusMeters(req.branchRequest)
	}
	if req.IsActive != nil {
		updates["is_active"] = *req.IsActive
	}

	if err := c.DB.Model(&branch).Updates(updates).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "failed to update branch: "+err.Error())
		return
	}
	if err := c.DB.First(&branch, "id = ?", branch.ID).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to reload branch")
		return
	}

	corecontrollers.WriteJSON(w, http.StatusOK, branch)
}

func (c Construct) DeleteBranch(w http.ResponseWriter, r *http.Request) {
	branch, ok := c.branchFromRequest(w, r)
	if !ok {
		return
	}

	if c.branchHasEmployees(branch.TenantID, branch.ID) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "branch has employees; deactivate it instead")
		return
	}
	if err := c.DB.Delete(&branch).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to delete branch")
		return
	}

	corecontrollers.WriteJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (c Construct) branchFromRequest(w http.ResponseWriter, r *http.Request) (models.Branch, bool) {
	tenantID := middlewares.GetTenantID(r)
	if tenantID == uuid.Nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "tenant context missing")
		return models.Branch{}, false
	}
	id, err := uuid.Parse(mux.Vars(r)["id"])
	if err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid branch id")
		return models.Branch{}, false
	}

	var branch models.Branch
	if err := c.DB.Where("tenant_id = ? AND id = ?", tenantID, id).First(&branch).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusNotFound, "branch not found")
		return models.Branch{}, false
	}
	return branch, true
}

// When coordinates exist, default a practical office radius unless the client sends 0 explicitly.
func branchGeofenceRadiusMeters(req branchRequest) int {
	if req.Latitude == nil || req.Longitude == nil {
		return 0
	}
	if req.GeofenceRadiusMeters != nil {
		if *req.GeofenceRadiusMeters < 0 {
			return 0
		}
		return *req.GeofenceRadiusMeters
	}
	return 250
}

func validateBranchRequest(w http.ResponseWriter, req branchRequest) bool {
	if strings.TrimSpace(req.Name) == "" {
		corecontrollers.WriteError(w, http.StatusBadRequest, "name is required")
		return false
	}
	if (req.Latitude == nil) != (req.Longitude == nil) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "latitude and longitude must be provided together")
		return false
	}
	if req.Latitude != nil && (*req.Latitude < -90 || *req.Latitude > 90) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "latitude must be between -90 and 90")
		return false
	}
	if req.Longitude != nil && (*req.Longitude < -180 || *req.Longitude > 180) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "longitude must be between -180 and 180")
		return false
	}
	if req.GeofenceRadiusMeters != nil && *req.GeofenceRadiusMeters < 0 {
		corecontrollers.WriteError(w, http.StatusBadRequest, "geofence_radius_meters cannot be negative")
		return false
	}
	if req.GeofenceRadiusMeters != nil && *req.GeofenceRadiusMeters > 0 && (req.Latitude == nil || req.Longitude == nil) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "latitude and longitude are required when geofence_radius_meters is set")
		return false
	}
	return true
}

func (c Construct) branchHasEmployees(tenantID, branchID uuid.UUID) bool {
	var count int64
	c.DB.Model(&models.Employee{}).Where("tenant_id = ? AND branch_id = ?", tenantID, branchID).Count(&count)
	return count > 0
}
