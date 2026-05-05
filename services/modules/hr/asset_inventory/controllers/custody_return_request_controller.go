package controllers

import (
	"errors"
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

type createCustodyReturnRequestBody struct {
	AssignmentID        uuid.UUID `json:"assignment_id"`
	EmployeeNotes       string    `json:"employee_notes"`
	RequestedReturnDate string    `json:"requested_return_date"`
}

type approveCustodyReturnBody struct {
	ActualReturnDate string               `json:"actual_return_date"`
	ReturnCondition  string               `json:"return_condition"`
	NewAssetStatus   models.AssetStatus   `json:"new_asset_status"`
	Notes            string               `json:"notes"`
	Handover         assetHandoverPayload `json:"handover"`
	HRNotes          string               `json:"hr_notes"`
}

type rejectCustodyReturnBody struct {
	HRNotes string `json:"hr_notes"`
}

func (c Construct) CreateMyCustodyReturnRequest(w http.ResponseWriter, r *http.Request) {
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
	var body createCustodyReturnRequestBody
	if !corecontrollers.DecodeJSON(r, &body) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if body.AssignmentID == uuid.Nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "assignment_id is required")
		return
	}
	var assignment models.AssetAssignment
	if err := c.DB.Where("tenant_id = ? AND id = ? AND is_active = true", tenantID, body.AssignmentID).First(&assignment).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusNotFound, "active assignment not found")
		return
	}
	if assignment.EmployeeID != empID {
		corecontrollers.WriteError(w, http.StatusForbidden, "not your assignment")
		return
	}
	var pending int64
	c.DB.Model(&models.CustodyReturnRequest{}).
		Where("tenant_id = ? AND assignment_id = ? AND status = ?", tenantID, body.AssignmentID, models.CustodyReturnStatusPending).
		Count(&pending)
	if pending > 0 {
		corecontrollers.WriteError(w, http.StatusConflict, "a return request is already pending for this assignment")
		return
	}
	reqDate, err := parseOptionalDate(body.RequestedReturnDate)
	if err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "requested_return_date must be YYYY-MM-DD")
		return
	}
	row := models.CustodyReturnRequest{
		TenantID:            tenantID,
		AssignmentID:        assignment.ID,
		AssetID:             assignment.AssetID,
		EmployeeID:          empID,
		Status:              models.CustodyReturnStatusPending,
		EmployeeNotes:       strings.TrimSpace(body.EmployeeNotes),
		RequestedReturnDate: reqDate,
	}
	if err := c.DB.Create(&row).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to create return request")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusCreated, row)
}

func (c Construct) ListMyCustodyReturnRequests(w http.ResponseWriter, r *http.Request) {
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
	var rows []models.CustodyReturnRequest
	if err := c.DB.Where("tenant_id = ? AND employee_id = ?", tenantID, empID).Order("created_at DESC").Find(&rows).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to list return requests")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, rows)
}

func (c Construct) CancelMyCustodyReturnRequest(w http.ResponseWriter, r *http.Request) {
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
	id, err := uuid.Parse(mux.Vars(r)["id"])
	if err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	var row models.CustodyReturnRequest
	if err := c.DB.Where("tenant_id = ? AND id = ? AND employee_id = ?", tenantID, id, empID).First(&row).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusNotFound, "return request not found")
		return
	}
	if row.Status != models.CustodyReturnStatusPending {
		corecontrollers.WriteError(w, http.StatusBadRequest, "only pending requests can be cancelled")
		return
	}
	now := time.Now().UTC()
	if err := c.DB.Model(&row).Updates(map[string]any{
		"status":      models.CustodyReturnStatusCancelled,
		"reviewed_at": now,
	}).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to cancel")
		return
	}
	c.DB.First(&row, "id = ?", row.ID)
	corecontrollers.WriteJSON(w, http.StatusOK, row)
}

func (c Construct) ListCustodyReturnRequests(w http.ResponseWriter, r *http.Request) {
	if !requireTenantHRStaff(w, r) {
		return
	}
	tenantID, ok := tenantIDFromRequest(w, r)
	if !ok {
		return
	}
	query := c.DB.Where("tenant_id = ?", tenantID)
	if st := strings.TrimSpace(r.URL.Query().Get("status")); st != "" {
		query = query.Where("status = ?", st)
	}
	if employeeID := strings.TrimSpace(r.URL.Query().Get("employee_id")); employeeID != "" {
		if parsed, err := uuid.Parse(employeeID); err == nil {
			query = query.Where("employee_id = ?", parsed)
		}
	}
	var rows []models.CustodyReturnRequest
	if err := query.Order("created_at DESC").Find(&rows).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to list return requests")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, rows)
}

func (c Construct) ApproveCustodyReturnRequest(w http.ResponseWriter, r *http.Request) {
	if !requireTenantHRStaff(w, r) {
		return
	}
	tenantID, ok := tenantIDFromRequest(w, r)
	if !ok {
		return
	}
	id, err := uuid.Parse(mux.Vars(r)["id"])
	if err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	var body approveCustodyReturnBody
	if !corecontrollers.DecodeJSON(r, &body) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if body.Handover.WitnessEmployeeID != nil && !c.employeeExists(tenantID, *body.Handover.WitnessEmployeeID) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "witness employee not found")
		return
	}
	performedBy := userIDFromRequest(r)
	var assignment models.AssetAssignment
	var handover models.AssetHandover
	err = c.DB.Transaction(func(tx *gorm.DB) error {
		var ret models.CustodyReturnRequest
		if err := tx.Where("tenant_id = ? AND id = ? AND status = ?", tenantID, id, models.CustodyReturnStatusPending).First(&ret).Error; err != nil {
			return err
		}
		var assign models.AssetAssignment
		if err := tx.Where("tenant_id = ? AND id = ? AND is_active = true", tenantID, ret.AssignmentID).First(&assign).Error; err != nil {
			return err
		}
		if assign.EmployeeID != ret.EmployeeID || assign.AssetID != ret.AssetID {
			return gorm.ErrInvalidData
		}
		notesParts := []string{}
		if strings.TrimSpace(ret.EmployeeNotes) != "" {
			notesParts = append(notesParts, "Employee: "+strings.TrimSpace(ret.EmployeeNotes))
		}
		if strings.TrimSpace(body.Notes) != "" {
			notesParts = append(notesParts, strings.TrimSpace(body.Notes))
		}
		if strings.TrimSpace(body.HRNotes) != "" {
			notesParts = append(notesParts, "HR: "+strings.TrimSpace(body.HRNotes))
		}
		mergedNotes := strings.Join(notesParts, "\n")
		returnReq := returnAssetRequest{
			ActualReturnDate: body.ActualReturnDate,
			ReturnCondition:  body.ReturnCondition,
			NewAssetStatus:   body.NewAssetStatus,
			Notes:            mergedNotes,
			Handover:         body.Handover,
		}
		var errInner error
		assignment, handover, errInner = c.finalizeStandardReturn(tx, tenantID, ret.AssignmentID, returnReq, performedBy)
		if errInner != nil {
			return errInner
		}
		now := time.Now().UTC()
		return tx.Model(&models.CustodyReturnRequest{}).Where("id = ?", ret.ID).Updates(map[string]any{
			"status":      models.CustodyReturnStatusApproved,
			"reviewed_by": performedBy,
			"reviewed_at": now,
			"hr_notes":    strings.TrimSpace(body.HRNotes),
		}).Error
	})
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			corecontrollers.WriteError(w, http.StatusNotFound, "pending return request not found")
			return
		}
		if errors.Is(err, gorm.ErrInvalidData) {
			corecontrollers.WriteError(w, http.StatusBadRequest, "assignment no longer matches this request")
			return
		}
		if strings.Contains(strings.ToLower(err.Error()), "duplicate") || strings.Contains(strings.ToLower(err.Error()), "unique") {
			corecontrollers.WriteError(w, http.StatusConflict, "return already recorded for this assignment")
			return
		}
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to approve return request")
		return
	}
	var retRow models.CustodyReturnRequest
	_ = c.DB.Where("tenant_id = ? AND id = ?", tenantID, id).First(&retRow).Error
	c.DB.First(&assignment, "id = ?", assignment.ID)
	corecontrollers.WriteJSON(w, http.StatusOK, map[string]any{
		"return_request": retRow,
		"assignment":     assignment,
		"handover":       handover,
	})
}

func (c Construct) RejectCustodyReturnRequest(w http.ResponseWriter, r *http.Request) {
	if !requireTenantHRStaff(w, r) {
		return
	}
	tenantID, ok := tenantIDFromRequest(w, r)
	if !ok {
		return
	}
	id, err := uuid.Parse(mux.Vars(r)["id"])
	if err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	var body rejectCustodyReturnBody
	if !corecontrollers.DecodeJSON(r, &body) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	performedBy := userIDFromRequest(r)
	var row models.CustodyReturnRequest
	if err := c.DB.Where("tenant_id = ? AND id = ? AND status = ?", tenantID, id, models.CustodyReturnStatusPending).First(&row).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusNotFound, "pending return request not found")
		return
	}
	now := time.Now().UTC()
	if err := c.DB.Model(&row).Updates(map[string]any{
		"status":      models.CustodyReturnStatusRejected,
		"reviewed_by": performedBy,
		"reviewed_at": now,
		"hr_notes":    strings.TrimSpace(body.HRNotes),
	}).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to reject")
		return
	}
	c.DB.First(&row, "id = ?", row.ID)
	corecontrollers.WriteJSON(w, http.StatusOK, row)
}
