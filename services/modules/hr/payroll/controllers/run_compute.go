package controllers

import (
	"strings"

	employeemodels "atlas-erp/services/modules/hr/employee_biodata/models"
	"atlas-erp/services/modules/hr/payroll/models"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

func (c Construct) pickCompensation(tx *gorm.DB, tenantID, employeeID uuid.UUID, period models.PayrollPeriod) (models.EmployeeCompensation, bool) {
	var rows []models.EmployeeCompensation
	tx.Where("tenant_id = ? AND employee_id = ? AND is_active = ?", tenantID, employeeID, true).
		Order("effective_from DESC").
		Find(&rows)
	for _, row := range rows {
		if periodOverlapsCompensation(period, row.EffectiveFrom, row.EffectiveTo) {
			return row, true
		}
	}
	return models.EmployeeCompensation{}, false
}

func accrueByComponentType(raw float64, sc models.SalaryComponent, earnExtra, ded, tax *float64) {
	switch sc.ComponentType {
	case models.PayrollComponentTypeEarning, models.PayrollComponentTypeBenefit:
		*earnExtra += raw
	case models.PayrollComponentTypeDeduction:
		*ded += raw
	case models.PayrollComponentTypeTax:
		*tax += raw
	default:
		*earnExtra += raw
	}
}

// buildECCLines evaluates compensation components: Fixed, PercentageOfBase (pass 1), then PercentageOfGross (pass 2).
// grossForPctPass grows with Earning/Benefit amounts from pass 1 only (starts at baseProrated).
func (c Construct) buildECCLines(
	tx *gorm.DB,
	tenantID uuid.UUID,
	period models.PayrollPeriod,
	comp models.EmployeeCompensation,
	baseProrated float64,
) (earnExtra, ded, tax float64, lines []models.PayrollRunItemComponent, err error) {
	var eccRows []models.EmployeeCompensationComponent
	if err := tx.Where("tenant_id = ? AND compensation_id = ? AND is_active = ?", tenantID, comp.ID, true).
		Find(&eccRows).Error; err != nil {
		return 0, 0, 0, nil, err
	}

	type eccPair struct {
		ecc models.EmployeeCompensationComponent
		sc  models.SalaryComponent
	}
	var pass1 []eccPair
	var pass2 []eccPair
	for _, ecc := range eccRows {
		if !periodOverlapsCompensation(period, ecc.EffectiveFrom, ecc.EffectiveTo) {
			continue
		}
		sc, ok := c.salaryComponentByID(tenantID, ecc.SalaryComponentID)
		if !ok {
			continue
		}
		switch normalizeCalculationType(ecc.CalculationType) {
		case "PercentageOfGross":
			pass2 = append(pass2, eccPair{ecc: ecc, sc: sc})
		default:
			pass1 = append(pass1, eccPair{ecc: ecc, sc: sc})
		}
	}

	grossForPct := baseProrated

	appendLine := func(sc models.SalaryComponent, raw float64) {
		if raw < 0 {
			raw = 0
		}
		line := models.PayrollRunItemComponent{
			TenantID:          tenantID,
			SalaryComponentID: sc.ID,
			ComponentName:     sc.Name,
			ComponentCode:     sc.Code,
			ComponentType:     sc.ComponentType,
			Amount:            raw,
			IsTaxable:         sc.IsTaxable,
		}
		lines = append(lines, line)
		accrueByComponentType(raw, sc, &earnExtra, &ded, &tax)
		switch sc.ComponentType {
		case models.PayrollComponentTypeEarning, models.PayrollComponentTypeBenefit:
			grossForPct += raw
		}
	}

	for _, p := range pass1 {
		ecc, sc := p.ecc, p.sc
		var raw float64
		switch normalizeCalculationType(ecc.CalculationType) {
		case "PercentageOfBase":
			raw = baseProrated * (ecc.Amount / 100)
		default:
			raw = ecc.Amount
		}
		if sc.IsProrated {
			raw *= eccPeriodProrationFactor(ecc, comp, period)
		}
		appendLine(sc, raw)
	}

	for _, p := range pass2 {
		ecc, sc := p.ecc, p.sc
		raw := grossForPct * (ecc.Amount / 100)
		if sc.IsProrated {
			raw *= eccPeriodProrationFactor(ecc, comp, period)
		}
		appendLine(sc, raw)
	}

	return earnExtra, ded, tax, lines, nil
}

func adjustmentComponentType(adj models.PayrollAdjustment) models.PayrollComponentType {
	at := strings.TrimSpace(strings.ToLower(adj.AdjustmentType))
	switch {
	case strings.Contains(at, "tax"):
		return models.PayrollComponentTypeTax
	case strings.Contains(at, "deduct"):
		return models.PayrollComponentTypeDeduction
	default:
		return models.PayrollComponentTypeEarning
	}
}

func (c Construct) insertAdjustmentComponentsForItem(tx *gorm.DB, item models.PayrollRunItem, period models.PayrollPeriod) error {
	var adjs []models.PayrollAdjustment
	if err := tx.Where("tenant_id = ? AND employee_id = ? AND period_id = ? AND status = ?",
		period.TenantID, item.EmployeeID, period.ID, "Approved").Find(&adjs).Error; err != nil {
		return err
	}
	for _, adj := range adjs {
		scID := uuid.Nil
		name := strings.TrimSpace(adj.AdjustmentType)
		code := "ADJ"
		if adj.Reason != "" {
			name = name + " — " + strings.TrimSpace(adj.Reason)
		}
		if adj.SalaryComponentID != nil {
			scID = *adj.SalaryComponentID
			if sc, ok := c.salaryComponentByID(period.TenantID, scID); ok {
				name = sc.Name
				code = sc.Code
			}
		}
		line := models.PayrollRunItemComponent{
			TenantID:          period.TenantID,
			PayrollRunItemID:  item.ID,
			SalaryComponentID: scID,
			ComponentName:     name,
			ComponentCode:     code,
			ComponentType:     adjustmentComponentType(adj),
			Amount:            adj.Amount,
			IsTaxable:         false,
		}
		if err := tx.Create(&line).Error; err != nil {
			return err
		}
	}
	return nil
}

func (c Construct) insertECCLinesForItem(tx *gorm.DB, item models.PayrollRunItem, lines []models.PayrollRunItemComponent) error {
	for i := range lines {
		lines[i].PayrollRunItemID = item.ID
		if err := tx.Create(&lines[i]).Error; err != nil {
			return err
		}
	}
	return nil
}

func (c Construct) sumApprovedAdjustments(tx *gorm.DB, tenantID, employeeID, periodID uuid.UUID) (earnExtra, ded, tax float64, err error) {
	var adjs []models.PayrollAdjustment
	if err := tx.Where("tenant_id = ? AND employee_id = ? AND period_id = ? AND status = ?",
		tenantID, employeeID, periodID, "Approved").Find(&adjs).Error; err != nil {
		return 0, 0, 0, err
	}
	for _, adj := range adjs {
		at := strings.TrimSpace(strings.ToLower(adj.AdjustmentType))
		a := adj.Amount
		switch {
		case strings.Contains(at, "tax"):
			tax += a
		case strings.Contains(at, "deduct"):
			ded += a
		default:
			earnExtra += a
		}
	}
	return earnExtra, ded, tax, nil
}

func (c Construct) computePayrollRunTx(tx *gorm.DB, run models.PayrollRun, period models.PayrollPeriod) error {
	var itemIDs []uuid.UUID
	tx.Model(&models.PayrollRunItem{}).Where("payroll_run_id = ?", run.ID).Pluck("id", &itemIDs)
	if len(itemIDs) > 0 {
		tx.Where("payroll_run_item_id IN ?", itemIDs).Delete(&models.PayrollRunItemComponent{})
		tx.Where("payroll_run_item_id IN ?", itemIDs).Delete(&models.Payslip{})
		tx.Where("id IN ?", itemIDs).Delete(&models.PayrollRunItem{})
	}

	var employees []employeemodels.Employee
	if err := tx.Where("tenant_id = ? AND is_active = ?", period.TenantID, true).Find(&employees).Error; err != nil {
		return err
	}

	currency := run.Currency
	if currency == "" {
		currency = "USD"
	}

	var grossTotal, dedTotal, netTotal float64

	for _, emp := range employees {
		if !employmentEligibleForPayroll(emp.EmploymentStatus) {
			continue
		}
		comp, ok := c.pickCompensation(tx, period.TenantID, emp.ID, period)
		if !ok {
			continue
		}

		baseFactor := compensationPeriodProrationFactor(comp, period)
		baseProrated := comp.BaseSalary * baseFactor

		eccEarn, eccDed, eccTax, eccLines, err := c.buildECCLines(tx, period.TenantID, period, comp, baseProrated)
		if err != nil {
			return err
		}
		adjEarn, adjDed, adjTax, err := c.sumApprovedAdjustments(tx, period.TenantID, emp.ID, period.ID)
		if err != nil {
			return err
		}

		earnExtra := eccEarn + adjEarn
		ded := eccDed + adjDed
		taxAmt := eccTax + adjTax

		item := models.PayrollRunItem{
			TenantID:        period.TenantID,
			PayrollRunID:    run.ID,
			EmployeeID:      emp.ID,
			BaseSalary:      baseProrated,
			GrossPay:        baseProrated + earnExtra,
			TotalEarnings:   earnExtra,
			TotalDeductions: ded,
			TaxAmount:       taxAmt,
			NetPay:          baseProrated + earnExtra - ded - taxAmt,
			Currency:        currency,
		}

		if err := tx.Create(&item).Error; err != nil {
			return err
		}

		if err := c.insertECCLinesForItem(tx, item, eccLines); err != nil {
			return err
		}
		if err := c.insertAdjustmentComponentsForItem(tx, item, period); err != nil {
			return err
		}

		grossTotal += item.GrossPay
		dedTotal += ded + taxAmt
		netTotal += item.NetPay
	}

	return tx.Model(&run).Updates(map[string]any{
		"gross_pay_total": grossTotal,
		"deduction_total": dedTotal,
		"net_pay_total":   netTotal,
		"currency":        currency,
	}).Error
}
