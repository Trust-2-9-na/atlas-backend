package middlewares

import (
	"context"
	"net/http"
	"strings"
	"time"

	"atlas-erp/libs/auth"
	"atlas-erp/libs/configs"
	"atlas-erp/libs/database"
	"atlas-erp/services/core/models"
	"atlas-erp/services/core/utils"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
	"gorm.io/gorm"
)

type contextKey string

const (
	UserClaimsContextKey  contextKey = "userClaims"
	UserUUIDContextKey    contextKey = "userUUID"
	SessionUUIDContextKey contextKey = "sessionUUID"
	TenantContextKey      contextKey = "tenant"
	TenantIDContextKey    contextKey = "tenantID"
	TenantDBContextKey    contextKey = "tenantDB"
	BaseDBContextKey      contextKey = "baseDB"
)

func AuthMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		claims, err := claimsFromRequest(r)
		if err != nil {
			utils.Unauthorized(w, err.Error())
			return
		}

		if err := validateSession(claims); err != nil {
			utils.Unauthorized(w, err.Error())
			return
		}

		next.ServeHTTP(w, r.WithContext(contextWithClaims(r.Context(), claims)))
	})
}

func OptionalAuthMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "" && !hasAccessTokenCookie(r) {
			next.ServeHTTP(w, r)
			return
		}

		claims, err := claimsFromRequest(r)
		if err != nil {
			utils.Unauthorized(w, err.Error())
			return
		}
		if err := validateSession(claims); err != nil {
			utils.Unauthorized(w, err.Error())
			return
		}

		next.ServeHTTP(w, r.WithContext(contextWithClaims(r.Context(), claims)))
	})
}

func SystemAdminMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		claims := GetUserClaims(r)
		if claims == nil || !claims.IsSystemAdmin() {
			utils.Forbidden(w, "system admin access required")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func TenantAdminMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		claims := GetUserClaims(r)
		if claims == nil || !claims.IsTenantAdmin() {
			utils.Forbidden(w, "tenant admin access required")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// TenantTokenMiddleware ensures users only access the tenant encoded in their JWT.
// Platform administrators (system_admin) must use /api/system/* only — they are blocked here so they cannot
// read operational tenant data (HR, finance, inventory, etc.). Tenant lifecycle actions belong on system routes
// (e.g. create tenant, invite tenant admin).
func TenantTokenMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tenant := GetTenant(r)
		claims := GetUserClaims(r)
		if tenant == nil || claims == nil {
			next.ServeHTTP(w, r)
			return
		}
		if claims.IsSystemAdmin() {
			utils.Forbidden(w, "platform administrators cannot access tenant application data; use /api/system endpoints")
			return
		}
		if claims.TenantID == nil || *claims.TenantID != tenant.ID.String() {
			utils.Forbidden(w, "token tenant does not match request tenant")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func RequireModule(db *gorm.DB, moduleKey string) mux.MiddlewareFunc {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			tenant := GetTenant(r)
			if tenant == nil {
				utils.BadRequest(w, "tenant context missing", nil)
				return
			}

			var count int64
			db.Table("tenant_modules").
				Joins("JOIN modules ON modules.id = tenant_modules.module_id").
				Where("tenant_modules.tenant_id = ? AND modules.key = ? AND tenant_modules.is_enabled = ?", tenant.ID, moduleKey, true).
				Count(&count)

			if count == 0 {
				utils.Forbidden(w, "module is not enabled for this tenant")
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

func SystemDBMiddleware(db *gorm.DB) mux.MiddlewareFunc {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := context.WithValue(r.Context(), BaseDBContextKey, db)
			ctx = context.WithValue(ctx, TenantDBContextKey, db)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func NewTenantMiddleware(db *gorm.DB) mux.MiddlewareFunc {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var tenant models.Tenant
			host := r.Host
			if idx := strings.Index(host, ":"); idx != -1 {
				host = host[:idx]
			}

			err := gorm.ErrRecordNotFound
			if host != "" && host != "localhost" && host != "127.0.0.1" {
				err = db.Where("custom_domain = ? AND domain_verified = ?", host, true).First(&tenant).Error
			}

			if err != nil {
				slug := mux.Vars(r)["slug"]
				if slug == "" {
					utils.BadRequest(w, "tenant identifier not found", nil)
					return
				}
				err = db.Where("slug = ?", slug).First(&tenant).Error
			}

			if err != nil {
				utils.NotFound(w, "tenant not found")
				return
			}

			if tenant.Status != models.TenantStatusActive {
				utils.Forbidden(w, "tenant is suspended")
				return
			}

			scopedDB := db.Where("tenant_id = ?", tenant.ID)
			ctx := context.WithValue(r.Context(), TenantContextKey, &tenant)
			ctx = context.WithValue(ctx, TenantIDContextKey, tenant.ID)
			ctx = context.WithValue(ctx, TenantDBContextKey, scopedDB)
			ctx = context.WithValue(ctx, BaseDBContextKey, db)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func GetUserClaims(r *http.Request) *auth.Claims {
	claims, ok := r.Context().Value(UserClaimsContextKey).(*auth.Claims)
	if !ok {
		return nil
	}
	return claims
}

func GetUserUUID(r *http.Request) string {
	userUUID, ok := r.Context().Value(UserUUIDContextKey).(string)
	if !ok {
		return ""
	}
	return userUUID
}

func GetSessionUUID(r *http.Request) string {
	sessionUUID, ok := r.Context().Value(SessionUUIDContextKey).(string)
	if !ok {
		return ""
	}
	return sessionUUID
}

func GetTenant(r *http.Request) *models.Tenant {
	tenant, ok := r.Context().Value(TenantContextKey).(*models.Tenant)
	if !ok {
		return nil
	}
	return tenant
}

func GetTenantID(r *http.Request) uuid.UUID {
	tenantID, ok := r.Context().Value(TenantIDContextKey).(uuid.UUID)
	if !ok {
		return uuid.Nil
	}
	return tenantID
}

func GetTenantDB(r *http.Request) *gorm.DB {
	db, ok := r.Context().Value(TenantDBContextKey).(*gorm.DB)
	if !ok {
		return nil
	}
	return db
}

func BaseDB(r *http.Request) *gorm.DB {
	db, ok := r.Context().Value(BaseDBContextKey).(*gorm.DB)
	if !ok {
		return nil
	}
	return db
}

func claimsFromRequest(r *http.Request) (*auth.Claims, error) {
	authHeader := r.Header.Get("Authorization")
	if authHeader == "" && configs.Load().AuthUseCookies {
		if cookie, err := r.Cookie("atlas_access_token"); err == nil {
			authHeader = "Bearer " + cookie.Value
		}
	}
	parts := strings.Split(authHeader, " ")
	if len(parts) != 2 || parts[0] != "Bearer" {
		return nil, auth.ErrInvalidToken
	}
	return auth.ValidateToken(parts[1])
}

func hasAccessTokenCookie(r *http.Request) bool {
	if !configs.Load().AuthUseCookies {
		return false
	}
	_, err := r.Cookie("atlas_access_token")
	return err == nil
}

func contextWithClaims(ctx context.Context, claims *auth.Claims) context.Context {
	ctx = context.WithValue(ctx, UserClaimsContextKey, claims)
	ctx = context.WithValue(ctx, UserUUIDContextKey, claims.UserUUID)
	ctx = context.WithValue(ctx, SessionUUIDContextKey, claims.SessionUUID)
	return ctx
}

func validateSession(claims *auth.Claims) error {
	db := database.New().DB()
	var session models.Session
	if err := db.Where("id = ? AND is_active = ?", claims.SessionUUID, true).First(&session).Error; err != nil {
		return auth.ErrInvalidToken
	}
	if time.Now().After(session.ExpiresAt) {
		return auth.ErrExpiredToken
	}
	if session.UserID.String() != claims.UserUUID {
		return auth.ErrInvalidToken
	}
	return nil
}
