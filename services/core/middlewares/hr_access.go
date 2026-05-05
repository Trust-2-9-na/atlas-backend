package middlewares

import (
	"net/http"

	"atlas-erp/libs/auth"
	"atlas-erp/services/core/utils"
)

// TenantHRStaffFromClaims grants full tenant HR console routes (traditional names or module-wide HR entitlement in JWT).
func TenantHRStaffFromClaims(claims *auth.Claims) bool {
	if claims == nil || claims.TenantID == nil {
		return false
	}
	for _, r := range claims.Roles {
		switch r {
		case "tenant_admin", "hr_manager", "supervisor", "it", "department_head":
			return true
		}
	}
	return claims.HasEffectivePermission("module:hr")
}

// RequireTenantHRStaff blocks plain employee JWTs from HR administration routes.
func RequireTenantHRStaff(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !TenantHRStaffFromClaims(GetUserClaims(r)) {
			utils.Forbidden(w, "HR or tenant administrator access required")
			return
		}
		next.ServeHTTP(w, r)
	})
}
