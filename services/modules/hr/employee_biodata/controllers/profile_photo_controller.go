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

const employeeProfilePhotoMaxBytes = 1572864 // 1.5 MiB, matches attendance selfies

var employeeProfilePhotoFilenamePattern = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\.(jpg|jpeg|png|webp)$`)

// UploadMyProfilePhoto stores an employee portrait and sets profile_photo_url when CanUpdatePhoto.
func (c Construct) UploadMyProfilePhoto(w http.ResponseWriter, r *http.Request) {
	employee, ok := c.employeeFromCurrentUser(w, r)
	if !ok {
		return
	}
	if !employee.CanUpdatePhoto {
		corecontrollers.WriteError(w, http.StatusForbidden, "profile photo uploads are disabled for your profile")
		return
	}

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

	if err := r.ParseMultipartForm(employeeProfilePhotoMaxBytes + 256*1024); err != nil {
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
		MaxSizeBytes: employeeProfilePhotoMaxBytes,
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
	root := filepath.Clean(cfg.EmployeeProfilePhotoUploadDir)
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

	rel := fmt.Sprintf("/tenant/%s/api/hr/employee-biodata/profile-photos/%s", slug, destName)
	updates := map[string]any{"profile_photo_url": rel}
	if editorID, editorErr := uuid.Parse(middlewares.GetUserUUID(r)); editorErr == nil {
		updates["updated_by"] = editorID
	}
	if err := c.DB.Model(&employee).Updates(updates).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to update profile photo")
		return
	}
	if err := c.DB.First(&employee, "id = ?", employee.ID).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to reload employee profile")
		return
	}

	corecontrollers.WriteJSON(w, http.StatusCreated, map[string]any{
		"url":      rel,
		"employee": employee,
	})
}

// UploadEmployeeProfilePhoto uploads a portrait for any employee (HR staff route).
func (c Construct) UploadEmployeeProfilePhoto(w http.ResponseWriter, r *http.Request) {
	employee, ok := c.employeeFromRequest(w, r)
	if !ok {
		return
	}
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

	if err := r.ParseMultipartForm(employeeProfilePhotoMaxBytes + 256*1024); err != nil {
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
		MaxSizeBytes: employeeProfilePhotoMaxBytes,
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
	root := filepath.Clean(cfg.EmployeeProfilePhotoUploadDir)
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

	rel := fmt.Sprintf("/tenant/%s/api/hr/employee-biodata/profile-photos/%s", slug, destName)
	updates := map[string]any{"profile_photo_url": rel}
	if editorID, editorErr := uuid.Parse(middlewares.GetUserUUID(r)); editorErr == nil {
		updates["updated_by"] = editorID
	}
	if err := c.DB.Model(&employee).Updates(updates).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to update profile photo")
		return
	}
	if err := c.DB.First(&employee, "id = ?", employee.ID).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to reload employee profile")
		return
	}

	corecontrollers.WriteJSON(w, http.StatusCreated, map[string]any{
		"url":      rel,
		"employee": employee,
	})
}

// ServeEmployeeProfilePhoto streams a previously uploaded portrait (tenant scoped).
func (c Construct) ServeEmployeeProfilePhoto(w http.ResponseWriter, r *http.Request) {
	tenantID := middlewares.GetTenantID(r)
	if tenantID == uuid.Nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "tenant context missing")
		return
	}
	name := filepath.Base(mux.Vars(r)["filename"])
	if name == "." || name == "/" || !employeeProfilePhotoFilenamePattern.MatchString(name) {
		http.NotFound(w, r)
		return
	}
	root := filepath.Clean(configs.Load().EmployeeProfilePhotoUploadDir)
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
