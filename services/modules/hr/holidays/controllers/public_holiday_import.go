package controllers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	corecontrollers "atlas-erp/services/core/controllers"
	"atlas-erp/services/core/middlewares"
	holidaymodels "atlas-erp/services/modules/hr/holidays/models"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

const defaultPublicHolidayAPIBase = "https://date.nager.at/api/v3"

type importPublicHolidaysRequest struct {
	Year         int    `json:"year"`
	CountryCode  string `json:"country_code"`
}

type nagerPublicHoliday struct {
	Date        string   `json:"date"`
	LocalName   string   `json:"localName"`
	Name        string   `json:"name"`
	CountryCode string   `json:"countryCode"`
	Types       []string `json:"types"`
}

func publicHolidayAPIBase() string {
	b := strings.TrimSpace(os.Getenv("PUBLIC_HOLIDAY_API_BASE"))
	if b == "" {
		return defaultPublicHolidayAPIBase
	}
	return strings.TrimRight(b, "/")
}

func validISO3166Alpha2(s string) bool {
	s = strings.TrimSpace(strings.ToUpper(s))
	if len(s) != 2 {
		return false
	}
	for _, r := range s {
		if r < 'A' || r > 'Z' {
			return false
		}
	}
	return true
}

func fetchNagerPublicHolidays(ctx context.Context, year int, country string) ([]nagerPublicHoliday, error) {
	u, err := url.Parse(publicHolidayAPIBase())
	if err != nil {
		return nil, err
	}
	u.Path = strings.TrimSuffix(u.Path, "/") + fmt.Sprintf("/PublicHolidays/%d/%s", year, strings.ToUpper(country))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "atlas-erp-holidays/1.0")
	req.Header.Set("Accept", "application/json")
	client := &http.Client{Timeout: 25 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusNoContent:
		// Nager (and some proxies) may return 204 when there is no holiday list for the year/country.
		return []nagerPublicHoliday{}, nil
	case http.StatusOK:
		var out []nagerPublicHoliday
		if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
			return nil, err
		}
		if out == nil {
			return []nagerPublicHoliday{}, nil
		}
		return out, nil
	default:
		return nil, fmt.Errorf("public holiday API returned HTTP %d", resp.StatusCode)
	}
}

func displayNameFromNager(h nagerPublicHoliday) string {
	if s := strings.TrimSpace(h.LocalName); s != "" {
		return s
	}
	return strings.TrimSpace(h.Name)
}

// ImportPublicHolidays fetches national public holidays (Nager.Date-compatible JSON) and inserts
// rows into company_holidays. Skips entries that already exist for the same tenant, date, and name (case-insensitive).
func (c Construct) ImportPublicHolidays(w http.ResponseWriter, r *http.Request) {
	if !middlewares.TenantHRStaffFromClaims(middlewares.GetUserClaims(r)) {
		corecontrollers.WriteError(w, http.StatusForbidden, "HR or tenant administrator access required")
		return
	}
	tenantID := middlewares.GetTenantID(r)
	if tenantID == uuid.Nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "tenant context missing")
		return
	}
	var req importPublicHolidaysRequest
	if !corecontrollers.DecodeJSON(r, &req) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Year < 1990 || req.Year > 2100 {
		corecontrollers.WriteError(w, http.StatusBadRequest, "year must be between 1990 and 2100")
		return
	}
	cc := strings.TrimSpace(req.CountryCode)
	if cc == "" {
		cc = "ZM"
	}
	if !validISO3166Alpha2(cc) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "country_code must be a 2-letter ISO code (e.g. ZM)")
		return
	}
	cc = strings.ToUpper(cc)

	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()

	items, err := fetchNagerPublicHolidays(ctx, req.Year, cc)
	if err != nil {
		corecontrollers.WriteError(w, http.StatusBadGateway, "failed to load public holidays: "+err.Error())
		return
	}

	dataSource := "nager"
	if len(items) == 0 && cc == "ZM" {
		items = zambiaEmbeddedPublicHolidays(req.Year)
		dataSource = "embedded_zambia"
	}

	type importResult struct {
		Created      int      `json:"created"`
		Skipped      int      `json:"skipped"`
		Year         int      `json:"year"`
		CountryCode  string   `json:"country_code"`
		Source       string   `json:"source"`
		DataSource   string   `json:"data_source"`
		Message      string   `json:"message,omitempty"`
		SkippedNames []string `json:"skipped_names,omitempty"`
		CreatedNames []string `json:"created_names,omitempty"`
	}
	res := importResult{
		Year:        req.Year,
		CountryCode: cc,
		Source:      publicHolidayAPIBase(),
		DataSource:  dataSource,
	}
	if len(items) == 0 {
		res.Message = "No public holiday rows were available for this year and country (upstream empty and no local fallback). Try another year or country, or set PUBLIC_HOLIDAY_API_BASE."
	}

	const nameCap = 200
	err = c.DB.Transaction(func(tx *gorm.DB) error {
		for _, item := range items {
			display := displayNameFromNager(item)
			if display == "" {
				continue
			}
			if len(display) > nameCap {
				display = display[:nameCap]
			}
			hd, err := time.Parse(holidayDateLayout, strings.TrimSpace(item.Date))
			if err != nil {
				continue
			}
			var n int64
			if err := tx.Model(&holidaymodels.CompanyHoliday{}).
				Where("tenant_id = ?", tenantID).
				Where("holiday_date = ?", hd).
				Where("LOWER(TRIM(name)) = LOWER(?)", display).
				Count(&n).Error; err != nil {
				return err
			}
			if n > 0 {
				res.Skipped++
				if len(res.SkippedNames) < 25 {
					res.SkippedNames = append(res.SkippedNames, display+" ("+item.Date+")")
				}
				continue
			}
			desc := fmt.Sprintf("Public holiday (%s). Synced from public holiday data.", cc)
			if dataSource == "embedded_zambia" {
				desc += " Built-in Zambia calendar (Nager has no ZM feed); confirm with official notices."
			}
			row := holidaymodels.CompanyHoliday{
				TenantID:    tenantID,
				Name:        display,
				HolidayDate: hd,
				HolidayType: "public",
				Description: desc,
				IsHalfDay:   false,
			}
			if err := tx.Create(&row).Error; err != nil {
				return err
			}
			res.Created++
			if len(res.CreatedNames) < 25 {
				res.CreatedNames = append(res.CreatedNames, display+" ("+item.Date+")")
			}
		}
		return nil
	})
	if err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "failed to import holidays: "+err.Error())
		return
	}

	corecontrollers.WriteJSON(w, http.StatusOK, res)
}
