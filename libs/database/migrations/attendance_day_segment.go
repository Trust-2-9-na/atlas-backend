package migrations

import (
	"fmt"

	"gorm.io/gorm"
)

// AttendanceEmployeeDaySegmentMigrate prepares employee_attendance for up to three in/out
// sessions per calendar day (day_segment 1..3). Run before AutoMigrate.
func AttendanceEmployeeDaySegmentMigrate(db *gorm.DB) error {
	if db == nil || db.Dialector.Name() != "postgres" {
		return nil
	}
	if err := db.Exec(`
		ALTER TABLE employee_attendance
		ADD COLUMN IF NOT EXISTS day_segment SMALLINT NOT NULL DEFAULT 1
	`).Error; err != nil {
		return err
	}

	var cons []string
	if err := db.Raw(`
		SELECT c.conname
		FROM pg_constraint c
		JOIN pg_class t ON c.conrelid = t.oid
		WHERE t.relname = 'employee_attendance'
		  AND c.contype = 'u'
		  AND pg_get_constraintdef(c.oid) NOT LIKE '%day_segment%'
	`).Scan(&cons).Error; err != nil {
		return err
	}
	for _, name := range cons {
		stmt := fmt.Sprintf(`ALTER TABLE employee_attendance DROP CONSTRAINT IF EXISTS %q`, name)
		if err := db.Exec(stmt).Error; err != nil {
			return err
		}
	}

	for _, n := range []string{
		"idx_attendance_employee_date",
		"uni__employee_attendances_tenant_id_employee_id_attendance_date",
	} {
		_ = db.Exec(`DROP INDEX IF EXISTS ` + n).Error
	}

	return nil
}
