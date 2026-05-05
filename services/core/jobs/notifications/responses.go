package notifications

import (
	"net/http"
	"strconv"

	"atlas-erp/services/core/utils"
)

type paginatedResponse struct {
	Total int64 `json:"total"`
	Count int   `json:"count"`
	Rows  any   `json:"rows"`
}

func parsePagination(r *http.Request) (int, int) {
	limit := 10
	offset := 0

	if value := r.URL.Query().Get("limit"); value != "" {
		if parsed, err := strconv.Atoi(value); err == nil && parsed > 0 && parsed <= 100 {
			limit = parsed
		}
	}

	if value := r.URL.Query().Get("offset"); value != "" {
		if parsed, err := strconv.Atoi(value); err == nil && parsed >= 0 {
			offset = parsed
		}
	}

	return limit, offset
}

func writeList(w http.ResponseWriter, message string, rows any, total int64, count int) {
	utils.WriteSuccess(w, http.StatusOK, message, paginatedResponse{
		Total: total,
		Count: count,
		Rows:  rows,
	})
}
