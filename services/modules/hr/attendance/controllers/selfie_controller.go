package controllers

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/google/uuid"
	"github.com/gorilla/mux"

	"atlas-erp/libs/configs"
	corecontrollers "atlas-erp/services/core/controllers"
	"atlas-erp/services/core/middlewares"
	"atlas-erp/services/core/utils"
)

const attendanceSelfieMaxBytes = 1572864 // 1.5 MiB

var attendanceSelfieFilenamePattern = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\.(jpg|jpeg|png|webp)$`)

// UploadAttendanceSelfie stores a clock selfie image and returns a tenant-relative URL for use in clock payloads.
func (c Construct) UploadAttendanceSelfie(w http.ResponseWriter, r *http.Request) {
	tenantID := middlewares.GetTenantID(r)
	if tenantID == uuid.Nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "tenant context missing")
		return
	}
	slug := strings.TrimSpace(mux.Vars(r)["slug"])
	if slug == "" {
		if t := middlewares.GetTenant(r); t != nil {
			slug = strings.TrimSpace(t.Slug)
		}
	}
	if slug == "" {
		corecontrollers.WriteError(w, http.StatusBadRequest, "tenant slug missing")
		return
	}
	if err := r.ParseMultipartForm(attendanceSelfieMaxBytes + 256*1024); err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid multipart form")
		return
	}
	fh, hdr, err := r.FormFile("file")
	if err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "file field is required")
		return
	}
	defer fh.Close()

	if err := utils.ValidateResourceFile(hdr, "image"); err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	opts := utils.FileValidationOptions{
		AllowedExtensions: []string{".png", ".jpg", ".jpeg", ".gif", ".webp"},
		AllowedMimeTypes: []string{
			"image/png", "image/jpeg", "image/jpg", "image/gif", "image/webp",
		},
		MaxSizeBytes: attendanceSelfieMaxBytes,
	}
	if fields := utils.ValidateUploadedFile(hdr, opts); len(fields) > 0 {
		corecontrollers.WriteError(w, http.StatusBadRequest, fields[0].Message)
		return
	}

	ext := strings.ToLower(filepath.Ext(hdr.Filename))
	switch ext {
	case ".jpeg":
		ext = ".jpg"
	case ".jpg", ".png", ".gif", ".webp":
	default:
		corecontrollers.WriteError(w, http.StatusBadRequest, "unsupported image extension")
		return
	}

	cfg := configs.Load()
	root := filepath.Clean(cfg.AttendanceSelfieUploadDir)
	tenantDir := filepath.Join(root, tenantID.String())
	if err := os.MkdirAll(tenantDir, 0750); err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to prepare upload directory")
		return
	}

	destName := uuid.New().String() + ext
	destPath := filepath.Join(tenantDir, destName)
	destPath = filepath.Clean(destPath)
	if !strings.HasPrefix(destPath, filepath.Clean(tenantDir)) {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "invalid destination path")
		return
	}

	out, err := os.Create(destPath)
	if err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to save file")
		return
	}
	defer out.Close()
	if _, err := io.Copy(out, fh); err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to save file")
		return
	}

	rel := fmt.Sprintf("/tenant/%s/api/hr/attendance/selfies/%s", slug, destName)
	corecontrollers.WriteJSON(w, http.StatusCreated, map[string]string{"url": rel})
}

func (c Construct) ServeAttendanceSelfie(w http.ResponseWriter, r *http.Request) {
	tenantID := middlewares.GetTenantID(r)
	if tenantID == uuid.Nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "tenant context missing")
		return
	}
	name := filepath.Base(mux.Vars(r)["filename"])
	if name == "." || name == "/" || !attendanceSelfieFilenamePattern.MatchString(name) {
		http.NotFound(w, r)
		return
	}
	root := filepath.Clean(configs.Load().AttendanceSelfieUploadDir)
	tenantDir := filepath.Join(root, tenantID.String())
	tenantDir = filepath.Clean(tenantDir)
	full := filepath.Join(tenantDir, name)
	full = filepath.Clean(full)
	if !strings.HasPrefix(full, tenantDir) {
		http.NotFound(w, r)
		return
	}
	fi, err := os.Stat(full)
	if err != nil || fi.IsDir() {
		http.NotFound(w, r)
		return
	}
	switch strings.ToLower(filepath.Ext(name)) {
	case ".jpg", ".jpeg":
		w.Header().Set("Content-Type", "image/jpeg")
	case ".png":
		w.Header().Set("Content-Type", "image/png")
	case ".gif":
		w.Header().Set("Content-Type", "image/gif")
	case ".webp":
		w.Header().Set("Content-Type", "image/webp")
	default:
		w.Header().Set("Content-Type", "application/octet-stream")
	}
	http.ServeFile(w, r, full)
}
