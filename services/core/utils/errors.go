package utils

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

type FieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

type ErrorResponse struct {
	Data       any          `json:"data,omitempty"`
	Message    string       `json:"message"`
	Status     string       `json:"status"`
	StatusCode int          `json:"status_code"`
	Error      string       `json:"error"`
	Code       string       `json:"code,omitempty"`
	Details    any          `json:"details,omitempty"`
	Fields     []FieldError `json:"fields,omitempty"`
	RequestID  string       `json:"request_id,omitempty"`
	Timestamp  time.Time    `json:"timestamp"`
}

type SuccessResponse struct {
	Data       any       `json:"data,omitempty"`
	Message    string    `json:"message"`
	Status     string    `json:"status"`
	StatusCode int       `json:"status_code"`
	Timestamp  time.Time `json:"timestamp"`
}

type APIError struct {
	StatusCode int
	Message    string
	Err        string
	Details    any
	RequestID  string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("API error %d: %s - %s", e.StatusCode, e.Message, e.Err)
}

func NewAPIError(statusCode int, message, err string, details any) *APIError {
	return &APIError{
		StatusCode: statusCode,
		Message:    message,
		Err:        err,
		Details:    details,
	}
}

func WriteJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func WriteSuccess(w http.ResponseWriter, status int, message string, data any) {
	if message == "" {
		message = http.StatusText(status)
	}

	WriteJSON(w, status, SuccessResponse{
		Data:       data,
		Message:    message,
		Status:     "success",
		StatusCode: status,
		Timestamp:  time.Now().UTC(),
	})
}

func WriteError(w http.ResponseWriter, status int, message string) {
	WriteDetailedError(w, status, message, "", nil, nil)
}

func WriteDetailedError(w http.ResponseWriter, status int, message, code string, details any, fields []FieldError) {
	if message == "" {
		message = http.StatusText(status)
	}
	if code == "" {
		code = statusCodeToCode(status)
	}

	WriteJSON(w, status, ErrorResponse{
		Data:       nil,
		Message:    message,
		Status:     http.StatusText(status),
		StatusCode: status,
		Error:      message,
		Code:       code,
		Details:    details,
		Fields:     fields,
		Timestamp:  time.Now().UTC(),
	})
}

func WriteAPIError(w http.ResponseWriter, apiErr *APIError) {
	if apiErr == nil {
		InternalError(w, "internal server error")
		return
	}

	WriteJSON(w, apiErr.StatusCode, ErrorResponse{
		Data:       nil,
		Message:    apiErr.Message,
		Status:     http.StatusText(apiErr.StatusCode),
		StatusCode: apiErr.StatusCode,
		Error:      apiErr.Err,
		Code:       statusCodeToCode(apiErr.StatusCode),
		Details:    apiErr.Details,
		RequestID:  apiErr.RequestID,
		Timestamp:  time.Now().UTC(),
	})
}

func BadRequest(w http.ResponseWriter, message string, fields []FieldError) {
	WriteDetailedError(w, http.StatusBadRequest, message, "bad_request", nil, fields)
}

func Unauthorized(w http.ResponseWriter, message string) {
	WriteDetailedError(w, http.StatusUnauthorized, message, "unauthorized", "", nil)
}

func Forbidden(w http.ResponseWriter, message string) {
	WriteDetailedError(w, http.StatusForbidden, message, "forbidden", "", nil)
}

func NotFound(w http.ResponseWriter, message string) {
	WriteDetailedError(w, http.StatusNotFound, message, "not_found", "", nil)
}

func MethodNotAllowed(w http.ResponseWriter) {
	WriteDetailedError(w, http.StatusMethodNotAllowed, "method not allowed", "method_not_allowed", nil, nil)
}

func Conflict(w http.ResponseWriter, message string, details any) {
	WriteDetailedError(w, http.StatusConflict, message, "conflict", details, nil)
}

func UnprocessableEntity(w http.ResponseWriter, message string, details any) {
	WriteDetailedError(w, http.StatusUnprocessableEntity, message, "unprocessable_entity", details, nil)
}

func TooManyRequests(w http.ResponseWriter, message string, details any) {
	WriteDetailedError(w, http.StatusTooManyRequests, message, "too_many_requests", details, nil)
}

func InternalError(w http.ResponseWriter, message string) {
	WriteDetailedError(w, http.StatusInternalServerError, message, "internal_error", "", nil)
}

func ServiceUnavailable(w http.ResponseWriter, message string) {
	WriteDetailedError(w, http.StatusServiceUnavailable, message, "service_unavailable", nil, nil)
}

func statusCodeToCode(status int) string {
	switch status {
	case http.StatusBadRequest:
		return "bad_request"
	case http.StatusUnauthorized:
		return "unauthorized"
	case http.StatusForbidden:
		return "forbidden"
	case http.StatusNotFound:
		return "not_found"
	case http.StatusMethodNotAllowed:
		return "method_not_allowed"
	case http.StatusConflict:
		return "conflict"
	case http.StatusUnprocessableEntity:
		return "unprocessable_entity"
	case http.StatusTooManyRequests:
		return "too_many_requests"
	case http.StatusInternalServerError:
		return "internal_error"
	case http.StatusServiceUnavailable:
		return "service_unavailable"
	default:
		return "http_error"
	}
}
