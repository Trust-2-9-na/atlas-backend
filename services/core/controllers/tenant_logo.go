package controllers

import (
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/google/uuid"
	"github.com/gorilla/mux"

	"atlas-erp/libs/configs"
	"atlas-erp/services/core/utils"
)

const tenantLogoMaxBytes = 2 << 20 // 2 MiB

var tenantLogoFilenamePattern = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\.(png|jpg|jpeg|gif|webp)$`)

// ServeTenantPublicLogo serves uploaded tenant logos (public, no auth).
func ServeTenantPublicLogo(w http.ResponseWriter, r *http.Request) {
	name := filepath.Base(mux.Vars(r)["filename"])
	if name == "." || name == "/" || !tenantLogoFilenamePattern.MatchString(name) {
		http.NotFound(w, r)
		return
	}
	dir := filepath.Clean(configs.Load().TenantLogoUploadDir)
	full := filepath.Join(dir, name)
	if !strings.HasPrefix(full, dir) {
		http.NotFound(w, r)
		return
	}
	fi, err := os.Stat(full)
	if err != nil || fi.IsDir() {
		http.NotFound(w, r)
		return
	}
	http.ServeFile(w, r, full)
}

func saveTenantLogoForTenant(tenantID uuid.UUID, fh *multipart.FileHeader) (publicPath string, err error) {
	if fh == nil {
		return "", nil
	}
	if err := utils.ValidateResourceFile(fh, "image"); err != nil {
		return "", err
	}
	opts := utils.FileValidationOptions{
		AllowedExtensions: []string{".png", ".jpg", ".jpeg", ".gif", ".webp"},
		AllowedMimeTypes: []string{
			"image/png", "image/jpeg", "image/jpg", "image/gif", "image/webp",
		},
		MaxSizeBytes: tenantLogoMaxBytes,
	}
	if fields := utils.ValidateUploadedFile(fh, opts); len(fields) > 0 {
		return "", errors.New(fields[0].Message)
	}

	ext := strings.ToLower(filepath.Ext(fh.Filename))
	switch ext {
	case ".jpeg":
		ext = ".jpg"
	case ".png", ".jpg", ".gif", ".webp":
	default:
		return "", errors.New("unsupported logo extension")
	}

	cfg := configs.Load()
	dir := filepath.Clean(cfg.TenantLogoUploadDir)
	if err := os.MkdirAll(dir, 0750); err != nil {
		return "", fmt.Errorf("create upload dir: %w", err)
	}

	destName := tenantID.String() + ext
	destPath := filepath.Join(dir, destName)

	src, err := fh.Open()
	if err != nil {
		return "", err
	}
	defer src.Close()

	dst, err := os.Create(destPath)
	if err != nil {
		return "", err
	}
	defer dst.Close()

	if _, err := io.Copy(dst, src); err != nil {
		return "", err
	}

	return "/api/public/tenant-logos/" + destName, nil
}
