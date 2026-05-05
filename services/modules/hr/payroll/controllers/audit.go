package controllers

import (
	"time"

	"atlas-erp/services/modules/hr/payroll/models"

	"github.com/google/uuid"
)

func (c Construct) payrollAudit(tenantID uuid.UUID, resource string, resourceID *uuid.UUID, action, oldStatus, newStatus, notes string, performedBy *uuid.UUID) {
	_ = c.DB.Create(&models.PayrollAuditLog{
		TenantID:    tenantID,
		Resource:    resource,
		ResourceID:  resourceID,
		Action:      action,
		OldStatus:   oldStatus,
		NewStatus:   newStatus,
		PerformedBy: performedBy,
		Notes:       notes,
		PerformedAt: time.Now().UTC(),
	}).Error
}
