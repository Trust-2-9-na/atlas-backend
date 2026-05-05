package controllers

import (
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"sort"
	"strings"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
	"gorm.io/datatypes"

	"atlas-erp/services/core/middlewares"
	"atlas-erp/services/core/models"
)

var (
	tenantOrgRoleNamePattern = regexp.MustCompile(`^[a-z][a-z0-9_]{2,62}$`)

	reservedTenantOrgRoleLower = map[string]string{
		"system_admin":       "reserved",
		"tenant_admin":       "reserved",
		"employee":           "reserved",
		"finance_manager":    "reserved",
		"hr_manager":         "reserved",
		"sales_manager":      "reserved",
		"inventory_manager":  "reserved",
		"project_manager":    "reserved",
		"viewer":             "reserved",
	}
)

func normalizedTenantOrgRoleInput(name string) (string, error) {
	key := strings.TrimSpace(strings.ToLower(name))
	if !tenantOrgRoleNamePattern.MatchString(key) {
		return "", errors.New("invalid role key: use 3–63 chars, lowercase letters, digits, underscores; must start with a letter")
	}
	if _, blocked := reservedTenantOrgRoleLower[key]; blocked {
		return "", errors.New("this role key is reserved for built-in assignments")
	}
	return key, nil
}

func (c Construct) ListTenantAssignablePermissions(w http.ResponseWriter, r *http.Request) {
	set, err := BuildTenantAssignablePermissionCatalog(c.DB)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to build permission catalog")
		return
	}
	keys := make([]string, 0, len(set))
	for k := range set {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	WriteJSON(w, http.StatusOK, keys)
}

func (c Construct) ListTenantOrganizationRoles(w http.ResponseWriter, r *http.Request) {
	tenantID := middlewares.GetTenantID(r)
	if tenantID == uuid.Nil {
		WriteError(w, http.StatusBadRequest, "tenant context missing")
		return
	}
	var rows []models.Role
	if err := c.DB.Where("tenant_id = ?", tenantID).Order("name ASC").Find(&rows).Error; err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to list roles")
		return
	}
	WriteJSON(w, http.StatusOK, rows)
}

type createTenantOrgRoleReq struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Permissions []string `json:"permissions"`
}

func (c Construct) CreateTenantOrganizationRole(w http.ResponseWriter, r *http.Request) {
	tenant := middlewares.GetTenant(r)
	if tenant == nil || !tenant.AllowCustomRoles {
		WriteError(w, http.StatusForbidden, "custom organizational roles are not enabled for this workspace (ask your platform administrator)")
		return
	}
	var req createTenantOrgRoleReq
	if !DecodeJSON(r, &req) {
		WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	key, err := normalizedTenantOrgRoleInput(req.Name)
	if err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	catalog, err := BuildTenantAssignablePermissionCatalog(c.DB)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to build permission catalog")
		return
	}
	if err := validateTenantAssignablePermissionKeys(req.Permissions, catalog); err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	permsNorm := normalizeTenantPermissionList(req.Permissions)
	raw, err := json.Marshal(permsNorm)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to encode permissions")
		return
	}
	var dup int64
	c.DB.Model(&models.Role{}).Where("tenant_id = ? AND LOWER(TRIM(name)) = ?", tenant.ID, key).Count(&dup)
	if dup > 0 {
		WriteError(w, http.StatusConflict, "a role with this key already exists")
		return
	}
	tid := tenant.ID
	row := models.Role{
		TenantID:    &tid,
		Name:        key,
		Description: strings.TrimSpace(req.Description),
		Permissions: datatypes.JSON(raw),
	}
	if err := c.DB.Create(&row).Error; err != nil {
		WriteError(w, http.StatusBadRequest, "failed to create role")
		return
	}
	WriteJSON(w, http.StatusCreated, row)
}

type patchTenantOrgRoleReq struct {
	Description *string   `json:"description"`
	Permissions *[]string `json:"permissions"`
}

func (c Construct) PatchTenantOrganizationRole(w http.ResponseWriter, r *http.Request) {
	tenant := middlewares.GetTenant(r)
	if tenant == nil || !tenant.AllowCustomRoles {
		WriteError(w, http.StatusForbidden, "custom organizational roles are not enabled for this workspace")
		return
	}
	id, err := uuid.Parse(strings.TrimSpace(mux.Vars(r)["id"]))
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid role id")
		return
	}
	var row models.Role
	if err := c.DB.Where("tenant_id = ? AND id = ?", tenant.ID, id).First(&row).Error; err != nil {
		WriteError(w, http.StatusNotFound, "role not found")
		return
	}
	key := strings.ToLower(strings.TrimSpace(row.Name))
	if _, builtin := reservedTenantOrgRoleLower[key]; builtin && row.TenantID != nil {
		WriteError(w, http.StatusBadRequest, "built-in tenant roles cannot be edited through this endpoint")
		return
	}

	var req patchTenantOrgRoleReq
	if !DecodeJSON(r, &req) {
		WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	updates := map[string]interface{}{}
	if req.Description != nil {
		updates["description"] = strings.TrimSpace(*req.Description)
	}
	if req.Permissions != nil {
		catalog, cerr := BuildTenantAssignablePermissionCatalog(c.DB)
		if cerr != nil {
			WriteError(w, http.StatusInternalServerError, "failed to build permission catalog")
			return
		}
		if err := validateTenantAssignablePermissionKeys(*req.Permissions, catalog); err != nil {
			WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
		permsNorm := normalizeTenantPermissionList(*req.Permissions)
		raw, jerr := json.Marshal(permsNorm)
		if jerr != nil {
			WriteError(w, http.StatusInternalServerError, "failed to encode permissions")
			return
		}
		updates["permissions"] = datatypes.JSON(raw)
	}
	if len(updates) == 0 {
		WriteError(w, http.StatusBadRequest, "no updates provided")
		return
	}
	if err := c.DB.Model(&row).Updates(updates).Error; err != nil {
		WriteError(w, http.StatusBadRequest, "failed to update role")
		return
	}
	c.DB.Where("tenant_id = ? AND id = ?", tenant.ID, id).First(&row)
	WriteJSON(w, http.StatusOK, row)
}

func (c Construct) DeleteTenantOrganizationRole(w http.ResponseWriter, r *http.Request) {
	tenant := middlewares.GetTenant(r)
	if tenant == nil || !tenant.AllowCustomRoles {
		WriteError(w, http.StatusForbidden, "custom organizational roles are not enabled for this workspace")
		return
	}
	id, err := uuid.Parse(strings.TrimSpace(mux.Vars(r)["id"]))
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid role id")
		return
	}
	var row models.Role
	if err := c.DB.Where("tenant_id = ? AND id = ?", tenant.ID, id).First(&row).Error; err != nil {
		WriteError(w, http.StatusNotFound, "role not found")
		return
	}
	key := strings.ToLower(strings.TrimSpace(row.Name))
	if _, builtin := reservedTenantOrgRoleLower[key]; builtin && row.TenantID != nil {
		WriteError(w, http.StatusBadRequest, "built-in tenant roles cannot be deleted")
		return
	}
	var refs int64
	c.DB.Model(&models.UserRole{}).Where("role_id = ?", id).Count(&refs)
	if refs > 0 {
		WriteError(w, http.StatusBadRequest, "role is assigned to users; remove assignments first")
		return
	}
	if err := c.DB.Delete(&row).Error; err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to delete role")
		return
	}
	WriteJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func normalizeTenantPermissionList(keys []string) []string {
	seen := make(map[string]struct{})
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		k = strings.TrimSpace(k)
		if k == "" {
			continue
		}
		if _, ok := seen[k]; ok {
			continue
		}
		seen[k] = struct{}{}
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
