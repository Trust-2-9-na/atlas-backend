package controllers

import (
	"net/http"
	"strings"

	corecontrollers "atlas-erp/services/core/controllers"
	"atlas-erp/services/modules/hr/asset_inventory/models"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
)

func (c Construct) ListAssetHandovers(w http.ResponseWriter, r *http.Request) {
	if !requireTenantHRStaff(w, r) {
		return
	}
	tenantID, ok := tenantIDFromRequest(w, r)
	if !ok {
		return
	}
	query := c.DB.Where("tenant_id = ?", tenantID)
	if assignmentID := strings.TrimSpace(r.URL.Query().Get("assignment_id")); assignmentID != "" {
		if parsed, err := uuid.Parse(assignmentID); err == nil {
			query = query.Where("assignment_id = ?", parsed)
		}
	}
	if assetID := strings.TrimSpace(r.URL.Query().Get("asset_id")); assetID != "" {
		if parsed, err := uuid.Parse(assetID); err == nil {
			query = query.Where("asset_id = ?", parsed)
		}
	}
	if employeeID := strings.TrimSpace(r.URL.Query().Get("employee_id")); employeeID != "" {
		if parsed, err := uuid.Parse(employeeID); err == nil {
			query = query.Where("employee_id = ?", parsed)
		}
	}
	var rows []models.AssetHandover
	if err := query.Order("handover_date DESC, created_at DESC").Find(&rows).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to list asset handovers")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, rows)
}

func (c Construct) GetAssetHandover(w http.ResponseWriter, r *http.Request) {
	if !requireTenantHRStaff(w, r) {
		return
	}
	tenantID, ok := tenantIDFromRequest(w, r)
	if !ok {
		return
	}
	id, err := uuid.Parse(mux.Vars(r)["id"])
	if err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid handover id")
		return
	}
	var row models.AssetHandover
	if err := c.DB.Where("tenant_id = ? AND id = ?", tenantID, id).First(&row).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusNotFound, "handover not found")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, row)
}
