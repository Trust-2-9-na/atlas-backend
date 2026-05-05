package migrations

import (
	"errors"
	"log"
	"os"
	"strings"

	"atlas-erp/libs/database"
	"atlas-erp/services/core/models"
	"atlas-erp/services/core/utils"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// seedTenantHrUser optionally creates or updates a tenant user with an HR-capable role when
// SEED_HR_TENANT_SLUG, SEED_HR_EMAIL, and SEED_HR_PASSWORD are all set. Intended for local/dev.
//
// Optional: SEED_HR_FULL_NAME (default "HR Manager"), SEED_HR_ROLE (default "hr_manager"),
// SEED_HR_MUST_CHANGE_PASSWORD=true|false (default false).
func seedTenantHrUser() error {
	slug := strings.TrimSpace(strings.ToLower(os.Getenv("SEED_HR_TENANT_SLUG")))
	email := strings.TrimSpace(strings.ToLower(os.Getenv("SEED_HR_EMAIL")))
	password := os.Getenv("SEED_HR_PASSWORD")
	if slug == "" || email == "" || password == "" {
		log.Println("SEED_HR_TENANT_SLUG / SEED_HR_EMAIL / SEED_HR_PASSWORD not all set; skipping tenant HR user seed.")
		return nil
	}

	fullName := strings.TrimSpace(os.Getenv("SEED_HR_FULL_NAME"))
	if fullName == "" {
		fullName = "HR Manager"
	}

	roleName := strings.TrimSpace(strings.ToLower(os.Getenv("SEED_HR_ROLE")))
	if roleName == "" {
		roleName = "hr_manager"
	}
	if err := utils.RoleValidator(roleName); err != nil {
		return err
	}
	if roleName == "system_admin" {
		return errors.New("SEED_HR_ROLE cannot be system_admin")
	}

	db := database.New().DB()

	var tenant models.Tenant
	if err := db.Where("LOWER(TRIM(slug)) = ?", slug).First(&tenant).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			log.Printf("seedTenantHrUser: no tenant with slug %q; skipping.\n", slug)
			return nil
		}
		return err
	}
	tid := tenant.ID

	passwordHash, err := utils.HashPassword(password)
	if err != nil {
		return err
	}

	mustChange := strings.EqualFold(strings.TrimSpace(os.Getenv("SEED_HR_MUST_CHANGE_PASSWORD")), "true")

	var user models.User
	findErr := db.Unscoped().Where("email = ?", email).First(&user).Error
	if findErr != nil && !errors.Is(findErr, gorm.ErrRecordNotFound) {
		return findErr
	}

	if errors.Is(findErr, gorm.ErrRecordNotFound) {
		user = models.User{
			TenantID:           &tid,
			Email:              email,
			PasswordHash:       passwordHash,
			FullName:           fullName,
			Status:             models.UserStatusActive,
			MustChangePassword: mustChange,
		}
		if err := db.Create(&user).Error; err != nil {
			return err
		}
	} else {
		if user.TenantID == nil || *user.TenantID != tid {
			log.Printf("seedTenantHrUser: email %q already belongs to another tenant or has no tenant; skipping.\n", email)
			return nil
		}
		if user.DeletedAt.Valid {
			user.DeletedAt = gorm.DeletedAt{}
		}
		user.PasswordHash = passwordHash
		user.FullName = fullName
		user.Status = models.UserStatusActive
		user.MustChangePassword = mustChange
		if err := db.Unscoped().Save(&user).Error; err != nil {
			return err
		}
		if err := db.Where("id = ?", user.ID).First(&user).Error; err != nil {
			return err
		}
	}

	role, err := ensureTenantRoleForSeed(db, tid, roleName)
	if err != nil {
		return err
	}
	if err := db.Where("user_id = ? AND role_id = ?", user.ID, role.ID).FirstOrCreate(&models.UserRole{
		UserID: user.ID,
		RoleID: role.ID,
	}).Error; err != nil {
		return err
	}

	log.Printf("Tenant HR user seed ensured (%s @ tenant slug %q as %s).", email, slug, roleName)
	return nil
}

func ensureTenantRoleForSeed(db *gorm.DB, tenantID uuid.UUID, roleName string) (models.Role, error) {
	var role models.Role
	err := db.Where("tenant_id = ? AND name = ?", tenantID, roleName).First(&role).Error
	if err == nil {
		return role, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return role, err
	}
	tid := tenantID
	role = models.Role{
		TenantID:    &tid,
		Name:        roleName,
		Description: "Tenant role (migration seed)",
	}
	return role, db.Create(&role).Error
}
