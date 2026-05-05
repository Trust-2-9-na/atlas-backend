package controllers

import (
	"bytes"
	"encoding/csv"
	"net/http"
	"strconv"
	"strings"
	"sync"

	corecontrollers "atlas-erp/services/core/controllers"
	"atlas-erp/services/modules/hr/asset_inventory/models"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

func (c Construct) AssetSummaryReport(w http.ResponseWriter, r *http.Request) {
	if !requireTenantHRStaff(w, r) {
		return
	}
	tenantID, ok := tenantIDFromRequest(w, r)
	if !ok {
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, c.assetSummary(tenantID))
}

func (c Construct) ExportAssets(w http.ResponseWriter, r *http.Request) {
	if !requireTenantHRStaff(w, r) {
		return
	}
	tenantID, ok := tenantIDFromRequest(w, r)
	if !ok {
		return
	}
	var rows []models.Asset
	if err := c.DB.Where("tenant_id = ?", tenantID).Order("created_at DESC").Find(&rows).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to export assets")
		return
	}
	var buf bytes.Buffer
	writer := csv.NewWriter(&buf)
	_ = writer.Write([]string{
		"asset_tag",
		"description",
		"serial_number",
		"category_id",
		"accounting_reference",
		"model",
		"manufacturer",
		"status",
		"current_location",
		"supplier",
		"currency",
		"purchase_cost_zmw",
		"depreciation_value_zmw",
		"net_book_value_zmw",
		"purchase_cost_usd",
		"depreciation_value_usd",
		"net_book_value_usd",
		"disposal_period",
		"depreciation_percent",
		"custodian_employee_id",
	})
	for _, row := range rows {
		cust := ""
		if row.CustodianEmployeeID != nil {
			cust = row.CustodianEmployeeID.String()
		}
		fp := func(p *float64) string {
			if p == nil {
				return ""
			}
			return strconv.FormatFloat(*p, 'f', 2, 64)
		}
		_ = writer.Write([]string{
			row.AssetTag,
			row.Description,
			row.SerialNumber,
			row.CategoryID.String(),
			row.AccountingRef,
			row.Model,
			row.Manufacturer,
			string(row.Status),
			row.CurrentLocation,
			row.Supplier,
			row.Currency,
			fp(row.PurchaseCostZMW),
			fp(row.DepreciationZMW),
			fp(row.NetBookValueZMW),
			fp(row.PurchaseCostUSD),
			fp(row.DepreciationUSD),
			fp(row.NetBookValueUSD),
			row.DisposalPeriod,
			fp(row.DepreciationPct),
			cust,
		})
	}
	writer.Flush()
	writeAssetCSV(w, "assets.csv", buf.Bytes())
}

func (c Construct) ExportAssetSummary(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := tenantIDFromRequest(w, r)
	if !ok {
		return
	}
	summary := c.assetSummary(tenantID)
	var buf bytes.Buffer
	writer := csv.NewWriter(&buf)
	_ = writer.Write([]string{"metric", "value"})
	for key, value := range summary {
		_ = writer.Write([]string{key, strconv.FormatInt(value, 10)})
	}
	writer.Flush()
	writeAssetCSV(w, "asset-summary.csv", buf.Bytes())
}

func (c Construct) ExportAssetHandovers(w http.ResponseWriter, r *http.Request) {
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
	if err := query.Order("handover_date DESC").Find(&rows).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to export handovers")
		return
	}
	var buf bytes.Buffer
	writer := csv.NewWriter(&buf)
	_ = writer.Write([]string{"assignment_id", "asset_id", "employee_id", "handover_date", "return_condition", "location", "witness_name", "witness_employee_id", "received_by_user_id", "notes"})
	for _, row := range rows {
		wid := ""
		if row.WitnessEmployeeID != nil {
			wid = row.WitnessEmployeeID.String()
		}
		rbid := ""
		if row.ReceivedByUserID != nil {
			rbid = row.ReceivedByUserID.String()
		}
		_ = writer.Write([]string{
			row.AssignmentID.String(),
			row.AssetID.String(),
			row.EmployeeID.String(),
			row.HandoverDate.Format("2006-01-02"),
			row.ReturnCondition,
			row.Location,
			row.WitnessName,
			wid,
			rbid,
			row.Notes,
		})
	}
	writer.Flush()
	writeAssetCSV(w, "asset-handovers.csv", buf.Bytes())
}

func (c Construct) assetSummary(tenantID uuid.UUID) map[string]int64 {
	result := map[string]int64{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	count := func(key string, query *gorm.DB) {
		defer wg.Done()
		var value int64
		query.Count(&value)
		mu.Lock()
		result[key] = value
		mu.Unlock()
	}
	wg.Add(11)
	go count("assets", c.DB.Model(&models.Asset{}).Where("tenant_id = ?", tenantID))
	go count("available", c.DB.Model(&models.Asset{}).Where("tenant_id = ? AND status = ?", tenantID, models.AssetStatusAvailable))
	go count("assigned", c.DB.Model(&models.Asset{}).Where("tenant_id = ? AND status = ?", tenantID, models.AssetStatusAssigned))
	go count("maintenance", c.DB.Model(&models.Asset{}).Where("tenant_id = ? AND status = ?", tenantID, models.AssetStatusInMaintenance))
	go count("suspended", c.DB.Model(&models.Asset{}).Where("tenant_id = ? AND status = ?", tenantID, models.AssetStatusSuspended))
	go count("retired", c.DB.Model(&models.Asset{}).Where("tenant_id = ? AND status = ?", tenantID, models.AssetStatusRetired))
	go count("lost", c.DB.Model(&models.Asset{}).Where("tenant_id = ? AND status = ?", tenantID, models.AssetStatusLost))
	go count("active_assignments", c.DB.Model(&models.AssetAssignment{}).Where("tenant_id = ? AND is_active = true", tenantID))
	go count("open_maintenance_requests", c.DB.Model(&models.AssetMaintenanceRequest{}).Where("tenant_id = ? AND status = ?", tenantID, "Open"))
	go count("handovers", c.DB.Model(&models.AssetHandover{}).Where("tenant_id = ?", tenantID))
	go count("pending_custody_returns", c.DB.Model(&models.CustodyReturnRequest{}).Where("tenant_id = ? AND status = ?", tenantID, models.CustodyReturnStatusPending))
	wg.Wait()
	return result
}

func writeAssetCSV(w http.ResponseWriter, filename string, body []byte) {
	w.Header().Set("Content-Type", "text/csv")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}
