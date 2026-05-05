package controllers

import (
	"net/http"

	corecontrollers "atlas-erp/services/core/controllers"
	"atlas-erp/services/core/middlewares"
	"atlas-erp/services/modules/sales/customers/models"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
	"gorm.io/gorm"
)

type Construct struct {
	DB *gorm.DB
}

type customerRequest struct {
	Name    string                `json:"name"`
	Email   string                `json:"email"`
	Phone   string                `json:"phone"`
	Company string                `json:"company"`
	Status  models.CustomerStatus `json:"status"`
}

func (c Construct) ListCustomers(w http.ResponseWriter, r *http.Request) {
	tenantID := middlewares.GetTenantID(r)
	if tenantID == uuid.Nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "tenant context missing")
		return
	}

	var customers []models.Customer
	if err := c.DB.Where("tenant_id = ?", tenantID).Order("created_at DESC").Find(&customers).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to list customers")
		return
	}

	corecontrollers.WriteJSON(w, http.StatusOK, customers)
}

func (c Construct) CreateCustomer(w http.ResponseWriter, r *http.Request) {
	tenantID := middlewares.GetTenantID(r)
	userID, err := uuid.Parse(middlewares.GetUserUUID(r))
	if tenantID == uuid.Nil || err != nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "tenant or user context missing")
		return
	}

	var req customerRequest
	if !corecontrollers.DecodeJSON(r, &req) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Name == "" {
		corecontrollers.WriteError(w, http.StatusBadRequest, "name is required")
		return
	}
	if req.Status == "" {
		req.Status = models.CustomerStatusActive
	}

	customer := models.Customer{
		TenantID: tenantID,
		OwnerID:  userID,
		Name:     req.Name,
		Email:    req.Email,
		Phone:    req.Phone,
		Company:  req.Company,
		Status:   req.Status,
	}
	if err := c.DB.Create(&customer).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to create customer")
		return
	}

	corecontrollers.WriteJSON(w, http.StatusCreated, customer)
}

func (c Construct) GetCustomer(w http.ResponseWriter, r *http.Request) {
	customer, ok := c.customerFromRequest(w, r)
	if !ok {
		return
	}
	corecontrollers.WriteJSON(w, http.StatusOK, customer)
}

func (c Construct) UpdateCustomer(w http.ResponseWriter, r *http.Request) {
	customer, ok := c.customerFromRequest(w, r)
	if !ok {
		return
	}

	var req customerRequest
	if !corecontrollers.DecodeJSON(r, &req) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	updates := map[string]any{
		"name":    req.Name,
		"email":   req.Email,
		"phone":   req.Phone,
		"company": req.Company,
	}
	if req.Status != "" {
		updates["status"] = req.Status
	}

	if err := c.DB.Model(&customer).Updates(updates).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to update customer")
		return
	}

	corecontrollers.WriteJSON(w, http.StatusOK, customer)
}

func (c Construct) DeleteCustomer(w http.ResponseWriter, r *http.Request) {
	customer, ok := c.customerFromRequest(w, r)
	if !ok {
		return
	}

	if err := c.DB.Delete(&customer).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "failed to delete customer")
		return
	}

	corecontrollers.WriteJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (c Construct) customerFromRequest(w http.ResponseWriter, r *http.Request) (models.Customer, bool) {
	tenantID := middlewares.GetTenantID(r)
	id := mux.Vars(r)["id"]

	var customer models.Customer
	if err := c.DB.Where("id = ? AND tenant_id = ?", id, tenantID).First(&customer).Error; err != nil {
		corecontrollers.WriteError(w, http.StatusNotFound, "customer not found")
		return customer, false
	}

	return customer, true
}
