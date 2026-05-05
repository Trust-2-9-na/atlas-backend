package controllers

import (
	"errors"
	"net/http"
	"strings"

	corecontrollers "atlas-erp/services/core/controllers"
	"atlas-erp/services/core/middlewares"
	"atlas-erp/services/modules/hr/asset_inventory/models"
	"atlas-erp/services/modules/hr/hraccess"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
	"gorm.io/gorm"
)

var errAssetBlockedByMaintenance = errors.New("asset has open maintenance")

type assetHandoverPayload struct {
	ReceivedByUserID      *uuid.UUID `json:"received_by_user_id"`
	WitnessName           string     `json:"witness_name"`
	WitnessEmployeeID     *uuid.UUID `json:"witness_employee_id"`
	CustodianSignatureURL string     `json:"custodian_signature_url"`
	ReceiverSignatureURL  string     `json:"receiver_signature_url"`
	Location              string     `json:"location"`
	Notes                 string     `json:"notes"`
}

type assignAssetRequest struct {
	AssetID            uuid.UUID `json:"asset_id"`
	EmployeeID         uuid.UUID `json:"employee_id"`
	IssuedDate         string    `json:"issued_date"`
	ExpectedReturnDate string    `json:"expected_return_date"`
	IssueCondition     string    `json:"issue_condition"`
	Notes              string    `json:"notes"`
}

type returnAssetRequest struct {
	ActualReturnDate string               `json:"actual_return_date"`
	ReturnCondition  string               `json:"return_condition"`
	NewAssetStatus   models.AssetStatus   `json:"new_asset_status"`
	Notes            string               `json:"notes"`
	Handover         assetHandoverPayload `json:"handover"`
}

type transferAssetRequest struct {
	NewEmployeeID      uuid.UUID            `json:"new_employee_id"`
	TransferDate       string               `json:"transfer_date"`
	NewIssuedDate      string               `json:"new_issued_date"`
	ExpectedReturnDate string               `json:"expected_return_date"`
	ReturnCondition    string               `json:"return_condition"`
	CloseNotes         string               `json:"close_notes"`
	IssueCondition     string               `json:"issue_condition"`
	NewAssignmentNotes string               `json:"new_assignment_notes"`
	Handover           assetHandoverPayload `json:"handover"`
}

// finalizeStandardReturn closes an active assignment: handover row, inactive assignment, asset status, asset history.
func (c Construct) finalizeStandardReturn(tx *gorm.DB, tenantID, assignmentID uuid.UUID, req returnAssetRequest, performedBy *uuid.UUID) (assignment models.AssetAssignment, handover models.AssetHandover, err error) {
	if err := tx.Where("tenant_id = ? AND id = ? AND is_active = true", tenantID, assignmentID).First(&assignment).Error; err != nil {
		return assignment, handover, err
	}
	var asset models.Asset
	if err := tx.Where("tenant_id = ? AND id = ?", tenantID, assignment.AssetID).First(&asset).Error; err != nil {
		return assignment, handover, err
	}
	prevAssetStatus := asset.Status
	returnDate, err := parseDateOrToday(req.ActualReturnDate)
	if err != nil {
		return assignment, handover, err
	}
	newStatus := req.NewAssetStatus
	if newStatus == "" {
		newStatus = models.AssetStatusAvailable
	}
	returnCondition := strings.TrimSpace(req.ReturnCondition)
	if err := tx.Model(&assignment).Updates(map[string]any{
		"actual_return_date": returnDate,
		"returned_by":        performedBy,
		"return_condition":   returnCondition,
		"notes":              strings.TrimSpace(req.Notes),
		"is_active":          false,
	}).Error; err != nil {
		return assignment, handover, err
	}
	h := models.AssetHandover{
		TenantID:              tenantID,
		AssignmentID:          assignment.ID,
		AssetID:               assignment.AssetID,
		EmployeeID:            assignment.EmployeeID,
		HandoverDate:          returnDate,
		ReturnCondition:       returnCondition,
		ReceivedByUserID:      coalesceUUIDPtr(req.Handover.ReceivedByUserID, performedBy),
		WitnessName:           strings.TrimSpace(req.Handover.WitnessName),
		WitnessEmployeeID:     req.Handover.WitnessEmployeeID,
		CustodianSignatureURL: strings.TrimSpace(req.Handover.CustodianSignatureURL),
		ReceiverSignatureURL:  strings.TrimSpace(req.Handover.ReceiverSignatureURL),
		Location:              strings.TrimSpace(req.Handover.Location),
		Notes:                 strings.TrimSpace(req.Handover.Notes),
	}
	if err := tx.Create(&h).Error; err != nil {
		return assignment, handover, err
	}
	handover = h
	if err := tx.Model(&asset).Updates(map[string]any{"status": newStatus}).Error; err != nil {
		return assignment, handover, err
	}
	if err := createAssetHistory(tx, tenantID, asset.ID, &assignment.EmployeeID, "Returned", performedBy, string(prevAssetStatus), string(newStatus), req.Notes, &assignment.ID, nil); err != nil {
		return assignment, handover, err
	}
	return assignment, handover, nil
}

func (c Construct) ListAssetAssignments(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := tenantIDFromRequest(w, r)
	if !ok {
		return
	}
	query := c.DB.Where("tenant_id = ?", tenantID)
	if !middlewares.TenantHRStaffFromClaims(middlewares.GetUserClaims(r)) {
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
		query = query.Where("employee_id = ?", empID)
	} else if employeeID := strings.TrimSpace(r.URL.Query().Get("employee_id")); employeeID != "" {
		if parsed, err := uuid.Parse(employeeID); err == nil {
			query = query.Where("employee_id = ?", parsed)
		}
	}
	if active := strings.TrimSpace(r.URL.Query().Get("is_active")); active != "" {
		query = query.Where("is_active = ?", active == "true")
	}
	if assetID := strings.TrimSpace(r.URL.Query().Get("asset_id")); assetID != "" {
		if parsed, err := uuid.Parse(assetID); err == nil {
			query = query.Where("asset_id = ?", parsed)
		}
	}
	var rows []models.AssetAssignment
	if err := query.Order("created_at DESC").Find(&rows).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to list asset assignments")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, rows)
}

func (c Construct) AssignAsset(w http.ResponseWriter, r *http.Request) {
	if !requireTenantHRStaff(w, r) {
		return
	}
	tenantID, ok := tenantIDFromRequest(w, r)
	if !ok {
		return
	}
	var req assignAssetRequest
	if !corecontrollers.DecodeJSON(r, &req) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.AssetID == uuid.Nil || req.EmployeeID == uuid.Nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "asset_id and employee_id are required")
		return
	}
	if !c.employeeExists(tenantID, req.EmployeeID) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "employee not found")
		return
	}
	if c.assetHasOpenMaintenance(tenantID, req.AssetID) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "cannot assign asset with an open maintenance request")
		return
	}
	issuedDate, err := parseDateOrToday(req.IssuedDate)
	if err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "issued_date must be YYYY-MM-DD")
		return
	}
	expectedReturnDate, err := parseOptionalDate(req.ExpectedReturnDate)
	if err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "expected_return_date must be YYYY-MM-DD")
		return
	}
	performedBy := userIDFromRequest(r)
	var assignment models.AssetAssignment
	err = c.DB.Transaction(func(tx *gorm.DB) error {
		var asset models.Asset
		if err := tx.Where("tenant_id = ? AND id = ?", tenantID, req.AssetID).First(&asset).Error; err != nil {
			return err
		}
		if asset.Status != models.AssetStatusAvailable {
			return gorm.ErrInvalidData
		}
		assignment = models.AssetAssignment{
			TenantID:           tenantID,
			AssetID:            req.AssetID,
			EmployeeID:         req.EmployeeID,
			IssuedDate:         issuedDate,
			ExpectedReturnDate: expectedReturnDate,
			IssuedBy:           performedBy,
			IssueCondition:     strings.TrimSpace(req.IssueCondition),
			Notes:              strings.TrimSpace(req.Notes),
			IsActive:           true,
		}
		if err := tx.Create(&assignment).Error; err != nil {
			return err
		}
		if err := tx.Model(&asset).Updates(map[string]any{"status": models.AssetStatusAssigned}).Error; err != nil {
			return err
		}
		return createAssetHistory(tx, tenantID, asset.ID, &req.EmployeeID, "Assigned", performedBy, string(asset.Status), string(models.AssetStatusAssigned), req.Notes, nil, &assignment.ID)
	})
	if err != nil {
		if err == gorm.ErrInvalidData {
			corecontrollers.WriteError(w, http.StatusBadRequest, "only available assets can be assigned")
			return
		}
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to assign asset")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusCreated, assignment)
}

func (c Construct) ReturnAsset(w http.ResponseWriter, r *http.Request) {
	if !requireTenantHRStaff(w, r) {
		return
	}
	tenantID, ok := tenantIDFromRequest(w, r)
	if !ok {
		return
	}
	id, err := uuid.Parse(mux.Vars(r)["id"])
	if err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid assignment id")
		return
	}
	var req returnAssetRequest
	if !corecontrollers.DecodeJSON(r, &req) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Handover.WitnessEmployeeID != nil && !c.employeeExists(tenantID, *req.Handover.WitnessEmployeeID) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "witness employee not found")
		return
	}
	performedBy := userIDFromRequest(r)
	var assignment models.AssetAssignment
	var handover models.AssetHandover
	err = c.DB.Transaction(func(tx *gorm.DB) error {
		if err := cancelPendingCustodyReturnsTx(tx, tenantID, id, performedBy, "Closed: HR recorded return directly"); err != nil {
			return err
		}
		var errInner error
		assignment, handover, errInner = c.finalizeStandardReturn(tx, tenantID, id, req, performedBy)
		return errInner
	})
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "duplicate") || strings.Contains(strings.ToLower(err.Error()), "unique") {
			corecontrollers.WriteError(w, http.StatusConflict, "handover already recorded for this assignment")
			return
		}
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to return asset")
		return
	}
	c.DB.First(&assignment, "id = ?", assignment.ID)
	corecontrollers.WriteJSON(w, http.StatusOK, map[string]any{
		"assignment": assignment,
		"handover":   handover,
	})
}

func (c Construct) TransferAssetAssignment(w http.ResponseWriter, r *http.Request) {
	if !requireTenantHRStaff(w, r) {
		return
	}
	tenantID, ok := tenantIDFromRequest(w, r)
	if !ok {
		return
	}
	id, err := uuid.Parse(mux.Vars(r)["id"])
	if err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid assignment id")
		return
	}
	var req transferAssetRequest
	if !corecontrollers.DecodeJSON(r, &req) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.NewEmployeeID == uuid.Nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "new_employee_id is required")
		return
	}
	if !c.employeeExists(tenantID, req.NewEmployeeID) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "new employee not found")
		return
	}
	if req.Handover.WitnessEmployeeID != nil && !c.employeeExists(tenantID, *req.Handover.WitnessEmployeeID) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "witness employee not found")
		return
	}
	transferDate, err := parseDateOrToday(req.TransferDate)
	if err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "transfer_date must be YYYY-MM-DD")
		return
	}
	newIssuedDate := transferDate
	if strings.TrimSpace(req.NewIssuedDate) != "" {
		newIssuedDate, err = parseDateOrToday(req.NewIssuedDate)
		if err != nil {
			corecontrollers.WriteError(w, http.StatusBadRequest, "new_issued_date must be YYYY-MM-DD")
			return
		}
	}
	expectedReturnDate, err := parseOptionalDate(req.ExpectedReturnDate)
	if err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "expected_return_date must be YYYY-MM-DD")
		return
	}
	performedBy := userIDFromRequest(r)
	var closedAssignment models.AssetAssignment
	var newAssignment models.AssetAssignment
	var handover models.AssetHandover
	err = c.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("tenant_id = ? AND id = ? AND is_active = true", tenantID, id).First(&closedAssignment).Error; err != nil {
			return err
		}
		if closedAssignment.EmployeeID == req.NewEmployeeID {
			return gorm.ErrInvalidData
		}
		if assetHasOpenMaintenanceTx(tx, tenantID, closedAssignment.AssetID) {
			return errAssetBlockedByMaintenance
		}
		var asset models.Asset
		if err := tx.Where("tenant_id = ? AND id = ?", tenantID, closedAssignment.AssetID).First(&asset).Error; err != nil {
			return err
		}
		prevStatus := asset.Status
		returnCondition := strings.TrimSpace(req.ReturnCondition)
		if err := tx.Model(&closedAssignment).Updates(map[string]any{
			"actual_return_date": transferDate,
			"returned_by":        performedBy,
			"return_condition":   returnCondition,
			"notes":              strings.TrimSpace(req.CloseNotes),
			"is_active":          false,
		}).Error; err != nil {
			return err
		}
		h := models.AssetHandover{
			TenantID:              tenantID,
			AssignmentID:          closedAssignment.ID,
			AssetID:               closedAssignment.AssetID,
			EmployeeID:            closedAssignment.EmployeeID,
			HandoverDate:          transferDate,
			ReturnCondition:       returnCondition,
			ReceivedByUserID:      coalesceUUIDPtr(req.Handover.ReceivedByUserID, performedBy),
			WitnessName:           strings.TrimSpace(req.Handover.WitnessName),
			WitnessEmployeeID:     req.Handover.WitnessEmployeeID,
			CustodianSignatureURL: strings.TrimSpace(req.Handover.CustodianSignatureURL),
			ReceiverSignatureURL:  strings.TrimSpace(req.Handover.ReceiverSignatureURL),
			Location:              strings.TrimSpace(req.Handover.Location),
			Notes:                 strings.TrimSpace(req.Handover.Notes),
		}
		if err := tx.Create(&h).Error; err != nil {
			return err
		}
		handover = h
		if err := cancelPendingCustodyReturnsTx(tx, tenantID, closedAssignment.ID, performedBy, "Closed: assignment transferred to another holder"); err != nil {
			return err
		}
		if err := tx.Model(&asset).Updates(map[string]any{"status": models.AssetStatusAvailable}).Error; err != nil {
			return err
		}
		if err := createAssetHistory(tx, tenantID, asset.ID, &closedAssignment.EmployeeID, "Returned", performedBy, string(prevStatus), string(models.AssetStatusAvailable), req.CloseNotes, &closedAssignment.ID, nil); err != nil {
			return err
		}
		newAssignment = models.AssetAssignment{
			TenantID:           tenantID,
			AssetID:            closedAssignment.AssetID,
			EmployeeID:         req.NewEmployeeID,
			IssuedDate:         newIssuedDate,
			ExpectedReturnDate: expectedReturnDate,
			IssuedBy:           performedBy,
			IssueCondition:     strings.TrimSpace(req.IssueCondition),
			Notes:              strings.TrimSpace(req.NewAssignmentNotes),
			IsActive:           true,
		}
		if err := tx.Create(&newAssignment).Error; err != nil {
			return err
		}
		if err := tx.Model(&asset).Updates(map[string]any{"status": models.AssetStatusAssigned}).Error; err != nil {
			return err
		}
		return createAssetHistory(tx, tenantID, asset.ID, &req.NewEmployeeID, "Assigned", performedBy, string(models.AssetStatusAvailable), string(models.AssetStatusAssigned), req.NewAssignmentNotes, nil, &newAssignment.ID)
	})
	if err != nil {
		if err == gorm.ErrInvalidData {
			corecontrollers.WriteError(w, http.StatusBadRequest, "choose a different new_employee_id")
			return
		}
		if errors.Is(err, errAssetBlockedByMaintenance) {
			corecontrollers.WriteError(w, http.StatusBadRequest, "cannot transfer asset with an open maintenance request")
			return
		}
		if strings.Contains(strings.ToLower(err.Error()), "duplicate") || strings.Contains(strings.ToLower(err.Error()), "unique") {
			corecontrollers.WriteError(w, http.StatusConflict, "handover already recorded for this assignment")
			return
		}
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to transfer asset assignment")
		return
	}
	c.DB.First(&closedAssignment, "id = ?", closedAssignment.ID)
	c.DB.First(&newAssignment, "id = ?", newAssignment.ID)
	corecontrollers.WriteJSON(w, http.StatusOK, map[string]any{
		"closed_assignment": closedAssignment,
		"new_assignment":    newAssignment,
		"handover":          handover,
	})
}

func coalesceUUIDPtr(primary, fallback *uuid.UUID) *uuid.UUID {
	if primary != nil {
		return primary
	}
	return fallback
}

// EmployeeTrackedAsset is an active custody row with resolved asset metadata for dashboards / "my assets".
type EmployeeTrackedAsset struct {
	models.AssetAssignment
	AssetTag               string `json:"asset_tag"`
	SerialNumber           string `json:"serial_number,omitempty"`
	Model                  string `json:"model,omitempty"`
	Manufacturer           string `json:"manufacturer,omitempty"`
	AssetStatus            string `json:"asset_status"`
	CurrentLocation        string `json:"current_location,omitempty"`
	CategoryID             string `json:"category_id"`
	CategoryName           string `json:"category_name"`
	PhotoURL               string `json:"photo_url,omitempty"`
}

// ListMyTrackedAssets lists active assignments for the authenticated user's linked employee, with asset + category.
func (c Construct) ListMyTrackedAssets(w http.ResponseWriter, r *http.Request) {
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

	var assigns []models.AssetAssignment
	if err := c.DB.Where("tenant_id = ? AND employee_id = ? AND is_active = ?", tenantID, empID, true).
		Order("issued_date DESC").Find(&assigns).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to list assignments")
		return
	}

	out := make([]EmployeeTrackedAsset, 0, len(assigns))
	for _, a := range assigns {
		var asset models.Asset
		if err := c.DB.Where("tenant_id = ? AND id = ?", tenantID, a.AssetID).First(&asset).Error; err != nil {
			continue
		}
		var cat models.AssetCategory
		categoryName := ""
		if err := c.DB.Where("tenant_id = ? AND id = ?", tenantID, asset.CategoryID).First(&cat).Error; err == nil {
			categoryName = cat.Name
		}
		out = append(out, EmployeeTrackedAsset{
			AssetAssignment: a,
			AssetTag:        asset.AssetTag,
			SerialNumber:    asset.SerialNumber,
			Model:           asset.Model,
			Manufacturer:    asset.Manufacturer,
			AssetStatus:     string(asset.Status),
			CurrentLocation: asset.CurrentLocation,
			CategoryID:      asset.CategoryID.String(),
			CategoryName:    categoryName,
			PhotoURL:        asset.PhotoURL,
		})
	}

	corecontrollers.WriteJSON(w, http.StatusOK, out)
}
