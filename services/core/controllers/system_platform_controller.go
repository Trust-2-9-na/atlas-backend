package controllers

import (
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strings"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
	"gorm.io/datatypes"

	"atlas-erp/services/core/models"
	"atlas-erp/services/core/utils"
)

const reservedPlatformRole = "system_admin"

func staticPermissionKeys() []string {
	return []string{
		"*",
		"system.tenants",
		"system.users",
		"system.roles",
		"system.audit",
		"system.modules",
		"system.subscriptions",
	}
}

func (c Construct) permissionCatalogSet() (map[string]struct{}, error) {
	set := make(map[string]struct{})
	for _, k := range staticPermissionKeys() {
		set[k] = struct{}{}
	}
	var modules []models.Module
	if err := c.DB.Order("key ASC").Find(&modules).Error; err != nil {
		return nil, err
	}
	var subs []models.ModuleSubmodule
	if err := c.DB.Order("key ASC").Find(&subs).Error; err != nil {
		return nil, err
	}
	modByID := make(map[uuid.UUID]models.Module)
	for _, m := range modules {
		modByID[m.ID] = m
		set["module:"+m.Key] = struct{}{}
	}
	for _, s := range subs {
		if m, ok := modByID[s.ModuleID]; ok {
			set["submodule:"+m.Key+"."+s.Key] = struct{}{}
		}
	}
	return set, nil
}

func validatePermissionKeys(keys []string, catalog map[string]struct{}) error {
	if len(keys) == 0 {
		return errors.New("at least one permission is required")
	}
	if len(keys) == 1 && keys[0] == "*" {
		return nil
	}
	for _, k := range keys {
		k = strings.TrimSpace(k)
		if k == "" || k == "*" {
			return errors.New("wildcard * cannot be combined with other permissions")
		}
		if _, ok := catalog[k]; !ok {
			return errors.New("unknown permission: " + k)
		}
	}
	return nil
}

func normalizePlatformRoleKey(name string) string {
	return strings.ReplaceAll(slugify(name), "-", "_")
}

// ListModuleRegistry returns all modules and submodules from the catalog.
func (c Construct) ListModuleRegistry(w http.ResponseWriter, r *http.Request) {
	var modules []models.Module
	if err := c.DB.Order("name ASC").Find(&modules).Error; err != nil {
		utils.InternalError(w, "failed to list modules")
		return
	}
	out := make([]map[string]interface{}, 0, len(modules))
	for _, m := range modules {
		var submodules []models.ModuleSubmodule
		if err := c.DB.Where("module_id = ?", m.ID).Order("name ASC").Find(&submodules).Error; err != nil {
			utils.InternalError(w, "failed to list submodules")
			return
		}
		out = append(out, map[string]interface{}{
			"key": m.Key, "name": m.Name, "description": m.Description,
			"submodules": submodules,
		})
	}
	utils.WriteSuccess(w, http.StatusOK, "module registry retrieved", out)
}

// ListModuleStats returns enabled adoption counts for modules and submodules.
func (c Construct) ListModuleStats(w http.ResponseWriter, r *http.Request) {
	type row struct {
		Key         string
		Name        string
		TenantCount int64
	}
	var rows []row
	if err := c.DB.Raw(`
		SELECT m.key, m.name, COUNT(DISTINCT tm.tenant_id) AS tenant_count
		FROM modules m
		LEFT JOIN tenant_modules tm ON tm.module_id = m.id AND tm.is_enabled = true
		GROUP BY m.id, m.key, m.name
		ORDER BY m.name ASC
	`).Scan(&rows).Error; err != nil {
		utils.InternalError(w, "failed to load module statistics")
		return
	}

	type subRow struct {
		ModuleKey   string
		Key         string
		Name        string
		TenantCount int64
	}
	var subStats []subRow
	if err := c.DB.Raw(`
		SELECT mo.key AS module_key, ms.key, ms.name, COUNT(DISTINCT ts.tenant_id) AS tenant_count
		FROM module_submodules ms
		JOIN modules mo ON mo.id = ms.module_id
		LEFT JOIN tenant_submodules ts ON ts.submodule_id = ms.id AND ts.is_enabled = true
		GROUP BY mo.key, ms.id, ms.key, ms.name
		ORDER BY mo.key, ms.name
	`).Scan(&subStats).Error; err != nil {
		utils.InternalError(w, "failed to load submodule statistics")
		return
	}

	subByModule := map[string][]map[string]interface{}{}
	for _, s := range subStats {
		subByModule[s.ModuleKey] = append(subByModule[s.ModuleKey], map[string]interface{}{
			"key": s.Key, "name": s.Name, "tenant_count": s.TenantCount,
		})
	}

	payload := make([]map[string]interface{}, 0, len(rows))
	for _, rw := range rows {
		payload = append(payload, map[string]interface{}{
			"key": rw.Key, "name": rw.Name, "tenant_count": rw.TenantCount,
			"submodules": subByModule[rw.Key],
		})
	}
	utils.WriteSuccess(w, http.StatusOK, "module statistics retrieved", payload)
}

// ListPermissionCatalog returns assignable permission keys for platform roles.
func (c Construct) ListPermissionCatalog(w http.ResponseWriter, r *http.Request) {
	set, err := c.permissionCatalogSet()
	if err != nil {
		utils.InternalError(w, "failed to build permission catalog")
		return
	}
	keys := make([]string, 0, len(set))
	for k := range set {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	utils.WriteSuccess(w, http.StatusOK, "permission catalog retrieved", keys)
}

// ListSystemRoles lists roles with tenant_id NULL (platform scope).
func (c Construct) ListSystemRoles(w http.ResponseWriter, r *http.Request) {
	var roles []models.Role
	if err := c.DB.Where("tenant_id IS NULL").Order("name ASC").Find(&roles).Error; err != nil {
		utils.InternalError(w, "failed to list roles")
		return
	}
	utils.WriteSuccess(w, http.StatusOK, "roles retrieved", roles)
}

type createSystemRoleRequest struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Permissions []string `json:"permissions"`
}

// CreateSystemRole creates a platform-scoped role with a JSON permission list.
func (c Construct) CreateSystemRole(w http.ResponseWriter, r *http.Request) {
	var req createSystemRoleRequest
	if err := utils.DecodeJSON(r, &req); err != nil {
		utils.BadRequest(w, "invalid request body", nil)
		return
	}
	key := normalizePlatformRoleKey(req.Name)
	if key == "" || key == reservedPlatformRole {
		utils.BadRequest(w, "invalid or reserved role name", nil)
		return
	}
	if err := validatePlatformRoleName(key); err != nil {
		utils.BadRequest(w, err.Error(), nil)
		return
	}
	catalog, err := c.permissionCatalogSet()
	if err != nil {
		utils.InternalError(w, "failed to load permission catalog")
		return
	}
	if err := validatePermissionKeys(req.Permissions, catalog); err != nil {
		utils.BadRequest(w, err.Error(), nil)
		return
	}
	raw, err := json.Marshal(req.Permissions)
	if err != nil {
		utils.InternalError(w, "failed to encode permissions")
		return
	}

	var existing int64
	c.DB.Model(&models.Role{}).Where("tenant_id IS NULL AND name = ?", key).Count(&existing)
	if existing > 0 {
		utils.BadRequest(w, "role already exists", nil)
		return
	}

	role := models.Role{
		TenantID:    nil,
		Name:        key,
		Description: strings.TrimSpace(req.Description),
		Permissions: datatypes.JSON(raw),
	}
	if err := c.DB.Create(&role).Error; err != nil {
		utils.InternalError(w, "failed to create role")
		return
	}
	c.createAuditLog(r, nil, "platform.role_created", "role", role.ID.String(), "")
	utils.WriteSuccess(w, http.StatusCreated, "role created", role)
}

type patchSystemRoleRequest struct {
	Description *string   `json:"description"`
	Permissions *[]string `json:"permissions"`
	Name        *string   `json:"name"`
}

// PatchSystemRole updates a platform role; system_admin permissions are immutable.
func (c Construct) PatchSystemRole(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(mux.Vars(r)["id"])
	if err != nil {
		utils.BadRequest(w, "invalid role id", nil)
		return
	}
	var role models.Role
	if err := c.DB.Where("tenant_id IS NULL AND id = ?", id).First(&role).Error; err != nil {
		utils.NotFound(w, "role not found")
		return
	}

	var req patchSystemRoleRequest
	if err := utils.DecodeJSON(r, &req); err != nil {
		utils.BadRequest(w, "invalid request body", nil)
		return
	}

	if role.Name == reservedPlatformRole {
		if req.Name != nil && strings.TrimSpace(*req.Name) != "" && normalizePlatformRoleKey(*req.Name) != reservedPlatformRole {
			utils.Forbidden(w, "cannot rename system_admin role")
			return
		}
		if req.Permissions != nil {
			utils.Forbidden(w, "cannot change permissions on system_admin role")
			return
		}
	}

	updates := map[string]interface{}{}
	if req.Description != nil {
		updates["description"] = strings.TrimSpace(*req.Description)
	}
	if req.Permissions != nil {
		catalog, err := c.permissionCatalogSet()
		if err != nil {
			utils.InternalError(w, "failed to load permission catalog")
			return
		}
		if err := validatePermissionKeys(*req.Permissions, catalog); err != nil {
			utils.BadRequest(w, err.Error(), nil)
			return
		}
		raw, err := json.Marshal(*req.Permissions)
		if err != nil {
			utils.InternalError(w, "failed to encode permissions")
			return
		}
		updates["permissions"] = datatypes.JSON(raw)
	}
	if req.Name != nil && role.Name != reservedPlatformRole {
		key := normalizePlatformRoleKey(*req.Name)
		if key == "" || key == reservedPlatformRole {
			utils.BadRequest(w, "invalid or reserved role name", nil)
			return
		}
		if err := validatePlatformRoleName(key); err != nil {
			utils.BadRequest(w, err.Error(), nil)
			return
		}
		var count int64
		c.DB.Model(&models.Role{}).Where("tenant_id IS NULL AND name = ? AND id <> ?", key, role.ID).Count(&count)
		if count > 0 {
			utils.BadRequest(w, "role name already in use", nil)
			return
		}
		updates["name"] = key
	}

	if len(updates) == 0 {
		utils.BadRequest(w, "no updates provided", nil)
		return
	}

	if err := c.DB.Model(&role).Updates(updates).Error; err != nil {
		utils.InternalError(w, "failed to update role")
		return
	}
	c.DB.First(&role, "id = ?", role.ID)
	c.createAuditLog(r, nil, "platform.role_updated", "role", role.ID.String(), "")
	utils.WriteSuccess(w, http.StatusOK, "role updated", role)
}

// DeleteSystemRole removes a platform role if unused.
func (c Construct) DeleteSystemRole(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(mux.Vars(r)["id"])
	if err != nil {
		utils.BadRequest(w, "invalid role id", nil)
		return
	}
	var role models.Role
	if err := c.DB.Where("tenant_id IS NULL AND id = ?", id).First(&role).Error; err != nil {
		utils.NotFound(w, "role not found")
		return
	}
	if role.Name == reservedPlatformRole {
		utils.Forbidden(w, "cannot delete system_admin role")
		return
	}

	var userCount int64
	c.DB.Table("user_roles").Where("role_id = ?", role.ID).Count(&userCount)
	if userCount > 0 {
		utils.BadRequest(w, "role is assigned to users; reassign before deleting", nil)
		return
	}

	if err := c.DB.Delete(&role).Error; err != nil {
		utils.InternalError(w, "failed to delete role")
		return
	}
	c.createAuditLog(r, nil, "platform.role_deleted", "role", id.String(), "")
	utils.WriteSuccess(w, http.StatusOK, "role deleted", map[string]string{"status": "deleted"})
}
