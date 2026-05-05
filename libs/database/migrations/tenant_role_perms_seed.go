package migrations

import (
	"encoding/json"
	"log"
	"strings"

	"atlas-erp/libs/database"
	"atlas-erp/services/core/models"
)

// seedTenantHRBuiltinPermissionsDefaults sets module-level HR entitlement on seeded tenant admins / HR managers
// whose permissions payload is empty, so JWTs carry effective_permissions for finer checks.
func seedTenantHRBuiltinPermissionsDefaults() error {
	db := database.New().DB()
	payload, err := json.Marshal([]string{"module:hr"})
	if err != nil {
		return err
	}
	names := []string{"tenant_admin", "hr_manager", "supervisor", "it", "department_head"}
	var roles []models.Role
	if err := db.Where("tenant_id IS NOT NULL AND LOWER(TRIM(name)) IN ?", names).Find(&roles).Error; err != nil {
		return err
	}
	var updated int
	for _, row := range roles {
		raw := strings.TrimSpace(string(row.Permissions))
		if raw == "" || raw == "null" || raw == `""` || raw == "[]" {
			if err := db.Model(&models.Role{}).Where("id = ?", row.ID).Update("permissions", payload).Error; err != nil {
				return err
			}
			updated++
		}
	}
	if updated > 0 {
		log.Printf("Backfilled HR module permissions on %d built-in tenant role rows.\n", updated)
	}
	return nil
}
