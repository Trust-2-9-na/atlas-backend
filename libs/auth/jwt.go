package auth

import (
	"errors"
	"os"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

var (
	JWTSecret = []byte(getEnvOrDefault("JWT_SECRET", "dev-insecure-change-me-now"))

	ErrInvalidToken     = errors.New("invalid token")
	ErrExpiredToken     = errors.New("token has expired")
	ErrInvalidSignature = errors.New("invalid token signature")
)

type Claims struct {
	UserUUID           string   `json:"user_uuid"`
	SessionUUID        string   `json:"session_uuid"`
	TenantID           *string  `json:"tenant_id,omitempty"`
	Email              string   `json:"email"`
	FullName           string   `json:"full_name"`
	Roles              []string `json:"roles"`
	MustChangePassword bool     `json:"must_change_password"`
	EffectivePermissions *[]string `json:"effective_permissions,omitempty"`
	// Tenant entitlement snapshots. Nil pointers mean legacy tokens issued before these claims existed.
	EnabledModules            *[]string           `json:"enabled_modules,omitempty"`
	EnabledSubmodulesByModule *map[string][]string `json:"enabled_submodules,omitempty"`
	jwt.RegisteredClaims
}

func GenerateToken(userUUID, sessionUUID, email, fullName string, tenantID *uuid.UUID, roles []string, mustChangePassword bool, expiresIn time.Duration, enabledModules *[]string, enabledSubmodules *map[string][]string, effectivePermissions *[]string) (string, error) {
	var tenantIDStr *string
	if tenantID != nil {
		value := tenantID.String()
		tenantIDStr = &value
	}

	claims := Claims{
		UserUUID:                  userUUID,
		SessionUUID:               sessionUUID,
		TenantID:                  tenantIDStr,
		Email:                     email,
		FullName:                  fullName,
		Roles:                     roles,
		MustChangePassword:        mustChangePassword,
		EffectivePermissions:      effectivePermissions,
		EnabledModules:            enabledModules,
		EnabledSubmodulesByModule: enabledSubmodules,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(expiresIn)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			NotBefore: jwt.NewNumericDate(time.Now()),
			Issuer:    "atlas-erp",
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(JWTSecret)
}

func ValidateToken(tokenString string) (*Claims, error) {
	token, err := jwt.ParseWithClaims(tokenString, &Claims{}, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, ErrInvalidSignature
		}
		return JWTSecret, nil
	})

	if err != nil {
		if errors.Is(err, jwt.ErrTokenExpired) {
			return nil, ErrExpiredToken
		}
		return nil, ErrInvalidToken
	}

	if claims, ok := token.Claims.(*Claims); ok && token.Valid {
		return claims, nil
	}

	return nil, ErrInvalidToken
}

func (c *Claims) HasRole(role string) bool {
	for _, assigned := range c.Roles {
		if assigned == role {
			return true
		}
	}
	return false
}

func (c *Claims) IsSystemAdmin() bool {
	if c.TenantID != nil {
		return false
	}
	for _, r := range c.Roles {
		if strings.TrimSpace(r) != "" {
			return true
		}
	}
	return false
}

func (c *Claims) IsTenantAdmin() bool {
	return c.HasRole("tenant_admin")
}

func getEnvOrDefault(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
