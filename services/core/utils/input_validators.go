package utils

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

var emailPattern = regexp.MustCompile(`^[a-zA-Z0-9.!#$%&'*+/=?^_` + "`" + `{|}~-]+@[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?(?:\.[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?)*$`)

func DecodeJSON(r *http.Request, target any) error {
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	return decoder.Decode(target)
}

func NormalizeEmail(email string) string {
	return strings.TrimSpace(strings.ToLower(email))
}

func IsValidEmail(email string) bool {
	email = NormalizeEmail(email)
	return email != "" && len(email) <= 254 && emailPattern.MatchString(email)
}

func EmailValidator(email string) error {
	if !IsValidEmail(email) {
		return errors.New("invalid email format")
	}
	return nil
}

func RequiredString(field, value string) *FieldError {
	if strings.TrimSpace(value) == "" {
		return &FieldError{Field: field, Message: "is required"}
	}
	return nil
}

func MinLength(field, value string, min int) *FieldError {
	if len(strings.TrimSpace(value)) < min {
		return &FieldError{Field: field, Message: "must be at least " + strconv.Itoa(min) + " characters"}
	}
	return nil
}

func ValidatePassword(password string) []FieldError {
	var fields []FieldError
	if err := RequiredString("password", password); err != nil {
		fields = append(fields, *err)
		return fields
	}
	if len(password) < 8 {
		fields = append(fields, FieldError{Field: "password", Message: "must be at least 8 characters"})
	}
	if len(password) > 128 {
		fields = append(fields, FieldError{Field: "password", Message: "must not exceed 128 characters"})
	}

	var hasUpper, hasLower, hasNumber, hasSpecial bool
	for _, char := range password {
		switch {
		case unicode.IsUpper(char):
			hasUpper = true
		case unicode.IsLower(char):
			hasLower = true
		case unicode.IsNumber(char):
			hasNumber = true
		case unicode.IsPunct(char) || unicode.IsSymbol(char):
			hasSpecial = true
		}
	}

	if !hasUpper {
		fields = append(fields, FieldError{Field: "password", Message: "must contain at least one uppercase letter"})
	}
	if !hasLower {
		fields = append(fields, FieldError{Field: "password", Message: "must contain at least one lowercase letter"})
	}
	if !hasNumber {
		fields = append(fields, FieldError{Field: "password", Message: "must contain at least one number"})
	}
	if !hasSpecial {
		fields = append(fields, FieldError{Field: "password", Message: "must contain at least one special character"})
	}

	return fields
}

func PasswordValidator(password string) error {
	fields := ValidatePassword(password)
	if len(fields) == 0 {
		return nil
	}
	return errors.New(fields[0].Message)
}

func NameValidator(name, fieldName string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("%s is required", fieldName)
	}
	if len(name) < 2 {
		return fmt.Errorf("%s must be at least 2 characters", fieldName)
	}
	if len(name) > 100 {
		return fmt.Errorf("%s must not exceed 100 characters", fieldName)
	}
	return nil
}

func PhoneValidator(phone string) error {
	if strings.TrimSpace(phone) == "" {
		return nil
	}

	digitsOnly := regexp.MustCompile(`[^\d]`).ReplaceAllString(phone, "")
	if len(digitsOnly) < 7 {
		return errors.New("phone number must have at least 7 digits")
	}
	if len(digitsOnly) > 15 {
		return errors.New("phone number must not exceed 15 digits")
	}
	return nil
}

func UUIDValidator(value, fieldName string) error {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "" {
		return fmt.Errorf("%s is required", fieldName)
	}

	uuidPattern := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[1-5][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	if !uuidPattern.MatchString(value) {
		return fmt.Errorf("invalid %s format", fieldName)
	}
	return nil
}

func RequiredValidator(value, fieldName string) error {
	if strings.TrimSpace(value) == "" {
		return fmt.Errorf("%s is required", fieldName)
	}
	return nil
}

func LengthValidator(value, fieldName string, minLength, maxLength int) error {
	length := len(strings.TrimSpace(value))
	if length < minLength {
		return fmt.Errorf("%s must be at least %d characters", fieldName, minLength)
	}
	if maxLength > 0 && length > maxLength {
		return fmt.Errorf("%s must not exceed %d characters", fieldName, maxLength)
	}
	return nil
}

func RoleValidator(role string) error {
	validRoles := []string{
		"system_admin",
		"tenant_admin",
		"employee",
		"finance_manager",
		"hr_manager",
		"supervisor",
		"it",
		"department_head",
		"sales_manager",
		"inventory_manager",
		"project_manager",
		"viewer",
	}

	for _, validRole := range validRoles {
		if strings.EqualFold(role, validRole) {
			return nil
		}
	}

	return fmt.Errorf("invalid role. Valid roles are: %s", strings.Join(validRoles, ", "))
}

func ValidatePagination(page, limit int) error {
	if page < 1 {
		return errors.New("page must be greater than 0")
	}
	if limit < 1 {
		return errors.New("limit must be greater than 0")
	}
	if limit > 100 {
		return errors.New("limit cannot exceed 100")
	}
	return nil
}

func ValidateSortOrder(sortOrder string) error {
	if sortOrder == "" {
		return nil
	}

	sortOrder = strings.ToLower(sortOrder)
	if sortOrder != "asc" && sortOrder != "desc" {
		return errors.New("sort order must be 'asc' or 'desc'")
	}
	return nil
}

func SanitizeInput(input string) string {
	sanitized := strings.ReplaceAll(input, "<", "&lt;")
	sanitized = strings.ReplaceAll(sanitized, ">", "&gt;")
	sanitized = strings.ReplaceAll(sanitized, "\"", "&quot;")
	sanitized = strings.ReplaceAll(sanitized, "'", "&#39;")
	return strings.TrimSpace(sanitized)
}

func CollectFieldErrors(errors ...*FieldError) []FieldError {
	fields := make([]FieldError, 0, len(errors))
	for _, err := range errors {
		if err != nil {
			fields = append(fields, *err)
		}
	}
	return fields
}
