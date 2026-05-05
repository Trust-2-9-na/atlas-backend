package logs

import (
	"encoding/csv"
	"net/http"
	"strconv"
	"strings"
	"time"

	"atlas-erp/services/core/middlewares"
	"atlas-erp/services/core/models"
	"atlas-erp/services/core/utils"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
	"gorm.io/gorm"
)

type Controller struct {
	DB *gorm.DB
}

type createAuditLogRequest struct {
	UserID        *uuid.UUID `json:"user_id"`
	ActorEmail    string     `json:"actor_email"`
	ActorRoleName string     `json:"actor_role_name"`
	ActorIP       string     `json:"actor_ip"`
	UserAgent     string     `json:"user_agent"`
	Action        string     `json:"action"`
	Resource      string     `json:"resource"`
	ResourceID    string     `json:"resource_id"`
	Metadata      string     `json:"metadata"`
}

func NewController(db *gorm.DB) *Controller {
	return &Controller{DB: db}
}

func (c *Controller) GetAuditLogs(w http.ResponseWriter, r *http.Request) {
	limit, offset := parsePagination(r)
	query := c.filteredAuditQuery(r)

	var total int64
	if err := query.Count(&total).Error; err != nil {
		utils.InternalError(w, "failed to count audit logs")
		return
	}

	var logs []models.AuditLog
	if err := query.Order("created_at DESC").Limit(limit).Offset(offset).Find(&logs).Error; err != nil {
		utils.InternalError(w, "failed to retrieve audit logs")
		return
	}

	writeList(w, "audit logs retrieved", logs, total, len(logs))
}

func (c *Controller) ExportAuditLogsCSV(w http.ResponseWriter, r *http.Request) {
	if strings.TrimSpace(strings.ToLower(r.URL.Query().Get("format"))) != "csv" {
		utils.BadRequest(w, "query parameter format=csv is required", nil)
		return
	}
	limit := 10000
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 50000 {
			limit = n
		}
	}
	var rows []models.AuditLog
	if err := c.filteredAuditQuery(r).Order("created_at DESC").Limit(limit).Find(&rows).Error; err != nil {
		utils.InternalError(w, "failed to export audit logs")
		return
	}
	w.Header().Set("Content-Type", "text/csv")
	w.Header().Set("Content-Disposition", `attachment; filename="audit_logs.csv"`)
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"id", "created_at", "tenant_id", "user_id", "actor_email", "action", "resource", "resource_id", "actor_ip", "user_agent", "metadata"})
	for _, row := range rows {
		tid := ""
		if row.TenantID != nil {
			tid = row.TenantID.String()
		}
		uid := ""
		if row.UserID != nil {
			uid = row.UserID.String()
		}
		_ = cw.Write([]string{
			row.ID.String(),
			row.CreatedAt.UTC().Format(time.RFC3339),
			tid,
			uid,
			row.ActorEmail,
			row.Action,
			row.Resource,
			row.ResourceID,
			row.ActorIP,
			row.UserAgent,
			row.Metadata,
		})
	}
	cw.Flush()
}

func (c *Controller) GetAuditLog(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(mux.Vars(r)["id"])
	if err != nil {
		utils.BadRequest(w, "invalid audit log id", nil)
		return
	}

	query := c.DB.Model(&models.AuditLog{}).Where("id = ?", id)
	if tenantID := middlewares.GetTenantID(r); tenantID != uuid.Nil {
		query = query.Where("tenant_id = ?", tenantID)
	}

	var logRow models.AuditLog
	if err := query.First(&logRow).Error; err != nil {
		utils.NotFound(w, "audit log not found")
		return
	}

	utils.WriteSuccess(w, http.StatusOK, "audit log retrieved", logRow)
}

func (c *Controller) CreateAuditLog(w http.ResponseWriter, r *http.Request) {
	tenantID := middlewares.GetTenantID(r)
	var req createAuditLogRequest
	if err := utils.DecodeJSON(r, &req); err != nil {
		utils.BadRequest(w, "invalid request body", nil)
		return
	}
	if req.Action == "" || req.Resource == "" {
		utils.BadRequest(w, "action and resource are required", nil)
		return
	}

	userID := req.UserID
	if userID == nil {
		if parsed, err := uuid.Parse(middlewares.GetUserUUID(r)); err == nil {
			userID = &parsed
		}
	}

	var tenantIDPtr *uuid.UUID
	if tenantID != uuid.Nil {
		tenantIDPtr = &tenantID
	}

	logRow := models.AuditLog{
		TenantID:      tenantIDPtr,
		UserID:        userID,
		ActorEmail:    req.ActorEmail,
		ActorRoleName: req.ActorRoleName,
		ActorIP:       firstNonEmpty(req.ActorIP, clientIP(r)),
		UserAgent:     firstNonEmpty(req.UserAgent, r.UserAgent()),
		Action:        req.Action,
		Resource:      req.Resource,
		ResourceID:    req.ResourceID,
		Metadata:      req.Metadata,
	}

	if err := c.DB.Create(&logRow).Error; err != nil {
		utils.InternalError(w, "failed to create audit log")
		return
	}

	utils.WriteSuccess(w, http.StatusCreated, "audit log created", logRow)
}

func (c *Controller) filteredAuditQuery(r *http.Request) *gorm.DB {
	query := c.DB.Model(&models.AuditLog{})

	if tenantID := middlewares.GetTenantID(r); tenantID != uuid.Nil {
		query = query.Where("tenant_id = ?", tenantID)
	} else if value := r.URL.Query().Get("tenant_id"); value != "" {
		query = query.Where("tenant_id = ?", value)
	}

	if value := r.URL.Query().Get("actor_id"); value != "" {
		query = query.Where("user_id = ?", value)
	}
	if value := r.URL.Query().Get("actor_email"); value != "" {
		query = query.Where("actor_email ILIKE ?", "%"+value+"%")
	}
	if value := r.URL.Query().Get("resource"); value != "" {
		query = query.Where("resource = ?", value)
	}
	if value := r.URL.Query().Get("resource_id"); value != "" {
		query = query.Where("resource_id = ?", value)
	}
	if value := r.URL.Query().Get("action"); value != "" {
		query = query.Where("action = ?", value)
	}
	if value := r.URL.Query().Get("from_date"); value != "" {
		if parsed, err := time.Parse("2006-01-02", value); err == nil {
			query = query.Where("created_at >= ?", parsed)
		}
	}
	if value := r.URL.Query().Get("to_date"); value != "" {
		if parsed, err := time.Parse("2006-01-02", value); err == nil {
			query = query.Where("created_at < ?", parsed.Add(24*time.Hour))
		}
	}

	return query
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

func clientIP(r *http.Request) string {
	if value := r.Header.Get("X-Forwarded-For"); value != "" {
		return value
	}
	if value := r.Header.Get("X-Real-IP"); value != "" {
		return value
	}
	return r.RemoteAddr
}
