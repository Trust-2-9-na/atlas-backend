package controllers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	corecontrollers "atlas-erp/services/core/controllers"
	"atlas-erp/services/modules/hr/asset_inventory/models"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
	"gorm.io/gorm"
)

type assetRequest struct {
	CategoryID           uuid.UUID          `json:"category_id"`
	AssetTag             string             `json:"asset_tag"`
	SerialNumber         string             `json:"serial_number"`
	Model                string             `json:"model"`
	Manufacturer         string             `json:"manufacturer"`
	Description          string             `json:"description"`
	AccountingReference  string             `json:"accounting_reference"`
	Supplier             string             `json:"supplier"`
	PurchaseDate         string             `json:"purchase_date"`
	PurchaseCost         *float64           `json:"purchase_cost"`
	Currency             string             `json:"currency"`
	PurchaseCostZMW      *float64           `json:"purchase_cost_zmw"`
	DepreciationValueZMW *float64           `json:"depreciation_value_zmw"`
	NetBookValueZMW      *float64           `json:"net_book_value_zmw"`
	PurchaseCostUSD      *float64           `json:"purchase_cost_usd"`
	DepreciationValueUSD *float64           `json:"depreciation_value_usd"`
	NetBookValueUSD      *float64           `json:"net_book_value_usd"`
	DepreciationPercent  *float64           `json:"depreciation_percent"`
	DisposalPeriod       string             `json:"disposal_period"`
	WarrantyExpiry       string             `json:"warranty_expiry"`
	DepreciationMethod   string             `json:"depreciation_method"`
	Status               models.AssetStatus `json:"status"`
	CurrentLocation      string             `json:"current_location"`
	CustodianEmployeeID  *uuid.UUID         `json:"custodian_employee_id"`
	Notes                string             `json:"notes"`
	DynamicAttributes    map[string]any     `json:"dynamic_attributes"`
	PhotoURL             string             `json:"photo_url"`
}

func validAssetStatus(s models.AssetStatus) bool {
	switch s {
	case models.AssetStatusAvailable,
		models.AssetStatusAssigned,
		models.AssetStatusInMaintenance,
		models.AssetStatusSuspended,
		models.AssetStatusRetired,
		models.AssetStatusLost,
		models.AssetStatusDamaged,
		models.AssetStatusScrapped:
		return true
	default:
		return false
	}
}

func assetUpdatesMap(a models.Asset) map[string]any {
	return map[string]any{
		"category_id":           a.CategoryID,
		"asset_tag":             a.AssetTag,
		"serial_number":         a.SerialNumber,
		"model":                 a.Model,
		"manufacturer":          a.Manufacturer,
		"description":           a.Description,
		"accounting_ref":        a.AccountingRef,
		"supplier":              a.Supplier,
		"purchase_date":         a.PurchaseDate,
		"purchase_cost":         a.PurchaseCost,
		"currency":              a.Currency,
		"purchase_cost_zmw":     a.PurchaseCostZMW,
		"depreciation_zmw":      a.DepreciationZMW,
		"net_book_value_zmw":    a.NetBookValueZMW,
		"purchase_cost_usd":     a.PurchaseCostUSD,
		"depreciation_usd":      a.DepreciationUSD,
		"net_book_value_usd":    a.NetBookValueUSD,
		"depreciation_pct":      a.DepreciationPct,
		"disposal_period":       a.DisposalPeriod,
		"warranty_expiry":       a.WarrantyExpiry,
		"depreciation_method":   a.DepreciationMethod,
		"status":                a.Status,
		"current_location":      a.CurrentLocation,
		"custodian_employee_id": a.CustodianEmployeeID,
		"notes":                 a.Notes,
		"dynamic_attributes":    a.DynamicAttributes,
		"photo_url":             a.PhotoURL,
		"updated_by":            a.UpdatedBy,
	}
}

func (c Construct) ListAssets(w http.ResponseWriter, r *http.Request) {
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
	if categoryID := strings.TrimSpace(r.URL.Query().Get("category_id")); categoryID != "" {
		if parsed, err := uuid.Parse(categoryID); err == nil {
			query = query.Where("category_id = ?", parsed)
		}
	}
	if search := strings.TrimSpace(r.URL.Query().Get("search")); search != "" {
		like := "%" + strings.ToLower(search) + "%"
		query = query.Where(
			"LOWER(asset_tag) LIKE ? OR LOWER(serial_number) LIKE ? OR LOWER(model) LIKE ? OR LOWER(description) LIKE ? OR LOWER(accounting_ref) LIKE ? OR LOWER(supplier) LIKE ? OR LOWER(current_location) LIKE ?",
			like, like, like, like, like, like, like,
		)
	}
	var rows []models.Asset
	if err := query.Order("created_at DESC").Find(&rows).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to list assets")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, rows)
}

func (c Construct) CreateAsset(w http.ResponseWriter, r *http.Request) {
	if !requireTenantHRStaff(w, r) {
		return
	}
	tenantID, ok := tenantIDFromRequest(w, r)
	if !ok {
		return
	}
	row, ok := c.assetFromBody(w, r, tenantID)
	if !ok {
		return
	}
	row.TenantID = tenantID
	row.CreatedBy = userIDFromRequest(r)
	if row.Status == "" {
		row.Status = models.AssetStatusAvailable
	}
	if err := c.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&row).Error; err != nil {
			return err
		}
		return createAssetHistory(tx, tenantID, row.ID, nil, "Created", row.CreatedBy, "", string(row.Status), row.Notes, nil, nil)
	}); err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "failed to create asset: "+err.Error())
		return
	}
	corecontrollers.WriteJSON(w, http.StatusCreated, row)
}

func (c Construct) GetAsset(w http.ResponseWriter, r *http.Request) {
	if !requireTenantHRStaff(w, r) {
		return
	}
	row, ok := c.assetFromRequest(w, r)
	if !ok {
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, row)
}

func (c Construct) UpdateAsset(w http.ResponseWriter, r *http.Request) {
	if !requireTenantHRStaff(w, r) {
		return
	}
	row, ok := c.assetFromRequest(w, r)
	if !ok {
		return
	}
	dec := json.NewDecoder(r.Body)
	dec.UseNumber()
	var patch map[string]json.RawMessage
	if err := dec.Decode(&patch); err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	next, err := mergeAssetJSONPatch(row, patch)
	if err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if next.CategoryID == uuid.Nil || !c.assetCategoryExists(row.TenantID, next.CategoryID) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "valid category_id is required")
		return
	}
	if strings.TrimSpace(next.AssetTag) == "" {
		corecontrollers.WriteError(w, http.StatusBadRequest, "asset_tag is required")
		return
	}
	if strings.TrimSpace(next.PhotoURL) == "" {
		corecontrollers.WriteError(w, http.StatusBadRequest, "photo_url is required")
		return
	}
	if !validAssetStatus(next.Status) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid status")
		return
	}
	if next.CustodianEmployeeID != nil && *next.CustodianEmployeeID != uuid.Nil {
		if !c.employeeExists(row.TenantID, *next.CustodianEmployeeID) {
			corecontrollers.WriteError(w, http.StatusBadRequest, "custodian_employee_id not found")
			return
		}
	} else {
		next.CustodianEmployeeID = nil
	}
	if err := c.assertAssetStatusWithActiveAssignment(row.TenantID, row.ID, row.Status, next.Status); err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	next.UpdatedBy = userIDFromRequest(r)
	oldStatus := row.Status
	updates := assetUpdatesMap(next)
	err = c.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&row).Updates(updates).Error; err != nil {
			return err
		}
		if oldStatus != next.Status {
			return createAssetHistory(tx, row.TenantID, row.ID, nil, "StatusChanged", next.UpdatedBy, string(oldStatus), string(next.Status), next.Notes, nil, nil)
		}
		return nil
	})
	if err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "failed to update asset: "+err.Error())
		return
	}
	c.DB.First(&row, "id = ?", row.ID)
	corecontrollers.WriteJSON(w, http.StatusOK, row)
}

func (c Construct) assertAssetStatusWithActiveAssignment(tenantID, assetID uuid.UUID, oldStatus, newStatus models.AssetStatus) error {
	if oldStatus == newStatus {
		return nil
	}
	var n int64
	c.DB.Model(&models.AssetAssignment{}).
		Where("tenant_id = ? AND asset_id = ? AND is_active = ?", tenantID, assetID, true).
		Count(&n)
	if n == 0 {
		return nil
	}
	switch newStatus {
	case models.AssetStatusAvailable, models.AssetStatusRetired, models.AssetStatusScrapped, models.AssetStatusLost:
		return errors.New("cannot set this status while the asset has an active assignment; return or transfer it first")
	default:
		return nil
	}
}

func (c Construct) DeleteAsset(w http.ResponseWriter, r *http.Request) {
	if !requireTenantHRStaff(w, r) {
		return
	}
	row, ok := c.assetFromRequest(w, r)
	if !ok {
		return
	}
	var count int64
	c.DB.Model(&models.AssetAssignment{}).Where("tenant_id = ? AND asset_id = ? AND is_active = true", row.TenantID, row.ID).Count(&count)
	if count > 0 {
		corecontrollers.WriteError(w, http.StatusBadRequest, "asset is assigned; return it before deletion")
		return
	}
	if err := c.DB.Delete(&row).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to delete asset")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (c Construct) assetFromRequest(w http.ResponseWriter, r *http.Request) (models.Asset, bool) {
	tenantID, ok := tenantIDFromRequest(w, r)
	if !ok {
		return models.Asset{}, false
	}
	id, err := uuid.Parse(mux.Vars(r)["id"])
	if err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid asset id")
		return models.Asset{}, false
	}
	var row models.Asset
	if err := c.DB.Where("tenant_id = ? AND id = ?", tenantID, id).First(&row).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusNotFound, "asset not found")
		return models.Asset{}, false
	}
	return row, true
}

func (c Construct) assetFromBody(w http.ResponseWriter, r *http.Request, tenantID uuid.UUID) (models.Asset, bool) {
	var req assetRequest
	if !corecontrollers.DecodeJSON(r, &req) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid request body")
		return models.Asset{}, false
	}
	if req.CategoryID == uuid.Nil || !c.assetCategoryExists(tenantID, req.CategoryID) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "valid category_id is required")
		return models.Asset{}, false
	}
	if strings.TrimSpace(req.AssetTag) == "" {
		corecontrollers.WriteError(w, http.StatusBadRequest, "asset_tag is required")
		return models.Asset{}, false
	}
	if strings.TrimSpace(req.PhotoURL) == "" {
		corecontrollers.WriteError(w, http.StatusBadRequest, "photo_url is required")
		return models.Asset{}, false
	}
	if req.Status != "" && !validAssetStatus(req.Status) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid status")
		return models.Asset{}, false
	}
	if req.CustodianEmployeeID != nil && *req.CustodianEmployeeID != uuid.Nil {
		if !c.employeeExists(tenantID, *req.CustodianEmployeeID) {
			corecontrollers.WriteError(w, http.StatusBadRequest, "custodian_employee_id not found")
			return models.Asset{}, false
		}
	}
	purchaseDate, err := parseOptionalDate(req.PurchaseDate)
	if err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "purchase_date must be YYYY-MM-DD")
		return models.Asset{}, false
	}
	warrantyExpiry, err := parseOptionalDate(req.WarrantyExpiry)
	if err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "warranty_expiry must be YYYY-MM-DD")
		return models.Asset{}, false
	}
	attrs, _ := json.Marshal(req.DynamicAttributes)
	cur := strings.ToUpper(strings.TrimSpace(req.Currency))
	if cur == "" {
		cur = "USD"
	}
	var custodian *uuid.UUID
	if req.CustodianEmployeeID != nil && *req.CustodianEmployeeID != uuid.Nil {
		custodian = req.CustodianEmployeeID
	}
	return models.Asset{
		CategoryID:          req.CategoryID,
		AssetTag:            strings.TrimSpace(req.AssetTag),
		SerialNumber:        strings.TrimSpace(req.SerialNumber),
		Model:               strings.TrimSpace(req.Model),
		Manufacturer:        strings.TrimSpace(req.Manufacturer),
		Description:         strings.TrimSpace(req.Description),
		AccountingRef:       strings.TrimSpace(req.AccountingReference),
		Supplier:            strings.TrimSpace(req.Supplier),
		PurchaseDate:        purchaseDate,
		PurchaseCost:        req.PurchaseCost,
		Currency:            cur,
		PurchaseCostZMW:     req.PurchaseCostZMW,
		DepreciationZMW:     req.DepreciationValueZMW,
		NetBookValueZMW:     req.NetBookValueZMW,
		PurchaseCostUSD:     req.PurchaseCostUSD,
		DepreciationUSD:     req.DepreciationValueUSD,
		NetBookValueUSD:     req.NetBookValueUSD,
		DepreciationPct:     req.DepreciationPercent,
		DisposalPeriod:      strings.TrimSpace(req.DisposalPeriod),
		WarrantyExpiry:      warrantyExpiry,
		DepreciationMethod:  strings.TrimSpace(req.DepreciationMethod),
		Status:              req.Status,
		CurrentLocation:     strings.TrimSpace(req.CurrentLocation),
		CustodianEmployeeID: custodian,
		Notes:               strings.TrimSpace(req.Notes),
		PhotoURL:            strings.TrimSpace(req.PhotoURL),
		DynamicAttributes:   attrs,
	}, true
}

func mergeAssetJSONPatch(base models.Asset, patch map[string]json.RawMessage) (models.Asset, error) {
	next := base
	for key, raw := range patch {
		switch key {
		case "category_id":
			var id uuid.UUID
			if err := json.Unmarshal(raw, &id); err != nil || id == uuid.Nil {
				return models.Asset{}, errors.New("category_id must be a valid UUID")
			}
			next.CategoryID = id
		case "asset_tag":
			var s string
			if err := json.Unmarshal(raw, &s); err != nil {
				return models.Asset{}, err
			}
			next.AssetTag = strings.TrimSpace(s)
		case "serial_number":
			var s string
			if err := json.Unmarshal(raw, &s); err != nil {
				return models.Asset{}, err
			}
			next.SerialNumber = strings.TrimSpace(s)
		case "model":
			var s string
			if err := json.Unmarshal(raw, &s); err != nil {
				return models.Asset{}, err
			}
			next.Model = strings.TrimSpace(s)
		case "manufacturer":
			var s string
			if err := json.Unmarshal(raw, &s); err != nil {
				return models.Asset{}, err
			}
			next.Manufacturer = strings.TrimSpace(s)
		case "description":
			var s string
			if err := json.Unmarshal(raw, &s); err != nil {
				return models.Asset{}, err
			}
			next.Description = strings.TrimSpace(s)
		case "accounting_reference":
			var s string
			if err := json.Unmarshal(raw, &s); err != nil {
				return models.Asset{}, err
			}
			next.AccountingRef = strings.TrimSpace(s)
		case "supplier":
			var s string
			if err := json.Unmarshal(raw, &s); err != nil {
				return models.Asset{}, err
			}
			next.Supplier = strings.TrimSpace(s)
		case "purchase_date":
			var s string
			if err := json.Unmarshal(raw, &s); err != nil {
				return models.Asset{}, err
			}
			t, err := parseOptionalDate(s)
			if err != nil {
				return models.Asset{}, errors.New("purchase_date must be YYYY-MM-DD")
			}
			next.PurchaseDate = t
		case "warranty_expiry":
			var s string
			if err := json.Unmarshal(raw, &s); err != nil {
				return models.Asset{}, err
			}
			t, err := parseOptionalDate(s)
			if err != nil {
				return models.Asset{}, errors.New("warranty_expiry must be YYYY-MM-DD")
			}
			next.WarrantyExpiry = t
		case "purchase_cost":
			var p *float64
			if err := json.Unmarshal(raw, &p); err != nil {
				return models.Asset{}, err
			}
			next.PurchaseCost = p
		case "currency":
			var s string
			if err := json.Unmarshal(raw, &s); err != nil {
				return models.Asset{}, err
			}
			next.Currency = strings.ToUpper(strings.TrimSpace(s))
			if next.Currency == "" {
				next.Currency = "USD"
			}
		case "purchase_cost_zmw":
			var p *float64
			if err := json.Unmarshal(raw, &p); err != nil {
				return models.Asset{}, err
			}
			next.PurchaseCostZMW = p
		case "depreciation_value_zmw":
			var p *float64
			if err := json.Unmarshal(raw, &p); err != nil {
				return models.Asset{}, err
			}
			next.DepreciationZMW = p
		case "net_book_value_zmw":
			var p *float64
			if err := json.Unmarshal(raw, &p); err != nil {
				return models.Asset{}, err
			}
			next.NetBookValueZMW = p
		case "purchase_cost_usd":
			var p *float64
			if err := json.Unmarshal(raw, &p); err != nil {
				return models.Asset{}, err
			}
			next.PurchaseCostUSD = p
		case "depreciation_value_usd":
			var p *float64
			if err := json.Unmarshal(raw, &p); err != nil {
				return models.Asset{}, err
			}
			next.DepreciationUSD = p
		case "net_book_value_usd":
			var p *float64
			if err := json.Unmarshal(raw, &p); err != nil {
				return models.Asset{}, err
			}
			next.NetBookValueUSD = p
		case "depreciation_percent":
			var p *float64
			if err := json.Unmarshal(raw, &p); err != nil {
				return models.Asset{}, err
			}
			next.DepreciationPct = p
		case "disposal_period":
			var s string
			if err := json.Unmarshal(raw, &s); err != nil {
				return models.Asset{}, err
			}
			next.DisposalPeriod = strings.TrimSpace(s)
		case "depreciation_method":
			var s string
			if err := json.Unmarshal(raw, &s); err != nil {
				return models.Asset{}, err
			}
			next.DepreciationMethod = strings.TrimSpace(s)
		case "status":
			var s models.AssetStatus
			if err := json.Unmarshal(raw, &s); err != nil {
				return models.Asset{}, err
			}
			next.Status = s
		case "current_location":
			var s string
			if err := json.Unmarshal(raw, &s); err != nil {
				return models.Asset{}, err
			}
			next.CurrentLocation = strings.TrimSpace(s)
		case "custodian_employee_id":
			var p *uuid.UUID
			if err := json.Unmarshal(raw, &p); err != nil {
				return models.Asset{}, err
			}
			next.CustodianEmployeeID = p
		case "notes":
			var s string
			if err := json.Unmarshal(raw, &s); err != nil {
				return models.Asset{}, err
			}
			next.Notes = strings.TrimSpace(s)
		case "photo_url":
			var s string
			if err := json.Unmarshal(raw, &s); err != nil {
				return models.Asset{}, err
			}
			next.PhotoURL = strings.TrimSpace(s)
		case "dynamic_attributes":
			var m map[string]any
			if err := json.Unmarshal(raw, &m); err != nil {
				return models.Asset{}, err
			}
			attrs, _ := json.Marshal(m)
			next.DynamicAttributes = attrs
		default:
			// Ignore unknown JSON keys so clients stay forward-compatible.
		}
	}
	return next, nil
}
