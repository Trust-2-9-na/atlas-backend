package utils

import (
	"errors"
	"mime/multipart"
	"path/filepath"
	"strings"
)

type FileValidationOptions struct {
	AllowedExtensions []string
	AllowedMimeTypes  []string
	MaxSizeBytes      int64
}

func ValidateUploadedFile(fileHeader *multipart.FileHeader, opts FileValidationOptions) []FieldError {
	var fields []FieldError
	if fileHeader == nil {
		return append(fields, FieldError{Field: "file", Message: "is required"})
	}

	if opts.MaxSizeBytes > 0 && fileHeader.Size > opts.MaxSizeBytes {
		fields = append(fields, FieldError{Field: "file", Message: "exceeds maximum allowed size"})
	}

	extension := strings.ToLower(filepath.Ext(fileHeader.Filename))
	if len(opts.AllowedExtensions) > 0 && !containsFold(opts.AllowedExtensions, extension) {
		fields = append(fields, FieldError{Field: "file", Message: "file extension is not allowed"})
	}

	contentType := fileHeader.Header.Get("Content-Type")
	if len(opts.AllowedMimeTypes) > 0 && !containsFold(opts.AllowedMimeTypes, contentType) {
		fields = append(fields, FieldError{Field: "file", Message: "file type is not allowed"})
	}

	return fields
}

func AllowedDocument(ext, mime string) bool {
	ext = strings.ToLower(ext)
	return ext == ".pdf" && mime == "application/pdf"
}

func AllowedVideo(ext, mime string) bool {
	ext = strings.ToLower(ext)
	return (ext == ".mp4" && mime == "video/mp4") ||
		(ext == ".mov" && mime == "video/quicktime") ||
		(ext == ".avi" && mime == "video/x-msvideo")
}

func AllowedImage(ext, mime string) bool {
	ext = strings.ToLower(ext)
	return (ext == ".png" && mime == "image/png") ||
		(ext == ".jpg" && (mime == "image/jpeg" || mime == "image/jpg")) ||
		(ext == ".jpeg" && (mime == "image/jpeg" || mime == "image/jpg")) ||
		(ext == ".gif" && mime == "image/gif") ||
		(ext == ".webp" && mime == "image/webp")
}

func AllowedAudio(ext, mime string) bool {
	ext = strings.ToLower(ext)
	return (ext == ".mp3" && (mime == "audio/mpeg" || mime == "audio/mp3")) ||
		(ext == ".wav" && (mime == "audio/wav" || mime == "audio/x-wav")) ||
		(ext == ".m4a" && (mime == "audio/mp4" || mime == "audio/x-m4a"))
}

func ValidateResourceFile(fileHeader *multipart.FileHeader, resourceType string) error {
	if fileHeader == nil {
		return errors.New("file is required")
	}

	ext := strings.ToLower(filepath.Ext(fileHeader.Filename))
	mimeType := fileHeader.Header.Get("Content-Type")

	switch strings.ToLower(resourceType) {
	case "document":
		if !AllowedDocument(ext, mimeType) {
			return errors.New("invalid document type. Allowed: PDF")
		}
	case "video":
		if !AllowedVideo(ext, mimeType) {
			return errors.New("invalid video type. Allowed: MP4, MOV, AVI")
		}
	case "image":
		if !AllowedImage(ext, mimeType) {
			return errors.New("invalid image type. Allowed: PNG, JPG, JPEG, GIF, WEBP")
		}
	case "audio":
		if !AllowedAudio(ext, mimeType) {
			return errors.New("invalid audio type. Allowed: MP3, WAV, M4A")
		}
	default:
		return errors.New("unsupported resource type for file upload")
	}

	return nil
}

func ValidateEvidenceFile(fileHeader *multipart.FileHeader) (string, error) {
	if fileHeader == nil {
		return "", errors.New("file is required")
	}

	ext := strings.ToLower(filepath.Ext(fileHeader.Filename))
	mimeType := fileHeader.Header.Get("Content-Type")

	switch {
	case AllowedImage(ext, mimeType):
		return "image", nil
	case AllowedAudio(ext, mimeType):
		return "audio", nil
	case AllowedDocument(ext, mimeType):
		return "document", nil
	case AllowedVideo(ext, mimeType):
		return "video", nil
	default:
		return "", errors.New("invalid file type. Allowed: images, audio, documents, and videos")
	}
}

func containsFold(values []string, needle string) bool {
	for _, value := range values {
		if strings.EqualFold(strings.TrimSpace(value), strings.TrimSpace(needle)) {
			return true
		}
	}
	return false
}
