package controllers

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"atlas-erp/libs/configs"
	corecontrollers "atlas-erp/services/core/controllers"
	"atlas-erp/services/core/middlewares"
	"atlas-erp/services/core/utils"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
)

const assetInventoryImageMaxBytes = 1572864 // 1.5 MiB, matches employee profile portraits

var assetInventoryImageFilenamePattern = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\.(jpg|jpeg|png|gif|webp)$`)

func tenantSlugFromRequestVars(r *http.Request) string {
	slug := strings.TrimSpace(mux.Vars(r)["slug"])
	if slug == "" {
		if t := middlewares.GetTenant(r); t != nil {
			slug = strings.TrimSpace(t.Slug)
		}
	}
	return slug
}

func saveValidatedTenantInventoryImage(w http.ResponseWriter, r *http.Request, rootDir string, relPathPrefix string) (rel string, ok bool) {
	tenantID := middlewares.GetTenantID(r)
	if tenantID == uuid.Nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "tenant context missing")
		return "", false
	}
	slug := tenantSlugFromRequestVars(r)
	if slug == "" {
		corecontrollers.WriteError(w, http.StatusBadRequest, "tenant slug missing")
		return "", false
	}

	if err := r.ParseMultipartForm(int64(assetInventoryImageMaxBytes) + int64(256*1024)); err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid multipart form")
		return "", false
	}
	fh, hdr, err := r.FormFile("file")
	if err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "file field is required")
		return "", false
	}
	defer fh.Close()

	if err := utils.ValidateResourceFile(hdr, "image"); err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, err.Error())
		return "", false
	}
	opts := utils.FileValidationOptions{
		AllowedExtensions: []string{".png", ".jpg", ".jpeg", ".gif", ".webp"},
		AllowedMimeTypes: []string{
			"image/png", "image/jpeg", "image/jpg", "image/gif", "image/webp",
		},
		MaxSizeBytes: assetInventoryImageMaxBytes,
	}
	if fields := utils.ValidateUploadedFile(hdr, opts); len(fields) > 0 {
		corecontrollers.WriteError(w, http.StatusBadRequest, fields[0].Message)
		return "", false
	}

	ext := strings.ToLower(filepath.Ext(hdr.Filename))
	switch ext {
	case ".jpeg":
		ext = ".jpg"
	case ".jpg", ".png", ".gif", ".webp":
	default:
		corecontrollers.WriteError(w, http.StatusBadRequest, "unsupported image extension")
		return "", false
	}

	root := filepath.Clean(rootDir)
	tenantDir := filepath.Join(root, tenantID.String())
	if err := os.MkdirAll(tenantDir, 0750); err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to prepare upload directory")
		return "", false
	}

	destName := uuid.New().String() + ext
	destPath := filepath.Join(tenantDir, destName)
	destPath = filepath.Clean(destPath)
	if !strings.HasPrefix(destPath, filepath.Clean(tenantDir)) {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "invalid destination path")
		return "", false
	}

	out, err := os.Create(destPath)
	if err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to save file")
		return "", false
	}
	defer out.Close()
	if _, err := io.Copy(out, fh); err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to save file")
		return "", false
	}

	rel = fmt.Sprintf("/tenant/%s/api/hr/%s%s", slug, relPathPrefix, destName)
	return rel, true
}

// UploadAssetPhoto accepts a catalog image before create/update; HR staff only.
func (c Construct) UploadAssetPhoto(w http.ResponseWriter, r *http.Request) {
	if !requireTenantHRStaff(w, r) {
		return
	}
	cfg := configs.Load()
	rel, ok := saveValidatedTenantInventoryImage(w, r, cfg.AssetPhotoUploadDir, "asset-inventory/asset-photos/")
	if !ok {
		return
	}
	corecontrollers.WriteJSON(w, http.StatusCreated, map[string]string{"photo_url": rel})
}

// ServeAssetPhoto streams a stored catalog image for authenticated tenant users.
func (c Construct) ServeAssetPhoto(w http.ResponseWriter, r *http.Request) {
	serveTenantInventoryStaticImage(w, r, configs.Load().AssetPhotoUploadDir)
}

// ServeMaintenanceEvidence streams optional maintenance ticket evidence photos.
func (c Construct) ServeMaintenanceEvidence(w http.ResponseWriter, r *http.Request) {
	serveTenantInventoryStaticImage(w, r, configs.Load().AssetMaintenanceEvidenceUploadDir)
}

func serveTenantInventoryStaticImage(w http.ResponseWriter, r *http.Request, rootConfigured string) {
	tenantID := middlewares.GetTenantID(r)
	if tenantID == uuid.Nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "tenant context missing")
		return
	}
	name := filepath.Base(mux.Vars(r)["filename"])
	if name == "." || name == "/" || !assetInventoryImageFilenamePattern.MatchString(name) {
		http.NotFound(w, r)
		return
	}
	root := filepath.Clean(rootConfigured)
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

func saveMaintenanceEvidenceFromRequest(w http.ResponseWriter, r *http.Request, slug string) (rel string, ok bool) {
	tenantID := middlewares.GetTenantID(r)
	if tenantID == uuid.Nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "tenant context missing")
		return "", false
	}
	if slug == "" {
		corecontrollers.WriteError(w, http.StatusBadRequest, "tenant slug missing")
		return "", false
	}
	fh, hdr, err := r.FormFile("evidence")
	if err != nil {
		return "", true
	}
	defer fh.Close()

	if err := utils.ValidateResourceFile(hdr, "image"); err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, err.Error())
		return "", false
	}
	opts := utils.FileValidationOptions{
		AllowedExtensions: []string{".png", ".jpg", ".jpeg", ".gif", ".webp"},
		AllowedMimeTypes: []string{
			"image/png", "image/jpeg", "image/jpg", "image/gif", "image/webp",
		},
		MaxSizeBytes: assetInventoryImageMaxBytes,
	}
	if fields := utils.ValidateUploadedFile(hdr, opts); len(fields) > 0 {
		corecontrollers.WriteError(w, http.StatusBadRequest, fields[0].Message)
		return "", false
	}

	ext := strings.ToLower(filepath.Ext(hdr.Filename))
	switch ext {
	case ".jpeg":
		ext = ".jpg"
	case ".jpg", ".png", ".gif", ".webp":
	default:
		corecontrollers.WriteError(w, http.StatusBadRequest, "unsupported image extension")
		return "", false
	}

	cfg := configs.Load()
	root := filepath.Clean(cfg.AssetMaintenanceEvidenceUploadDir)
	tenantDir := filepath.Join(root, tenantID.String())
	if err := os.MkdirAll(tenantDir, 0750); err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to prepare upload directory")
		return "", false
	}

	destName := uuid.New().String() + ext
	destPath := filepath.Join(tenantDir, destName)
	destPath = filepath.Clean(destPath)
	if !strings.HasPrefix(destPath, filepath.Clean(tenantDir)) {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "invalid destination path")
		return "", false
	}

	out, err := os.Create(destPath)
	if err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to save file")
		return "", false
	}
	defer out.Close()
	if _, err := io.Copy(out, fh); err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to save file")
		return "", false
	}

	return fmt.Sprintf("/tenant/%s/api/hr/asset-inventory/maintenance-evidence/%s", slug, destName), true
}
