package controllers

import (
	"net/http"
	"strings"
	"time"

	corecontrollers "atlas-erp/services/core/controllers"
	"atlas-erp/services/core/middlewares"
	"atlas-erp/services/modules/hr/asset_inventory/models"
	employeemodels "atlas-erp/services/modules/hr/employee_biodata/models"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

func tenantIDFromRequest(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	tenantID := middlewares.GetTenantID(r)
	if tenantID == uuid.Nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "tenant context missing")
		return uuid.Nil, false
	}
	return tenantID, true
}

func userIDFromRequest(r *http.Request) *uuid.UUID {
	userID, err := uuid.Parse(middlewares.GetUserUUID(r))
	if err != nil || userID == uuid.Nil {
		return nil
	}
	return &userID
}

func requireTenantHRStaff(w http.ResponseWriter, r *http.Request) bool {
	if middlewares.TenantHRStaffFromClaims(middlewares.GetUserClaims(r)) {
		return true
	}
	corecontrollers.WriteError(w, http.StatusForbidden, "HR or tenant administrator access required")
	return false
}

func parseOptionalDate(value string) (*time.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	parsed, err := time.Parse("2006-01-02", value)
	if err != nil {
		return nil, err
	}
	return &parsed, nil
}

func parseDateOrToday(value string) (time.Time, error) {
	parsed, err := parseOptionalDate(value)
	if err != nil {
		return time.Time{}, err
	}
	if parsed == nil {
		now := time.Now().UTC()
		return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC), nil
	}
	return *parsed, nil
}

func (c Construct) assetCategoryExists(tenantID, categoryID uuid.UUID) bool {
	var count int64
	c.DB.Model(&models.AssetCategory{}).Where("tenant_id = ? AND id = ?", tenantID, categoryID).Count(&count)
	return count > 0
}

func (c Construct) employeeExists(tenantID, employeeID uuid.UUID) bool {
	var count int64
	c.DB.Model(&employeemodels.Employee{}).Where("tenant_id = ? AND id = ?", tenantID, employeeID).Count(&count)
	return count > 0
}

func (c Construct) assetHasOpenMaintenance(tenantID, assetID uuid.UUID) bool {
	var count int64
	c.DB.Model(&models.AssetMaintenanceRequest{}).
		Where("tenant_id = ? AND asset_id = ? AND status = ?", tenantID, assetID, "Open").
		Count(&count)
	return count > 0
}

func (c Construct) employeeHasActiveAssignmentForAsset(tenantID, employeeID, assetID uuid.UUID) bool {
	var n int64
	c.DB.Model(&models.AssetAssignment{}).
		Where("tenant_id = ? AND employee_id = ? AND asset_id = ? AND is_active = ?", tenantID, employeeID, assetID, true).
		Count(&n)
	return n > 0
}

func assetHasOpenMaintenanceTx(tx *gorm.DB, tenantID, assetID uuid.UUID) bool {
	var count int64
	tx.Model(&models.AssetMaintenanceRequest{}).
		Where("tenant_id = ? AND asset_id = ? AND status = ?", tenantID, assetID, "Open").
		Count(&count)
	return count > 0
}

// restoreAssetIfNoOpenMaintenance sets asset.status when there are no Open maintenance tickets left.
func restoreAssetIfNoOpenMaintenance(tx *gorm.DB, tenantID, assetID uuid.UUID, preferred models.AssetStatus) error {
	if preferred == "" {
		preferred = models.AssetStatusAvailable
	}
	var count int64
	tx.Model(&models.AssetMaintenanceRequest{}).
		Where("tenant_id = ? AND asset_id = ? AND status = ?", tenantID, assetID, "Open").
		Count(&count)
	if count > 0 {
		return nil
	}
	return tx.Model(&models.Asset{}).
		Where("tenant_id = ? AND id = ?", tenantID, assetID).
		Update("status", preferred).Error
}

// Asset may be moved to InMaintenance when an Open ticket is created (non-terminal assets only).
func assetEligibleForAutoInMaintenance(asset models.Asset) bool {
	switch asset.Status {
	case models.AssetStatusAvailable, models.AssetStatusAssigned, models.AssetStatusDamaged, models.AssetStatusInMaintenance:
		return true
	default:
		return false
	}
}

func createAssetHistory(tx *gorm.DB, tenantID, assetID uuid.UUID, employeeID *uuid.UUID, actionType string, performedBy *uuid.UUID, previousStatus, newStatus, notes string, oldAssignmentID, newAssignmentID *uuid.UUID) error {
	return tx.Create(&models.AssetHistory{
		TenantID:        tenantID,
		AssetID:         assetID,
		EmployeeID:      employeeID,
		ActionType:      actionType,
		ActionDate:      time.Now().UTC(),
		PerformedBy:     performedBy,
		PreviousStatus:  previousStatus,
		NewStatus:       newStatus,
		Notes:           strings.TrimSpace(notes),
		OldAssignmentID: oldAssignmentID,
		NewAssignmentID: newAssignmentID,
	}).Error
}

func cancelPendingCustodyReturnsTx(tx *gorm.DB, tenantID, assignmentID uuid.UUID, performedBy *uuid.UUID, hrNotes string) error {
	now := time.Now().UTC()
	return tx.Model(&models.CustodyReturnRequest{}).
		Where("tenant_id = ? AND assignment_id = ? AND status = ?", tenantID, assignmentID, models.CustodyReturnStatusPending).
		Updates(map[string]any{
			"status":      models.CustodyReturnStatusCancelled,
			"hr_notes":    strings.TrimSpace(hrNotes),
			"reviewed_at": now,
			"reviewed_by": performedBy,
		}).Error
}
