package migrations

import (
	"fmt"

	"gorm.io/gorm"
)

// DepartmentBranchMigrate adds branch scope to departments and replaces tenant-wide uniqueness
// with composite uniqueness including branch_id (PostgreSQL partial unique indexes for NULL branch_id).
func DepartmentBranchMigrate(db *gorm.DB) error {
	if db == nil || db.Dialector.Name() != "postgres" {
		return nil
	}

	if err := db.Exec(`ALTER TABLE departments ADD COLUMN IF NOT EXISTS branch_id uuid`).Error; err != nil {
		return err
	}

	var cons []string
	if err := db.Raw(`
		SELECT c.conname FROM pg_constraint c
		JOIN pg_class t ON c.conrelid = t.oid
		WHERE t.relname = 'departments' AND c.contype = 'u'
	`).Scan(&cons).Error; err != nil {
		return err
	}
	for _, name := range cons {
		stmt := fmt.Sprintf(`ALTER TABLE departments DROP CONSTRAINT IF EXISTS %q`, name)
		if err := db.Exec(stmt).Error; err != nil {
			return err
		}
	}

	var indexes []string
	if err := db.Raw(`
		SELECT indexname FROM pg_indexes
		WHERE tablename = 'departments' AND indexdef ILIKE '%UNIQUE%'
	`).Scan(&indexes).Error; err != nil {
		return err
	}
	for _, name := range indexes {
		if name == "departments_pkey" {
			continue
		}
		if err := db.Exec(fmt.Sprintf(`DROP INDEX IF EXISTS %q`, name)).Error; err != nil {
			return err
		}
	}

	if err := db.Exec(`
CREATE UNIQUE INDEX IF NOT EXISTS ux_departments_tenant_branch_name
ON departments (tenant_id, branch_id, lower(trim(name)))
WHERE branch_id IS NOT NULL`).Error; err != nil {
		return err
	}
	if err := db.Exec(`
CREATE UNIQUE INDEX IF NOT EXISTS ux_departments_tenant_name_legacy
ON departments (tenant_id, lower(trim(name)))
WHERE branch_id IS NULL`).Error; err != nil {
		return err
	}
	if err := db.Exec(`
CREATE UNIQUE INDEX IF NOT EXISTS ux_departments_tenant_branch_code
ON departments (tenant_id, branch_id, lower(trim(code)))
WHERE branch_id IS NOT NULL AND code IS NOT NULL AND trim(code) <> ''`).Error; err != nil {
		return err
	}
	if err := db.Exec(`
CREATE UNIQUE INDEX IF NOT EXISTS ux_departments_tenant_code_legacy
ON departments (tenant_id, lower(trim(code)))
WHERE branch_id IS NULL AND code IS NOT NULL AND trim(code) <> ''`).Error; err != nil {
		return err
	}

	return nil
}
