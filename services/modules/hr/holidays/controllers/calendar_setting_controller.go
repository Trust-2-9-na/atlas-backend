package controllers

import (
	"encoding/json"
	"errors"
	"net/http"
	"sort"

	corecontrollers "atlas-erp/services/core/controllers"
	"atlas-erp/services/core/middlewares"
	holidaymodels "atlas-erp/services/modules/hr/holidays/models"

	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

func defaultWeekendDays() []int {
	return []int{0, 6} // Sunday, Saturday (time.Weekday)
}

func (c Construct) GetTenantCalendarSettings(w http.ResponseWriter, r *http.Request) {
	tenantID := middlewares.GetTenantID(r)
	if tenantID == uuid.Nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "tenant context missing")
		return
	}
	var row holidaymodels.TenantCalendarSetting
	err := c.DB.Where("tenant_id = ?", tenantID).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		corecontrollers.WriteJSON(w, http.StatusOK, map[string]any{
			"tenant_id":    tenantID,
			"weekend_days": defaultWeekendDays(),
		})
		return
	}
	if err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to load calendar settings")
		return
	}
	var days []int
	if len(row.WeekendDays) > 0 {
		_ = json.Unmarshal(row.WeekendDays, &days)
	}
	if len(days) == 0 {
		days = defaultWeekendDays()
	}
	corecontrollers.WriteJSON(w, http.StatusOK, map[string]any{
		"tenant_id":    tenantID,
		"weekend_days": days,
	})
}

type calendarSettingsRequest struct {
	WeekendDays []int `json:"weekend_days"`
}

func (c Construct) UpsertTenantCalendarSettings(w http.ResponseWriter, r *http.Request) {
	if !middlewares.TenantHRStaffFromClaims(middlewares.GetUserClaims(r)) {
		corecontrollers.WriteError(w, http.StatusForbidden, "HR or tenant administrator access required")
		return
	}
	tenantID := middlewares.GetTenantID(r)
	if tenantID == uuid.Nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "tenant context missing")
		return
	}
	var req calendarSettingsRequest
	if !corecontrollers.DecodeJSON(r, &req) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	validated, ok := normalizeWeekendDays(w, req.WeekendDays)
	if !ok {
		return
	}
	payload, err := json.Marshal(validated)
	if err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid weekend_days")
		return
	}

	var row holidaymodels.TenantCalendarSetting
	q := c.DB.Where("tenant_id = ?", tenantID).First(&row)
	if errors.Is(q.Error, gorm.ErrRecordNotFound) {
		row = holidaymodels.TenantCalendarSetting{
			TenantID:    tenantID,
			WeekendDays: datatypes.JSON(payload),
		}
		if err := c.DB.Create(&row).Error; err != nil {
			corecontrollers.WriteError(w, http.StatusBadRequest, "failed to save calendar settings: "+err.Error())
			return
		}
	} else if q.Error != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to load calendar settings")
		return
	} else {
		row.WeekendDays = datatypes.JSON(payload)
		if err := c.DB.Save(&row).Error; err != nil {
			corecontrollers.WriteError(w, http.StatusBadRequest, "failed to save calendar settings: "+err.Error())
			return
		}
	}

	corecontrollers.WriteJSON(w, http.StatusOK, map[string]any{
		"tenant_id":    tenantID,
		"weekend_days": validated,
	})
}

func normalizeWeekendDays(w http.ResponseWriter, raw []int) ([]int, bool) {
	if len(raw) > 7 {
		corecontrollers.WriteError(w, http.StatusBadRequest, "weekend_days: at most 7 entries")
		return nil, false
	}
	seen := map[int]struct{}{}
	for _, d := range raw {
		if d < 0 || d > 6 {
			corecontrollers.WriteError(w, http.StatusBadRequest, "weekend_days: each value must be 0–6 (Sunday=0 … Saturday=6)")
			return nil, false
		}
		seen[d] = struct{}{}
	}
	out := make([]int, 0, len(seen))
	for d := range seen {
		out = append(out, d)
	}
	sort.Ints(out)
	return out, true
}
