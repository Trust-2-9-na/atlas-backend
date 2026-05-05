package models

import (
	"time"

	"atlas-erp/libs/database"

	"github.com/google/uuid"
	"gorm.io/datatypes"
)

type TenantStatus string

const (
	TenantStatusActive    TenantStatus = "active"
	TenantStatusSuspended TenantStatus = "suspended"
)

type UserStatus string

const (
	UserStatusInvited  UserStatus = "invited"
	UserStatusActive   UserStatus = "active"
	UserStatusDisabled UserStatus = "disabled"
)

type Tenant struct {
	database.Base
	Name                 string       `gorm:"not null" json:"name"`
	LegalName            string       `json:"legal_name"`
	Slug                 string       `gorm:"uniqueIndex;not null" json:"slug"`
	CustomDomain         *string      `gorm:"uniqueIndex" json:"custom_domain,omitempty"`
	DomainVerified       bool         `gorm:"default:false" json:"domain_verified"`
	PACRANumber          string       `gorm:"index" json:"pacra_number"`
	RegistrationNumber   string       `gorm:"index" json:"registration_number"`
	TPIN                 string       `gorm:"index" json:"tpin"`
	IsRegisteredBusiness bool         `gorm:"default:false" json:"is_registered_business"`
	AddressLine1         string       `json:"address_line_1"`
	AddressLine2         string       `json:"address_line_2"`
	City                 string       `json:"city"`
	Province             string       `json:"province"`
	Country              string       `gorm:"default:'Zambia'" json:"country"`
	PostalCode           string       `json:"postal_code"`
	ContactEmail         string       `json:"contact_email"`
	ContactPhone         string       `json:"contact_phone"`
	Website              string       `json:"website"`
	LogoURL              string       `json:"logo_url"`
	/** BrandSubtitle is a short line shown under the organization name in the sidebar and sign-in branding (optional). */
	BrandSubtitle        string       `gorm:"size:160" json:"brand_subtitle"`
	Status               TenantStatus `gorm:"type:varchar(32);default:'active'" json:"status"`
	SubscriptionPlan     string       `gorm:"size:64;default:'standard'" json:"subscription_plan"`
	SubscriptionStatus   string       `gorm:"size:32;default:'active'" json:"subscription_status"`
	SubscriptionRenewsAt *time.Time   `json:"subscription_renews_at,omitempty"`
	// AllowCustomRoles lets tenant administrators (or delegated users with tenant.roles.manage) define additional roles scoped to their organization.
	AllowCustomRoles bool `gorm:"default:false" json:"allow_custom_roles"`
}

type User struct {
	database.Base
	TenantID           *uuid.UUID `gorm:"type:uuid;index" json:"tenant_id,omitempty"`
	Email              string     `gorm:"uniqueIndex;not null" json:"email"`
	PasswordHash       string     `json:"-"`
	FullName           string     `gorm:"not null" json:"full_name"`
	Status             UserStatus `gorm:"type:varchar(32);default:'invited'" json:"status"`
	MustChangePassword bool       `gorm:"default:false" json:"must_change_password"`
}

type Session struct {
	database.Base
	UserID           uuid.UUID `gorm:"type:uuid;index;not null" json:"user_id"`
	RefreshTokenHash string    `gorm:"uniqueIndex" json:"-"`
	UserAgent        string    `json:"user_agent"`
	IPAddress        string    `json:"ip_address"`
	IsActive         bool      `gorm:"default:true" json:"is_active"`
	ExpiresAt        time.Time `gorm:"index;not null" json:"expires_at"`
	RefreshExpiresAt time.Time `gorm:"index" json:"refresh_expires_at"`
}

type Role struct {
	database.Base
	TenantID    *uuid.UUID     `gorm:"type:uuid;index" json:"tenant_id,omitempty"`
	Name        string         `gorm:"not null" json:"name"`
	Description string         `json:"description"`
	Permissions datatypes.JSON `gorm:"type:jsonb;default:'[]'" json:"permissions"`
}

type UserRole struct {
	database.Base
	UserID uuid.UUID `gorm:"type:uuid;index;not null" json:"user_id"`
	RoleID uuid.UUID `gorm:"type:uuid;index;not null" json:"role_id"`
}

type UserInvite struct {
	database.Base
	TenantID   uuid.UUID  `gorm:"type:uuid;index;not null" json:"tenant_id"`
	UserID     uuid.UUID  `gorm:"type:uuid;index;not null" json:"user_id"`
	Email      string     `gorm:"index;not null" json:"email"`
	TokenHash  string     `gorm:"uniqueIndex;not null" json:"-"`
	RoleName   string     `gorm:"not null" json:"role_name"`
	InvitedBy  *uuid.UUID `gorm:"type:uuid;index" json:"invited_by,omitempty"`
	AcceptedAt *time.Time `json:"accepted_at,omitempty"`
	ExpiresAt  time.Time  `gorm:"index;not null" json:"expires_at"`
}

type PasswordReset struct {
	database.Base
	UserID    uuid.UUID  `gorm:"type:uuid;index;not null" json:"user_id"`
	TokenHash string     `gorm:"uniqueIndex;not null" json:"-"`
	UsedAt    *time.Time `json:"used_at,omitempty"`
	ExpiresAt time.Time  `gorm:"index;not null" json:"expires_at"`
}

type Module struct {
	database.Base
	Key         string `gorm:"uniqueIndex;not null" json:"key"`
	Name        string `gorm:"not null" json:"name"`
	Description string `json:"description"`
}

type ModuleSubmodule struct {
	database.Base
	ModuleID    uuid.UUID `gorm:"type:uuid;index;not null" json:"module_id"`
	Key         string    `gorm:"index;not null" json:"key"`
	Name        string    `gorm:"not null" json:"name"`
	Description string    `json:"description"`
}

type TenantModule struct {
	database.Base
	TenantID  uuid.UUID  `gorm:"type:uuid;index;not null" json:"tenant_id"`
	ModuleID  uuid.UUID  `gorm:"type:uuid;index;not null" json:"module_id"`
	IsEnabled bool       `gorm:"default:true" json:"is_enabled"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
}

type TenantSubmodule struct {
	database.Base
	TenantID    uuid.UUID `gorm:"type:uuid;index;not null" json:"tenant_id"`
	ModuleID    uuid.UUID `gorm:"type:uuid;index;not null" json:"module_id"`
	SubmoduleID uuid.UUID `gorm:"type:uuid;index;not null" json:"submodule_id"`
	IsEnabled   bool      `gorm:"default:true" json:"is_enabled"`
}

type AuditLog struct {
	database.Base
	TenantID      *uuid.UUID `gorm:"type:uuid;index" json:"tenant_id,omitempty"`
	UserID        *uuid.UUID `gorm:"type:uuid;index" json:"user_id,omitempty"`
	ActorEmail    string     `json:"actor_email"`
	ActorRoleName string     `json:"actor_role_name"`
	ActorIP       string     `json:"actor_ip"`
	UserAgent     string     `json:"user_agent"`
	Action        string     `gorm:"not null" json:"action"`
	Resource      string     `json:"resource"`
	ResourceID    string     `json:"resource_id"`
	Metadata      string     `gorm:"type:jsonb" json:"metadata"`
}

type Notification struct {
	database.Base
	TenantID uuid.UUID  `gorm:"type:uuid;index;not null" json:"tenant_id"`
	UserID   uuid.UUID  `gorm:"type:uuid;index;not null" json:"user_id"`
	Type     string     `gorm:"index" json:"type"`
	Title    string     `gorm:"not null" json:"title"`
	Body     string     `json:"body"`
	ReadAt   *time.Time `json:"read_at,omitempty"`
}
