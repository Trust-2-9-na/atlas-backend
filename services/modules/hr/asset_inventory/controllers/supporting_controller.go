package controllers

import (
	"net/http"
	"strings"
	"time"

	corecontrollers "atlas-erp/services/core/controllers"
	"atlas-erp/services/core/middlewares"
	"atlas-erp/services/modules/hr/asset_inventory/models"
	"atlas-erp/services/modules/hr/hraccess"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
	"gorm.io/gorm"
)

type maintenanceRequestBody struct {
	AssetID      uuid.UUID  `json:"asset_id"`
	EmployeeID   *uuid.UUID `json:"employee_id,omitempty"`
	IssueSummary     string     `json:"issue_summary"`
	IssueDetails     string     `json:"issue_details"`
	EvidenceImageURL string     `json:"evidence_image_url"`
	Status           string     `json:"status"`
	Priority     string     `json:"priority"`
	Resolution   string     `json:"resolution"`
	RepairCost   *float64   `json:"repair_cost,omitempty"`
	Currency     string     `json:"currency"`
}

type resolveMaintenanceBody struct {
	Status             string             `json:"status"`
	Resolution         string             `json:"resolution"`
	RepairCost         *float64           `json:"repair_cost,omitempty"`
	Currency           string             `json:"currency"`
	RestoreAssetStatus models.AssetStatus `json:"restore_asset_status"`
}

type cancelMaintenanceBody struct {
	RestoreAssetStatus models.AssetStatus `json:"restore_asset_status"`
}

type patchMaintenanceBody struct {
	IssueSummary *string `json:"issue_summary"`
	IssueDetails *string `json:"issue_details"`
	Priority     *string `json:"priority"`
	Status       *string `json:"status"`
}

type assetDocumentRequest struct {
	AssetID      uuid.UUID `json:"asset_id"`
	DocumentType string    `json:"document_type"`
	FileURL      string    `json:"file_url"`
	FileName     string    `json:"file_name"`
	FileSize     int64     `json:"file_size"`
	ContentType  string    `json:"content_type"`
}

type manualHistoryNoteRequest struct {
	AssetID    uuid.UUID `json:"asset_id"`
	Notes      string    `json:"notes"`
	ActionType string    `json:"action_type"`
}

func (c Construct) ListAssetHistory(w http.ResponseWriter, r *http.Request) {
	if !requireTenantHRStaff(w, r) {
		return
	}
	tenantID, ok := tenantIDFromRequest(w, r)
	if !ok {
		return
	}
	query := c.DB.Where("tenant_id = ?", tenantID)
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
	var rows []models.AssetHistory
	if err := query.Order("action_date DESC").Find(&rows).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to list asset history")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, rows)
}

func (c Construct) CreateManualAssetHistoryNote(w http.ResponseWriter, r *http.Request) {
	if !requireTenantHRStaff(w, r) {
		return
	}
	tenantID, ok := tenantIDFromRequest(w, r)
	if !ok {
		return
	}
	var req manualHistoryNoteRequest
	if !corecontrollers.DecodeJSON(r, &req) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.AssetID == uuid.Nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "asset_id is required")
		return
	}
	if strings.TrimSpace(req.Notes) == "" {
		corecontrollers.WriteError(w, http.StatusBadRequest, "notes is required")
		return
	}
	if _, ok := c.assetByID(w, tenantID, req.AssetID); !ok {
		return
	}
	action := strings.TrimSpace(req.ActionType)
	if action == "" {
		action = "Note"
	}
	var asset models.Asset
	c.DB.Where("tenant_id = ? AND id = ?", tenantID, req.AssetID).First(&asset)
	row := models.AssetHistory{
		TenantID:       tenantID,
		AssetID:        req.AssetID,
		EmployeeID:     nil,
		ActionType:     action,
		ActionDate:     time.Now().UTC(),
		PerformedBy:    userIDFromRequest(r),
		PreviousStatus: string(asset.Status),
		NewStatus:      string(asset.Status),
		Notes:          strings.TrimSpace(req.Notes),
	}
	if err := c.DB.Create(&row).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to create history note")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusCreated, row)
}

func (c Construct) ListMaintenanceRequests(w http.ResponseWriter, r *http.Request) {
	if !requireTenantHRStaff(w, r) {
		return
	}
	tenantID, ok := tenantIDFromRequest(w, r)
	if !ok {
		return
	}
	query := c.DB.Where("tenant_id = ?", tenantID)
	if status := strings.TrimSpace(r.URL.Query().Get("status")); status != "" {
		query = query.Where("status = ?", status)
	}
	if assetID := strings.TrimSpace(r.URL.Query().Get("asset_id")); assetID != "" {
		if parsed, err := uuid.Parse(assetID); err == nil {
			query = query.Where("asset_id = ?", parsed)
		}
	}
	var rows []models.AssetMaintenanceRequest
	if err := query.Order("created_at DESC").Find(&rows).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to list maintenance requests")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, rows)
}

func (c Construct) CreateMaintenanceRequest(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := tenantIDFromRequest(w, r)
	if !ok {
		return
	}

	var req maintenanceRequestBody
	uploadedEvidence := ""
	contentType := strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Type")))
	if strings.HasPrefix(contentType, "multipart/form-data") {
		if err := r.ParseMultipartForm(int64(assetInventoryImageMaxBytes) + int64(256*1024)); err != nil {
			corecontrollers.WriteError(w, http.StatusBadRequest, "invalid multipart form")
			return
		}
		slug := tenantSlugFromRequestVars(r)
		var evOK bool
		uploadedEvidence, evOK = saveMaintenanceEvidenceFromRequest(w, r, slug)
		if !evOK {
			return
		}
		rawAsset := strings.TrimSpace(r.FormValue("asset_id"))
		assetParsed, err := uuid.Parse(rawAsset)
		if err != nil || assetParsed == uuid.Nil {
			corecontrollers.WriteError(w, http.StatusBadRequest, "asset_id is required")
			return
		}
		req = maintenanceRequestBody{
			AssetID:      assetParsed,
			IssueSummary: strings.TrimSpace(r.FormValue("issue_summary")),
			IssueDetails: strings.TrimSpace(r.FormValue("issue_details")),
			Priority:     strings.TrimSpace(r.FormValue("priority")),
			Status:       strings.TrimSpace(r.FormValue("status")),
			Resolution:   strings.TrimSpace(r.FormValue("resolution")),
			Currency:     strings.TrimSpace(r.FormValue("currency")),
		}
		if eidRaw := strings.TrimSpace(r.FormValue("employee_id")); eidRaw != "" {
			if eid, perr := uuid.Parse(eidRaw); perr == nil && eid != uuid.Nil {
				req.EmployeeID = &eid
			}
		}
	} else {
		if !corecontrollers.DecodeJSON(r, &req) {
			corecontrollers.WriteError(w, http.StatusBadRequest, "invalid request body")
			return
		}
	}

	if strings.TrimSpace(req.IssueSummary) == "" {
		corecontrollers.WriteError(w, http.StatusBadRequest, "issue_summary is required")
		return
	}
	if _, ok := c.assetByID(w, tenantID, req.AssetID); !ok {
		return
	}
	evURL := strings.TrimSpace(uploadedEvidence)
	if evURL == "" {
		evURL = strings.TrimSpace(req.EvidenceImageURL)
	}
	isHR := middlewares.TenantHRStaffFromClaims(middlewares.GetUserClaims(r))
	if isHR {
		if req.EmployeeID != nil && !c.employeeExists(tenantID, *req.EmployeeID) {
			corecontrollers.WriteError(w, http.StatusBadRequest, "employee not found")
			return
		}
	} else {
		userUUID, err := uuid.Parse(middlewares.GetUserUUID(r))
		if err != nil {
			corecontrollers.WriteError(w, http.StatusForbidden, "access denied")
			return
		}
		empID, ok := hraccess.EmployeeUUIDForUser(c.DB, tenantID, userUUID)
		if !ok {
			corecontrollers.WriteError(w, http.StatusForbidden, "employee profile required")
			return
		}
		if req.EmployeeID != nil && *req.EmployeeID != empID {
			corecontrollers.WriteError(w, http.StatusBadRequest, "employee_id does not match your profile")
			return
		}
		req.EmployeeID = &empID
		if !c.employeeHasActiveAssignmentForAsset(tenantID, empID, req.AssetID) {
			corecontrollers.WriteError(w, http.StatusForbidden, "maintenance can only be reported for assets currently issued to you")
			return
		}
		req.Status = "Open"
	}

	row := models.AssetMaintenanceRequest{
		TenantID:         tenantID,
		AssetID:          req.AssetID,
		EmployeeID:       req.EmployeeID,
		RequestedBy:      userIDFromRequest(r),
		IssueSummary:     strings.TrimSpace(req.IssueSummary),
		IssueDetails:     strings.TrimSpace(req.IssueDetails),
		EvidenceImageURL: evURL,
		Status:           stringDefault(req.Status, "Open"),
		Priority:         stringDefault(req.Priority, "Medium"),
		RepairCost:       req.RepairCost,
		Currency:         stringDefault(strings.ToUpper(req.Currency), "USD"),
	}
	err := c.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&row).Error; err != nil {
			return err
		}
		if strings.EqualFold(row.Status, "Open") {
			var asset models.Asset
			if err := tx.Where("tenant_id = ? AND id = ?", tenantID, req.AssetID).First(&asset).Error; err != nil {
				return err
			}
			if assetEligibleForAutoInMaintenance(asset) {
				return tx.Model(&asset).Update("status", models.AssetStatusInMaintenance).Error
			}
		}
		return nil
	})
	if err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to create maintenance request")
		return
	}
	c.DB.Where("tenant_id = ? AND id = ?", tenantID, row.ID).First(&row)
	corecontrollers.WriteJSON(w, http.StatusCreated, row)
}

// ListMyAssetMaintenanceRequests lists maintenance tickets for the signed-in employee (as custodian or requester).
func (c Construct) ListMyAssetMaintenanceRequests(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := tenantIDFromRequest(w, r)
	if !ok {
		return
	}
	userUUID, err := uuid.Parse(middlewares.GetUserUUID(r))
	if err != nil {
		corecontrollers.WriteError(w, http.StatusForbidden, "access denied")
		return
	}
	empID, ok := hraccess.EmployeeUUIDForUser(c.DB, tenantID, userUUID)
	if !ok {
		corecontrollers.WriteError(w, http.StatusForbidden, "employee profile required")
		return
	}
	performedBy := userIDFromRequest(r)
	query := c.DB.Where("tenant_id = ?", tenantID)
	if performedBy != nil {
		query = query.Where("employee_id = ? OR requested_by = ?", empID, *performedBy)
	} else {
		query = query.Where("employee_id = ?", empID)
	}

	var rows []models.AssetMaintenanceRequest
	if err := query.Order("created_at DESC").Find(&rows).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to list maintenance requests")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, rows)
}

func (c Construct) UpdateMaintenanceRequest(w http.ResponseWriter, r *http.Request) {
	if !requireTenantHRStaff(w, r) {
		return
	}
	tenantID, ok := tenantIDFromRequest(w, r)
	if !ok {
		return
	}
	id, err := uuid.Parse(mux.Vars(r)["id"])
	if err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid maintenance request id")
		return
	}
	var req patchMaintenanceBody
	if !corecontrollers.DecodeJSON(r, &req) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	updates := map[string]any{}
	if req.IssueSummary != nil {
		updates["issue_summary"] = strings.TrimSpace(*req.IssueSummary)
	}
	if req.IssueDetails != nil {
		updates["issue_details"] = strings.TrimSpace(*req.IssueDetails)
	}
	if req.Priority != nil {
		updates["priority"] = strings.TrimSpace(*req.Priority)
	}
	if req.Status != nil {
		updates["status"] = strings.TrimSpace(*req.Status)
	}
	if len(updates) == 0 {
		corecontrollers.WriteError(w, http.StatusBadRequest, "no fields to update")
		return
	}
	res := c.DB.Model(&models.AssetMaintenanceRequest{}).Where("tenant_id = ? AND id = ?", tenantID, id).Updates(updates)
	if res.Error != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to update maintenance request")
		return
	}
	if res.RowsAffected == 0 {
		corecontrollers.WriteError(w, http.StatusNotFound, "maintenance request not found")
		return
	}
	var row models.AssetMaintenanceRequest
	c.DB.Where("tenant_id = ? AND id = ?", tenantID, id).First(&row)
	corecontrollers.WriteJSON(w, http.StatusOK, row)
}

func (c Construct) ResolveMaintenanceRequest(w http.ResponseWriter, r *http.Request) {
	if !requireTenantHRStaff(w, r) {
		return
	}
	tenantID, ok := tenantIDFromRequest(w, r)
	if !ok {
		return
	}
	id, err := uuid.Parse(mux.Vars(r)["id"])
	if err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid maintenance request id")
		return
	}
	var req resolveMaintenanceBody
	if !corecontrollers.DecodeJSON(r, &req) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	now := time.Now().UTC()
	nextStatus := stringDefault(req.Status, "Resolved")
	err = c.DB.Transaction(func(tx *gorm.DB) error {
		var ticket models.AssetMaintenanceRequest
		if err := tx.Where("tenant_id = ? AND id = ?", tenantID, id).First(&ticket).Error; err != nil {
			return err
		}
		wasOpen := strings.EqualFold(ticket.Status, "Open")
		updates := map[string]any{
			"status":      nextStatus,
			"resolved_at": now,
			"resolution":  strings.TrimSpace(req.Resolution),
			"repair_cost": req.RepairCost,
			"currency":    stringDefault(strings.ToUpper(req.Currency), "USD"),
		}
		if err := tx.Model(&ticket).Updates(updates).Error; err != nil {
			return err
		}
		if wasOpen && !strings.EqualFold(nextStatus, "Open") {
			return restoreAssetIfNoOpenMaintenance(tx, tenantID, ticket.AssetID, req.RestoreAssetStatus)
		}
		return nil
	})
	if err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to resolve maintenance request")
		return
	}
	var row models.AssetMaintenanceRequest
	c.DB.Where("tenant_id = ? AND id = ?", tenantID, id).First(&row)
	corecontrollers.WriteJSON(w, http.StatusOK, row)
}

func (c Construct) CancelMaintenanceRequest(w http.ResponseWriter, r *http.Request) {
	if !requireTenantHRStaff(w, r) {
		return
	}
	tenantID, ok := tenantIDFromRequest(w, r)
	if !ok {
		return
	}
	id, err := uuid.Parse(mux.Vars(r)["id"])
	if err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid maintenance request id")
		return
	}
	var req cancelMaintenanceBody
	_ = corecontrollers.DecodeJSON(r, &req)
	err = c.DB.Transaction(func(tx *gorm.DB) error {
		var ticket models.AssetMaintenanceRequest
		if err := tx.Where("tenant_id = ? AND id = ?", tenantID, id).First(&ticket).Error; err != nil {
			return err
		}
		wasOpen := strings.EqualFold(ticket.Status, "Open")
		if err := tx.Model(&ticket).Updates(map[string]any{"status": "Cancelled"}).Error; err != nil {
			return err
		}
		if wasOpen {
			return restoreAssetIfNoOpenMaintenance(tx, tenantID, ticket.AssetID, req.RestoreAssetStatus)
		}
		return nil
	})
	if err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to cancel maintenance request")
		return
	}
	var row models.AssetMaintenanceRequest
	c.DB.Where("tenant_id = ? AND id = ?", tenantID, id).First(&row)
	corecontrollers.WriteJSON(w, http.StatusOK, row)
}

func (c Construct) ListAssetDocuments(w http.ResponseWriter, r *http.Request) {
	if !requireTenantHRStaff(w, r) {
		return
	}
	tenantID, ok := tenantIDFromRequest(w, r)
	if !ok {
		return
	}
	query := c.DB.Where("tenant_id = ?", tenantID)
	if assetID := strings.TrimSpace(r.URL.Query().Get("asset_id")); assetID != "" {
		if parsed, err := uuid.Parse(assetID); err == nil {
			query = query.Where("asset_id = ?", parsed)
		}
	}
	var rows []models.AssetDocument
	if err := query.Order("created_at DESC").Find(&rows).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to list asset documents")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, rows)
}

func (c Construct) GetAssetDocument(w http.ResponseWriter, r *http.Request) {
	if !requireTenantHRStaff(w, r) {
		return
	}
	tenantID, ok := tenantIDFromRequest(w, r)
	if !ok {
		return
	}
	id, err := uuid.Parse(mux.Vars(r)["id"])
	if err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid document id")
		return
	}
	var row models.AssetDocument
	if err := c.DB.Where("tenant_id = ? AND id = ?", tenantID, id).First(&row).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusNotFound, "document not found")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, row)
}

func (c Construct) CreateAssetDocument(w http.ResponseWriter, r *http.Request) {
	if !requireTenantHRStaff(w, r) {
		return
	}
	tenantID, ok := tenantIDFromRequest(w, r)
	if !ok {
		return
	}
	var req assetDocumentRequest
	if !corecontrollers.DecodeJSON(r, &req) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if strings.TrimSpace(req.FileURL) == "" {
		corecontrollers.WriteError(w, http.StatusBadRequest, "file_url is required")
		return
	}
	if _, ok := c.assetByID(w, tenantID, req.AssetID); !ok {
		return
	}
	row := models.AssetDocument{
		TenantID:     tenantID,
		AssetID:      req.AssetID,
		DocumentType: strings.TrimSpace(req.DocumentType),
		FileURL:      strings.TrimSpace(req.FileURL),
		FileName:     strings.TrimSpace(req.FileName),
		FileSize:     req.FileSize,
		ContentType:  strings.TrimSpace(req.ContentType),
		UploadedBy:   userIDFromRequest(r),
	}
	if err := c.DB.Create(&row).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to create asset document")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusCreated, row)
}

func (c Construct) DeleteAssetDocument(w http.ResponseWriter, r *http.Request) {
	if !requireTenantHRStaff(w, r) {
		return
	}
	tenantID, ok := tenantIDFromRequest(w, r)
	if !ok {
		return
	}
	id, err := uuid.Parse(mux.Vars(r)["id"])
	if err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid document id")
		return
	}
	if err := c.DB.Where("tenant_id = ? AND id = ?", tenantID, id).Delete(&models.AssetDocument{}).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to delete asset document")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (c Construct) assetByID(w http.ResponseWriter, tenantID, assetID uuid.UUID) (models.Asset, bool) {
	var asset models.Asset
	if assetID == uuid.Nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "asset_id is required")
		return models.Asset{}, false
	}
	if err := c.DB.Where("tenant_id = ? AND id = ?", tenantID, assetID).First(&asset).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusNotFound, "asset not found")
		return models.Asset{}, false
	}
	return asset, true
}

func stringDefault(value, fallback string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return fallback
	}
	return value
}
