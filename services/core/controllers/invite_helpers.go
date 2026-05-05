package controllers

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"atlas-erp/services/core/models"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

const inviteTTL = 7 * 24 * time.Hour

func normalizeEmail(email string) string {
	return strings.TrimSpace(strings.ToLower(email))
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func newInviteToken() (string, error) {
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return hex.EncodeToString(bytes), nil
}

func (c Construct) ensureRole(tenantID *uuid.UUID, roleName string) (models.Role, error) {
	return c.ensureRoleDB(c.DB, tenantID, roleName)
}

func (c Construct) ensureRoleDB(db *gorm.DB, tenantID *uuid.UUID, roleName string) (models.Role, error) {
	var role models.Role
	query := db.Where("name = ?", roleName)
	if tenantID == nil {
		query = query.Where("tenant_id IS NULL")
	} else {
		query = query.Where("tenant_id = ?", *tenantID)
	}

	err := query.First(&role).Error
	if err == nil {
		return role, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return role, err
	}

	if tenantID == nil {
		return models.Role{}, errors.New("platform role does not exist")
	}

	role = models.Role{
		TenantID: tenantID,
		Name:     roleName,
	}
	return role, db.Create(&role).Error
}

func (c Construct) assignRole(userID uuid.UUID, tenantID *uuid.UUID, roleName string) error {
	return c.assignRoleDB(c.DB, userID, tenantID, roleName)
}

func (c Construct) assignRoleDB(db *gorm.DB, userID uuid.UUID, tenantID *uuid.UUID, roleName string) error {
	role, err := c.ensureRoleDB(db, tenantID, roleName)
	if err != nil {
		return err
	}

	return db.Where("user_id = ? AND role_id = ?", userID, role.ID).
		FirstOrCreate(&models.UserRole{UserID: userID, RoleID: role.ID}).Error
}

func (c Construct) createUserInvite(tenantID uuid.UUID, email, fullName, roleName string, invitedBy *uuid.UUID) (models.UserInvite, string, error) {
	email = normalizeEmail(email)
	fullName = strings.TrimSpace(fullName)
	if fullName == "" {
		fullName = email
	}

	user := models.User{
		TenantID: &tenantID,
		Email:    email,
		FullName: fullName,
		Status:   models.UserStatusInvited,
	}

	err := c.DB.Where("email = ?", email).FirstOrCreate(&user, user).Error
	if err != nil {
		return models.UserInvite{}, "", err
	}

	if user.TenantID == nil || *user.TenantID != tenantID {
		return models.UserInvite{}, "", errors.New("email is already used by another tenant")
	}

	if user.Status == models.UserStatusActive {
		return models.UserInvite{}, "", errors.New("user is already active")
	}

	if err := c.assignRole(user.ID, &tenantID, roleName); err != nil {
		return models.UserInvite{}, "", err
	}

	token, err := newInviteToken()
	if err != nil {
		return models.UserInvite{}, "", err
	}

	c.DB.Model(&models.UserInvite{}).
		Where("user_id = ? AND accepted_at IS NULL", user.ID).
		Update("accepted_at", time.Now())

	invite := models.UserInvite{
		TenantID:  tenantID,
		UserID:    user.ID,
		Email:     email,
		TokenHash: hashToken(token),
		RoleName:  roleName,
		InvitedBy: invitedBy,
		ExpiresAt: time.Now().Add(inviteTTL),
	}

	return invite, token, c.DB.Create(&invite).Error
}

func (c Construct) CreateUserInvite(tenantID uuid.UUID, email, fullName, roleName string, invitedBy *uuid.UUID) (models.UserInvite, string, error) {
	return c.createUserInvite(tenantID, email, fullName, roleName, invitedBy)
}
