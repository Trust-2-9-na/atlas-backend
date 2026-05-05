package controllers

import (
	"net/http"
	"strings"

	corecontrollers "atlas-erp/services/core/controllers"
	"atlas-erp/services/modules/hr/asset_inventory/models"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
)

type assetCategoryRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	IsActive    *bool  `json:"is_active,omitempty"`
	Icon        string `json:"icon"`
}

func (c Construct) ListAssetCategories(w http.ResponseWriter, r *http.Request) {
	if !requireTenantHRStaff(w, r) {
		return
	}
	tenantID, ok := tenantIDFromRequest(w, r)
	if !ok {
		return
	}
	query := c.DB.Where("tenant_id = ?", tenantID)
	if active := strings.TrimSpace(r.URL.Query().Get("is_active")); active != "" {
		query = query.Where("is_active = ?", active == "true")
	}
	if search := strings.TrimSpace(r.URL.Query().Get("search")); search != "" {
		query = query.Where("LOWER(name) LIKE ?", "%"+strings.ToLower(search)+"%")
	}
	var rows []models.AssetCategory
	if err := query.Order("name ASC").Find(&rows).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to list asset categories")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, rows)
}

func (c Construct) CreateAssetCategory(w http.ResponseWriter, r *http.Request) {
	if !requireTenantHRStaff(w, r) {
		return
	}
	tenantID, ok := tenantIDFromRequest(w, r)
	if !ok {
		return
	}
	row, ok := assetCategoryFromBody(w, r)
	if !ok {
		return
	}
	row.TenantID = tenantID
	if err := c.DB.Create(&row).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "failed to create asset category: "+err.Error())
		return
	}
	corecontrollers.WriteJSON(w, http.StatusCreated, row)
}

func (c Construct) GetAssetCategory(w http.ResponseWriter, r *http.Request) {
	if !requireTenantHRStaff(w, r) {
		return
	}
	row, ok := c.assetCategoryFromRequest(w, r)
	if !ok {
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, row)
}

func (c Construct) UpdateAssetCategory(w http.ResponseWriter, r *http.Request) {
	if !requireTenantHRStaff(w, r) {
		return
	}
	row, ok := c.assetCategoryFromRequest(w, r)
	if !ok {
		return
	}
	next, ok := assetCategoryFromBody(w, r)
	if !ok {
		return
	}
	if err := c.DB.Model(&row).Updates(next).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "failed to update asset category: "+err.Error())
		return
	}
	c.DB.First(&row, "id = ?", row.ID)
	corecontrollers.WriteJSON(w, http.StatusOK, row)
}

func (c Construct) DeleteAssetCategory(w http.ResponseWriter, r *http.Request) {
	if !requireTenantHRStaff(w, r) {
		return
	}
	row, ok := c.assetCategoryFromRequest(w, r)
	if !ok {
		return
	}
	var count int64
	c.DB.Model(&models.Asset{}).Where("tenant_id = ? AND category_id = ?", row.TenantID, row.ID).Count(&count)
	if count > 0 {
		corecontrollers.WriteError(w, http.StatusBadRequest, "category has assets; deactivate it instead")
		return
	}
	if err := c.DB.Delete(&row).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to delete asset category")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (c Construct) assetCategoryFromRequest(w http.ResponseWriter, r *http.Request) (models.AssetCategory, bool) {
	tenantID, ok := tenantIDFromRequest(w, r)
	if !ok {
		return models.AssetCategory{}, false
	}
	id, err := uuid.Parse(mux.Vars(r)["id"])
	if err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid asset category id")
		return models.AssetCategory{}, false
	}
	var row models.AssetCategory
	if err := c.DB.Where("tenant_id = ? AND id = ?", tenantID, id).First(&row).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusNotFound, "asset category not found")
		return models.AssetCategory{}, false
	}
	return row, true
}

func assetCategoryFromBody(w http.ResponseWriter, r *http.Request) (models.AssetCategory, bool) {
	var req assetCategoryRequest
	if !corecontrollers.DecodeJSON(r, &req) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid request body")
		return models.AssetCategory{}, false
	}
	if strings.TrimSpace(req.Name) == "" {
		corecontrollers.WriteError(w, http.StatusBadRequest, "name is required")
		return models.AssetCategory{}, false
	}
	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}
	return models.AssetCategory{
		Name:        strings.TrimSpace(req.Name),
		Description: strings.TrimSpace(req.Description),
		IsActive:    isActive,
		Icon:        strings.TrimSpace(req.Icon),
	}, true
}
