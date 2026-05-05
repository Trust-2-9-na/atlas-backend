package migrations

import (
	"encoding/json"
	"errors"
	"log"
	"strings"

	"atlas-erp/libs/database"
	"atlas-erp/services/core/models"

	"gorm.io/gorm"
)

// seedTenantHRExtraBuiltinRoles ensures supervisor, it, and department_head exist per tenant with HR module entitlement.
func seedTenantHRExtraBuiltinRoles() error {
	db := database.New().DB()
	payload, err := json.Marshal([]string{"module:hr"})
	if err != nil {
		return err
	}
	type nr struct {
		name string
		desc string
	}
	roles := []nr{
		{"supervisor", "Supervisor"},
		{"it", "IT"},
		{"department_head", "Department head"},
	}
	var tenants []models.Tenant
	if err := db.Find(&tenants).Error; err != nil {
		return err
	}
	created := 0
	for _, tenant := range tenants {
		tid := tenant.ID
		for _, role := range roles {
			var row models.Role
			err := db.Where("tenant_id = ? AND LOWER(TRIM(name)) = ?", tid, role.name).First(&row).Error
			if errors.Is(err, gorm.ErrRecordNotFound) {
				row = models.Role{
					TenantID:    &tid,
					Name:        role.name,
					Description: role.desc + " — HR workspace access",
					Permissions: payload,
				}
				if err := db.Create(&row).Error; err != nil {
					return err
				}
				created++
				continue
			}
			if err != nil {
				return err
			}
			raw := strings.TrimSpace(string(row.Permissions))
			if raw == "" || raw == "null" || raw == `""` || raw == "[]" {
				if err := db.Model(&models.Role{}).Where("id = ?", row.ID).Update("permissions", payload).Error; err != nil {
					return err
				}
			}
		}
	}
	if created > 0 {
		log.Printf("Created %d extra HR tenant role rows (supervisor / it / department_head).\n", created)
	}
	return nil
}
