package middlewares

import (
	"net/http"

	"atlas-erp/services/core/utils"
)

// TenantOrgRolesAccess allows tenant administrators, or delegated users with tenant.roles.manage when custom roles are enabled.
func TenantOrgRolesAccess(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		claims := GetUserClaims(r)
		t := GetTenant(r)
		if claims == nil || claims.TenantID == nil || t == nil {
			utils.Unauthorized(w, "authentication required")
			return
		}
		if claims.IsTenantAdmin() {
			next.ServeHTTP(w, r)
			return
		}
		if t.AllowCustomRoles && claims.HasEffectivePermission("tenant.roles.manage") {
			next.ServeHTTP(w, r)
			return
		}
		utils.Forbidden(w, "tenant administrator or delegated role manager access required")
	})
}
