package controllers

import (
	"net/http"
	"strings"
	"time"

	corecontrollers "atlas-erp/services/core/controllers"
	"atlas-erp/services/core/middlewares"
	holidaymodels "atlas-erp/services/modules/hr/holidays/models"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
)

type companyHolidayRequest struct {
	Name        string `json:"name"`
	HolidayDate string `json:"holiday_date"` // YYYY-MM-DD
	HolidayType string `json:"holiday_type"`
	Description string `json:"description"`
	IsHalfDay   bool   `json:"is_half_day"`
}

const holidayDateLayout = "2006-01-02"

func parseHolidayDate(raw string) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, errInvalidHolidayDate{}
	}
	return time.Parse(holidayDateLayout, raw)
}

type errInvalidHolidayDate struct{}

func (errInvalidHolidayDate) Error() string { return "invalid holiday_date (use YYYY-MM-DD)" }

// ListCompanyHolidays lists holidays for the current tenant (any authenticated tenant user).
// Query: year=YYYY, from=YYYY-MM-DD, to=YYYY-MM-DD for optional filters (default all future + past ordered by date).
func (c Construct) ListCompanyHolidays(w http.ResponseWriter, r *http.Request) {
	tenantID := middlewares.GetTenantID(r)
	if tenantID == uuid.Nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "tenant context missing")
		return
	}
	q := c.DB.Where("tenant_id = ?", tenantID)

	if year := strings.TrimSpace(r.URL.Query().Get("year")); year != "" {
		q = q.Where("holiday_date >= ? AND holiday_date <= ?", year+"-01-01", year+"-12-31")
	} else {
		if from := strings.TrimSpace(r.URL.Query().Get("from")); from != "" {
			if t, err := time.Parse(holidayDateLayout, from); err == nil {
				q = q.Where("holiday_date >= ?", t.Format(holidayDateLayout))
			}
		}
		if to := strings.TrimSpace(r.URL.Query().Get("to")); to != "" {
			if t, err := time.Parse(holidayDateLayout, to); err == nil {
				q = q.Where("holiday_date <= ?", t.Format(holidayDateLayout))
			}
		}
	}

	if search := strings.TrimSpace(strings.ToLower(r.URL.Query().Get("search"))); search != "" {
		like := "%" + search + "%"
		q = q.Where("LOWER(name) LIKE ? OR LOWER(description) LIKE ? OR LOWER(holiday_type) LIKE ?", like, like, like)
	}

	var rows []holidaymodels.CompanyHoliday
	if err := q.Order("holiday_date ASC, name ASC").Find(&rows).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to list holidays")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, rows)
}

func (c Construct) CreateCompanyHoliday(w http.ResponseWriter, r *http.Request) {
	if !middlewares.TenantHRStaffFromClaims(middlewares.GetUserClaims(r)) {
		corecontrollers.WriteError(w, http.StatusForbidden, "HR or tenant administrator access required")
		return
	}
	tenantID := middlewares.GetTenantID(r)
	if tenantID == uuid.Nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "tenant context missing")
		return
	}
	row, ok := c.companyHolidayFromBody(w, r)
	if !ok {
		return
	}
	row.TenantID = tenantID
	if err := c.DB.Create(&row).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "failed to create holiday: "+err.Error())
		return
	}
	corecontrollers.WriteJSON(w, http.StatusCreated, row)
}

func (c Construct) GetCompanyHoliday(w http.ResponseWriter, r *http.Request) {
	row, ok := c.companyHolidayFromRequest(w, r)
	if !ok {
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, row)
}

func (c Construct) UpdateCompanyHoliday(w http.ResponseWriter, r *http.Request) {
	if !middlewares.TenantHRStaffFromClaims(middlewares.GetUserClaims(r)) {
		corecontrollers.WriteError(w, http.StatusForbidden, "HR or tenant administrator access required")
		return
	}
	row, ok := c.companyHolidayFromRequest(w, r)
	if !ok {
		return
	}
	next, ok := c.companyHolidayFromBody(w, r)
	if !ok {
		return
	}
	row.Name = next.Name
	row.HolidayDate = next.HolidayDate
	row.HolidayType = next.HolidayType
	row.Description = next.Description
	row.IsHalfDay = next.IsHalfDay
	if err := c.DB.Save(&row).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "failed to update holiday: "+err.Error())
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, row)
}

func (c Construct) DeleteCompanyHoliday(w http.ResponseWriter, r *http.Request) {
	if !middlewares.TenantHRStaffFromClaims(middlewares.GetUserClaims(r)) {
		corecontrollers.WriteError(w, http.StatusForbidden, "HR or tenant administrator access required")
		return
	}
	row, ok := c.companyHolidayFromRequest(w, r)
	if !ok {
		return
	}
	if err := c.DB.Delete(&row).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to delete holiday")
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (c Construct) companyHolidayFromRequest(w http.ResponseWriter, r *http.Request) (holidaymodels.CompanyHoliday, bool) {
	tenantID := middlewares.GetTenantID(r)
	id, err := uuid.Parse(mux.Vars(r)["id"])
	if tenantID == uuid.Nil || err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid holiday id")
		return holidaymodels.CompanyHoliday{}, false
	}
	var row holidaymodels.CompanyHoliday
	if err := c.DB.Where("tenant_id = ? AND id = ?", tenantID, id).First(&row).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusNotFound, "holiday not found")
		return holidaymodels.CompanyHoliday{}, false
	}
	return row, true
}

func (c Construct) companyHolidayFromBody(w http.ResponseWriter, r *http.Request) (holidaymodels.CompanyHoliday, bool) {
	var req companyHolidayRequest
	if !corecontrollers.DecodeJSON(r, &req) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid request body")
		return holidaymodels.CompanyHoliday{}, false
	}
	if strings.TrimSpace(req.Name) == "" {
		corecontrollers.WriteError(w, http.StatusBadRequest, "name is required")
		return holidaymodels.CompanyHoliday{}, false
	}
	hd, err := parseHolidayDate(req.HolidayDate)
	if err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, err.Error())
		return holidaymodels.CompanyHoliday{}, false
	}
	return holidaymodels.CompanyHoliday{
		Name:        strings.TrimSpace(req.Name),
		HolidayDate: hd,
		HolidayType: strings.TrimSpace(req.HolidayType),
		Description: strings.TrimSpace(req.Description),
		IsHalfDay:   req.IsHalfDay,
	}, true
}
