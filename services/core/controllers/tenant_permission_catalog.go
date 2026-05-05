package controllers

import (
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"atlas-erp/services/core/models"
)

// Tenant-defined roles may only attach module/feature keys (never platform wildcard or system.* keys).

func tenantOnlyExtraAssignableKeys() []string {
	return []string{
		"hr.leave.approve_team",
		"tenant.roles.manage",
	}
}

func BuildTenantAssignablePermissionCatalog(db *gorm.DB) (map[string]struct{}, error) {
	set := make(map[string]struct{})
	for _, k := range tenantOnlyExtraAssignableKeys() {
		set[strings.TrimSpace(k)] = struct{}{}
	}
	var modules []models.Module
	if err := db.Order("key ASC").Find(&modules).Error; err != nil {
		return nil, err
	}
	var subs []models.ModuleSubmodule
	if err := db.Order("key ASC").Find(&subs).Error; err != nil {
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

func validateTenantAssignablePermissionKeys(keys []string, catalog map[string]struct{}) error {
	found := false
	for _, k := range keys {
		k = strings.TrimSpace(k)
		if k == "" {
			continue
		}
		found = true
		if k == "*" {
			return errors.New("wildcard permission is not allowed on tenant-defined roles")
		}
		if strings.HasPrefix(k, "system.") {
			return errors.New("platform permissions cannot be granted to tenant-defined roles")
		}
		if _, ok := catalog[k]; !ok {
			return fmt.Errorf("unknown permission: %s", k)
		}
	}
	if !found {
		return errors.New("at least one permission is required")
	}
	return nil
}
