package migrations

import (
	"errors"
	"log"
	"os"
	"strings"
	"time"

	"atlas-erp/libs/database"
	"atlas-erp/services/core/models"
	"atlas-erp/services/core/utils"
	employeemodels "atlas-erp/services/modules/hr/employee_biodata/models"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// seedTenantDemoEmployee ensures one HR employee row when SEED_DEMO_EMPLOYEE_TENANT_SLUG is set.
//
// Optional: SEED_DEMO_EMPLOYEE_EMAIL, SEED_DEMO_EMPLOYEE_FIRST_NAME, SEED_DEMO_EMPLOYEE_LAST_NAME,
// SEED_DEMO_EMPLOYEE_JOB_TITLE (default "QA Specialist").
//
// If SEED_DEMO_EMPLOYEE_PASSWORD is set, also creates (or updates) a tenant User with role "employee"
// and links Employee.user_id so they can sign in at /auth/{slug} with work_email + that password.
func seedTenantDemoEmployee() error {
	slug := strings.TrimSpace(strings.ToLower(os.Getenv("SEED_DEMO_EMPLOYEE_TENANT_SLUG")))
	if slug == "" {
		log.Println("SEED_DEMO_EMPLOYEE_TENANT_SLUG not set; skipping demo employee seed.")
		return nil
	}

	db := database.New().DB()

	var tenant models.Tenant
	if err := db.Where("LOWER(TRIM(slug)) = ?", slug).First(&tenant).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			log.Printf("seedTenantDemoEmployee: no tenant with slug %q; skipping.\n", slug)
			return nil
		}
		return err
	}

	email := strings.TrimSpace(strings.ToLower(os.Getenv("SEED_DEMO_EMPLOYEE_EMAIL")))
	if email == "" {
		email = "demo.employee." + slug + "@example.com"
	}

	first := strings.TrimSpace(os.Getenv("SEED_DEMO_EMPLOYEE_FIRST_NAME"))
	if first == "" {
		first = "Demo"
	}
	last := strings.TrimSpace(os.Getenv("SEED_DEMO_EMPLOYEE_LAST_NAME"))
	if last == "" {
		last = "Staff"
	}
	jobTitle := strings.TrimSpace(os.Getenv("SEED_DEMO_EMPLOYEE_JOB_TITLE"))
	if jobTitle == "" {
		jobTitle = "QA Specialist"
	}

	fullName := strings.TrimSpace(first + " " + last)
	if fullName == "" {
		fullName = email
	}

	demoPasswordRaw := os.Getenv("SEED_DEMO_EMPLOYEE_PASSWORD")
	hasDemoLogin := strings.TrimSpace(demoPasswordRaw) != ""

	var linkedUser *models.User
	if hasDemoLogin {
		hash, err := utils.HashPassword(demoPasswordRaw)
		if err != nil {
			return err
		}

		var user models.User
		findErr := db.Unscoped().Where("email = ?", email).First(&user).Error
		if findErr != nil && !errors.Is(findErr, gorm.ErrRecordNotFound) {
			return findErr
		}

		tid := tenant.ID
		if errors.Is(findErr, gorm.ErrRecordNotFound) {
			user = models.User{
				TenantID:           &tid,
				Email:              email,
				PasswordHash:       hash,
				FullName:           fullName,
				Status:             models.UserStatusActive,
				MustChangePassword: false,
			}
			if err := db.Create(&user).Error; err != nil {
				return err
			}
		} else {
			if user.TenantID == nil || *user.TenantID != tenant.ID {
				log.Printf("demo employee seed: email %q already belongs to another tenant; skipping user link.\n", email)
			} else {
				user.PasswordHash = hash
				user.FullName = fullName
				user.Status = models.UserStatusActive
				user.MustChangePassword = false
				if user.DeletedAt.Valid {
					user.DeletedAt = gorm.DeletedAt{}
				}
				if err := db.Unscoped().Save(&user).Error; err != nil {
					return err
				}
				if err := db.Where("id = ?", user.ID).First(&user).Error; err != nil {
					return err
				}
			}
		}

		if user.TenantID != nil && *user.TenantID == tenant.ID && user.ID != uuid.Nil {
			role, err := ensureTenantRoleForSeed(db, tenant.ID, "employee")
			if err != nil {
				return err
			}
			if err := db.Where("user_id = ? AND role_id = ?", user.ID, role.ID).
				FirstOrCreate(&models.UserRole{UserID: user.ID, RoleID: role.ID}).Error; err != nil {
				return err
			}
			u := user
			linkedUser = &u
		}
	}

	var departmentID *uuid.UUID
	var dept employeemodels.Department
	if err := db.Where("tenant_id = ? AND is_active = ?", tenant.ID, true).
		Order("name ASC").
		First(&dept).Error; err == nil {
		id := dept.ID
		departmentID = &id
	}

	hireDate := time.Now().UTC().Truncate(24 * time.Hour)

	var emp employeemodels.Employee
	err := db.Where("tenant_id = ? AND LOWER(TRIM(work_email)) = ?", tenant.ID, email).First(&emp).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}

	if errors.Is(err, gorm.ErrRecordNotFound) {
		emp = employeemodels.Employee{
			TenantID:         tenant.ID,
			FirstName:        first,
			LastName:         last,
			WorkEmail:        email,
			EmploymentStatus: employeemodels.EmploymentStatusActive,
			EmploymentType:   "Permanent",
			HireDate:         hireDate,
			JobTitle:         jobTitle,
			DepartmentID:     departmentID,
			Nationality:      "Zambia",
			IsActive:         true,
			AllowSelfService: true,
			CanUpdateContact: true,
			CanUpdatePhoto:   true,
		}
		if linkedUser != nil {
			uid := linkedUser.ID
			emp.UserID = &uid
		}
		if err := db.Create(&emp).Error; err != nil {
			return err
		}
		if hasDemoLogin {
			log.Printf("Demo employee + login ensured (%s · %s · tenant %q).\n", fullName, email, slug)
		} else {
			log.Printf("Demo employee created (%s · %s · tenant %q).\n", fullName, email, slug)
		}
		return nil
	}

	// Existing row: refresh core fields and attach user when password seed is used
	emp.FirstName = first
	emp.LastName = last
	emp.WorkEmail = email
	emp.JobTitle = jobTitle
	if departmentID != nil {
		emp.DepartmentID = departmentID
	}
	if linkedUser != nil {
		uid := linkedUser.ID
		emp.UserID = &uid
	}
	if err := db.Save(&emp).Error; err != nil {
		return err
	}
	if hasDemoLogin && linkedUser != nil {
		log.Printf("Demo employee updated + login ensured (%s · %s · tenant %q).\n", fullName, email, slug)
	} else {
		log.Printf("Demo employee updated (%s · %s · tenant %q).\n", fullName, email, slug)
	}
	return nil
}
