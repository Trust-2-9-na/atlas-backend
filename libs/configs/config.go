package configs

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Port                          string
	DatabaseURL                   string
	JWTSecret                     string
	FrontendOrigin                string
	DBMaxIdleConns                int
	DBMaxOpenConns                int
	DBConnMaxLifetime             time.Duration
	DBConnMaxIdleTime             time.Duration
	DBSlowQueryThreshold          time.Duration
	SMTPHost                      string
	SMTPPort                      string
	SMTPUsername                  string
	SMTPPassword                  string
	SMTPFromEmail                 string
	SMTPFromName                  string
	AppBaseURL                    string
	TenantLogoUploadDir           string
	AttendanceSelfieUploadDir     string
	EmployeeProfilePhotoUploadDir string
	AssetPhotoUploadDir           string
	AssetMaintenanceEvidenceUploadDir string
	AccessTokenTTL                time.Duration
	RefreshTokenTTL               time.Duration
	PasswordResetTTL              time.Duration
	AuthUseCookies                bool
	CookieSecure                  bool
	CookieDomain                  string
}

func Load() Config {
	dbURL := getEnv("DATABASE_URL", "")
	if dbURL == "" {
		dbURL = postgresURLFromParts()
	}

	return Config{
		Port:                          getEnv("PORT", "8080"),
		DatabaseURL:                   dbURL,
		JWTSecret:                     getEnv("JWT_SECRET", "dev-insecure-change-me-now"),
		FrontendOrigin:                getEnv("FRONTEND_ORIGIN", "http://localhost:5173"),
		DBMaxIdleConns:                getEnvAsInt("DB_MAX_IDLE_CONNS", 10),
		DBMaxOpenConns:                getEnvAsInt("DB_MAX_OPEN_CONNS", 50),
		DBConnMaxLifetime:             time.Duration(getEnvAsInt("DB_CONN_MAX_LIFETIME_MINUTES", 60)) * time.Minute,
		DBConnMaxIdleTime:             time.Duration(getEnvAsInt("DB_CONN_MAX_IDLE_TIME_MINUTES", 15)) * time.Minute,
		DBSlowQueryThreshold:          time.Duration(getEnvAsInt("DB_SLOW_QUERY_THRESHOLD_MS", 200)) * time.Millisecond,
		SMTPHost:                      normalizeSMTPHost(getEnv("SMTP_HOST", "")),
		SMTPPort:                      normalizeSMTPPort(getEnv("SMTP_PORT", "587")),
		SMTPUsername:                  trimSMTPValue(getEnv("SMTP_USERNAME", "")),
		SMTPPassword:                  trimSMTPValue(getEnv("SMTP_PASSWORD", "")),
		SMTPFromEmail:                 trimSMTPValue(getEnv("SMTP_FROM_EMAIL", "no-reply@atlaserp.local")),
		SMTPFromName:                  trimSMTPValue(getEnv("SMTP_FROM_NAME", "Atlas ERP")),
		AppBaseURL:                    getEnv("APP_BASE_URL", "http://localhost:5173"),
		TenantLogoUploadDir:           getEnv("TENANT_LOGO_UPLOAD_DIR", "uploads/tenant-logos"),
		AttendanceSelfieUploadDir:     getEnv("ATTENDANCE_SELFIE_UPLOAD_DIR", "uploads/hr-attendance-selfies"),
		EmployeeProfilePhotoUploadDir: getEnv("EMPLOYEE_PROFILE_PHOTO_UPLOAD_DIR", "uploads/hr-employee-profile-photos"),
		AssetPhotoUploadDir:           getEnv("ASSET_PHOTO_UPLOAD_DIR", "uploads/hr-asset-inventory/photos"),
		AssetMaintenanceEvidenceUploadDir: getEnv("ASSET_MAINTENANCE_EVIDENCE_UPLOAD_DIR", "uploads/hr-asset-inventory/maintenance-evidence"),
		AccessTokenTTL:                time.Duration(getEnvAsInt("ACCESS_TOKEN_TTL_MINUTES", 15)) * time.Minute,
		RefreshTokenTTL:               time.Duration(getEnvAsInt("REFRESH_TOKEN_TTL_DAYS", 7)) * 24 * time.Hour,
		PasswordResetTTL:              time.Duration(getEnvAsInt("PASSWORD_RESET_TTL_MINUTES", 30)) * time.Minute,
		AuthUseCookies:                getEnvAsBool("AUTH_USE_HTTP_ONLY_COOKIES", false),
		CookieSecure:                  getEnvAsBool("COOKIE_SECURE", false),
		CookieDomain:                  getEnv("COOKIE_DOMAIN", ""),
	}
}

// postgresURLFromParts builds a postgres DSN from DB_HOST, DB_PORT, DB_USERNAME, DB_PASSWORD, DB_DATABASE
// when DATABASE_URL is not set (matches typical .env layout in this project).
func postgresURLFromParts() string {
	host := strings.TrimSpace(os.Getenv("DB_HOST"))
	port := getEnv("DB_PORT", "5432")
	user := strings.TrimSpace(os.Getenv("DB_USERNAME"))
	pass := os.Getenv("DB_PASSWORD")
	db := strings.TrimSpace(os.Getenv("DB_DATABASE"))
	if host == "" || user == "" || db == "" {
		return ""
	}

	u := &url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(user, pass),
		Host:   fmt.Sprintf("%s:%s", host, port),
		Path:   "/" + db,
	}
	q := url.Values{}
	q.Set("sslmode", getEnv("DB_SSLMODE", "disable"))
	schema := strings.TrimSpace(os.Getenv("DB_SCHEMA"))
	if schema != "" && schema != "public" {
		q.Set("options", fmt.Sprintf("-csearch_path=%s", schema))
	}
	u.RawQuery = q.Encode()
	return u.String()
}

func getEnv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func getEnvAsInt(key string, fallback int) int {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}

	parsed, err := strconv.Atoi(value)
	if err != nil || parsed < 0 {
		return fallback
	}

	return parsed
}

func getEnvAsBool(key string, fallback bool) bool {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}

	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return fallback
	}

	return parsed
}

var utf8BOM = "\ufeff"

func trimSMTPValue(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, utf8BOM)
	s = strings.Trim(s, `"'`)
	return strings.TrimSpace(s)
}

func normalizeSMTPHost(raw string) string {
	h := trimSMTPValue(raw)
	for _, prefix := range []string{"smtp://", "SMTP://", "smtps://", "SMTPS://"} {
		h = strings.TrimPrefix(h, prefix)
	}
	h = strings.TrimSpace(strings.TrimRight(h, "/"))
	return h
}

func normalizeSMTPPort(raw string) string {
	return trimSMTPValue(raw)
}
