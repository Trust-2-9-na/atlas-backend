package controllers

import (
	"net/http"
	"strings"
	"time"

	corecontrollers "atlas-erp/services/core/controllers"
	"atlas-erp/services/core/middlewares"
	employeemodels "atlas-erp/services/modules/hr/employee_biodata/models"
	"atlas-erp/services/modules/hr/payroll/models"

	"github.com/google/uuid"
)

func tenantFromRequest(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id := middlewares.GetTenantID(r)
	if id == uuid.Nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "tenant context missing")
		return uuid.Nil, false
	}
	return id, true
}

func userIDPtr(r *http.Request) *uuid.UUID {
	u, err := uuid.Parse(middlewares.GetUserUUID(r))
	if err != nil || u == uuid.Nil {
		return nil
	}
	return &u
}

func parseDateYMD(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, false
	}
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return time.Time{}, false
	}
	return t, true
}

func parseOptionalDateYMD(w http.ResponseWriter, s string) (*time.Time, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, true
	}
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "date must be YYYY-MM-DD")
		return nil, false
	}
	return &t, true
}

func (c Construct) employeeExists(tenantID, employeeID uuid.UUID) bool {
	var n int64
	c.DB.Model(&employeemodels.Employee{}).Where("tenant_id = ? AND id = ?", tenantID, employeeID).Count(&n)
	return n > 0
}

func employmentEligibleForPayroll(st employeemodels.EmploymentStatus) bool {
	switch st {
	case employeemodels.EmploymentStatusActive,
		employeemodels.EmploymentStatusProbation,
		employeemodels.EmploymentStatusOnLeave:
		return true
	default:
		return false
	}
}

func periodOverlapsCompensation(p models.PayrollPeriod, effFrom time.Time, effTo *time.Time) bool {
	pEnd := truncateDate(p.EndDate)
	pStart := truncateDate(p.StartDate)
	if truncateDate(effFrom).After(pEnd) {
		return false
	}
	if effTo != nil && truncateDate(*effTo).Before(pStart) {
		return false
	}
	return true
}

func truncateDate(t time.Time) time.Time {
	t = t.UTC()
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

func (c Construct) salaryComponentByID(tenantID, id uuid.UUID) (models.SalaryComponent, bool) {
	var sc models.SalaryComponent
	if err := c.DB.Where("tenant_id = ? AND id = ?", tenantID, id).First(&sc).Error; err != nil {
		return models.SalaryComponent{}, false
	}
	return sc, true
}

func daysInclusive(a, b time.Time) int {
	a, b = truncateDate(a), truncateDate(b)
	if b.Before(a) {
		a, b = b, a
	}
	return int(b.Sub(a).Hours()/24) + 1
}

func effectiveCompensationEnd(effTo *time.Time) time.Time {
	if effTo == nil {
		return time.Date(9999, 12, 31, 0, 0, 0, 0, time.UTC)
	}
	return truncateDate(*effTo)
}

// overlapInclusiveRange returns the inclusive intersection of [effFrom, effTo] with [pStart, pEnd]. effTo nil means open-ended.
func overlapInclusiveRange(effFrom time.Time, effTo *time.Time, pStart, pEnd time.Time) (start time.Time, end time.Time, ok bool) {
	es := truncateDate(effFrom)
	ee := effectiveCompensationEnd(effTo)
	ps := truncateDate(pStart)
	pe := truncateDate(pEnd)
	if es.After(pe) || ee.Before(ps) {
		return time.Time{}, time.Time{}, false
	}
	start = es
	if ps.After(start) {
		start = ps
	}
	end = ee
	if pe.Before(end) {
		end = pe
	}
	if end.Before(start) {
		return time.Time{}, time.Time{}, false
	}
	return start, end, true
}

// compensationPeriodProrationFactor is overlap(compensation, period) / period length (inclusive days).
func compensationPeriodProrationFactor(comp models.EmployeeCompensation, period models.PayrollPeriod) float64 {
	pStart := truncateDate(period.StartDate)
	pEnd := truncateDate(period.EndDate)
	pd := daysInclusive(pStart, pEnd)
	if pd <= 0 {
		return 1
	}
	os, oe, ok := overlapInclusiveRange(comp.EffectiveFrom, comp.EffectiveTo, pStart, pEnd)
	if !ok {
		return 0
	}
	od := daysInclusive(os, oe)
	f := float64(od) / float64(pd)
	if f > 1 {
		return 1
	}
	return f
}

// eccPeriodProrationFactor applies when SalaryComponent.IsProrated: overlap(ecc, period∩comp) / period length.
func eccPeriodProrationFactor(ecc models.EmployeeCompensationComponent, comp models.EmployeeCompensation, period models.PayrollPeriod) float64 {
	pStart := truncateDate(period.StartDate)
	pEnd := truncateDate(period.EndDate)
	pd := daysInclusive(pStart, pEnd)
	if pd <= 0 {
		return 1
	}
	ws, we, ok := overlapInclusiveRange(comp.EffectiveFrom, comp.EffectiveTo, pStart, pEnd)
	if !ok {
		return 0
	}
	os, oe, ok := overlapInclusiveRange(ecc.EffectiveFrom, ecc.EffectiveTo, ws, we)
	if !ok {
		return 0
	}
	od := daysInclusive(os, oe)
	f := float64(od) / float64(pd)
	if f > 1 {
		return 1
	}
	return f
}

func normalizeCalculationType(s string) string {
	switch strings.TrimSpace(strings.ToLower(s)) {
	case "", "fixed":
		return "Fixed"
	case "percentageofbase", "pct_base", "percent_of_base":
		return "PercentageOfBase"
	case "percentageofgross", "pct_gross", "percent_of_gross":
		return "PercentageOfGross"
	default:
		return "Fixed"
	}
}

func (c Construct) employeeByUserID(tenantID, userID uuid.UUID) (employeemodels.Employee, bool) {
	var emp employeemodels.Employee
	if err := c.DB.Where("tenant_id = ? AND user_id = ?", tenantID, userID).First(&emp).Error; err != nil {
		return employeemodels.Employee{}, false
	}
	return emp, true
}
