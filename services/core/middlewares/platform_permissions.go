package middlewares

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"atlas-erp/services/core/models"
	"atlas-erp/services/core/utils"
)

// RequirePlatformPermission ensures the authenticated user holds ALL listed permission keys
// across their platform-scoped roles (roles.tenant_id IS NULL). A role whose permissions JSON
// is exactly ["*"] grants every key. The reserved platform role system_admin is always treated
// as having full access so legacy rows still work if permissions JSON was never seeded.
//
// Intended chain: AuthMiddleware → SystemAdminMiddleware → RequirePlatformPermission.
func RequirePlatformPermission(db *gorm.DB, requiredKeys ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if len(requiredKeys) == 0 {
				next.ServeHTTP(w, r)
				return
			}
			uidStr := GetUserUUID(r)
			uid, err := uuid.Parse(uidStr)
			if err != nil {
				utils.Unauthorized(w, "invalid user context")
				return
			}
			ok, err := platformUserHasAllPermissions(db, uid, requiredKeys)
			if err != nil {
				utils.InternalError(w, "permission check failed")
				return
			}
			if !ok {
				utils.Forbidden(w, "missing required platform permission")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func platformUserHasAllPermissions(db *gorm.DB, userID uuid.UUID, required []string) (bool, error) {
	var roles []models.Role
	err := db.Joins("JOIN user_roles ON user_roles.role_id = roles.id").
		Where("user_roles.user_id = ? AND roles.tenant_id IS NULL", userID).
		Find(&roles).Error
	if err != nil {
		return false, err
	}

	granted := make(map[string]struct{})
	for _, role := range roles {
		if strings.EqualFold(strings.TrimSpace(role.Name), "system_admin") {
			return true, nil
		}
		var keys []string
		if len(role.Permissions) > 0 {
			if err := json.Unmarshal(role.Permissions, &keys); err != nil {
				continue
			}
		}
		if len(keys) == 1 && strings.TrimSpace(keys[0]) == "*" {
			return true, nil
		}
		for _, k := range keys {
			k = strings.TrimSpace(k)
			if k != "" {
				granted[k] = struct{}{}
			}
		}
	}

	for _, req := range required {
		req = strings.TrimSpace(req)
		if req == "" {
			continue
		}
		if _, ok := granted[req]; !ok {
			return false, nil
		}
	}
	return true, nil
}
