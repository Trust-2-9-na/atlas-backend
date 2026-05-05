package controllers

import (
	"encoding/json"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
	"gorm.io/gorm"

	"atlas-erp/services/core/middlewares"
	"atlas-erp/services/core/models"
	"atlas-erp/services/core/utils"
)

type tenantRequest struct {
	Name                 string                    `json:"name"`
	LegalName            string                    `json:"legal_name"`
	Slug                 string                    `json:"slug"`
	CustomDomain         string                    `json:"custom_domain"`
	PACRANumber          string                    `json:"pacra_number"`
	RegistrationNumber   string                    `json:"registration_number"`
	TPIN                 string                    `json:"tpin"`
	IsRegisteredBusiness bool                      `json:"is_registered_business"`
	AddressLine1         string                    `json:"address_line_1"`
	AddressLine2         string                    `json:"address_line_2"`
	City                 string                    `json:"city"`
	Province             string                    `json:"province"`
	Country              string                    `json:"country"`
	PostalCode           string                    `json:"postal_code"`
	ContactEmail         string                    `json:"contact_email"`
	ContactPhone         string                    `json:"contact_phone"`
	Website              string                    `json:"website"`
	LogoURL               string                    `json:"logo_url"`
	BrandSubtitle         string                    `json:"brand_subtitle"`
	ActiveModules         []string                  `json:"active_modules"`
	Modules               []tenantModuleEntitlement `json:"modules"`
	InitialAdminEmail     string                    `json:"initial_admin_email"`
	InitialAdminFullName  string                    `json:"initial_admin_full_name"`
}

type tenantModuleRequest struct {
	ActiveModules []string                  `json:"active_modules"`
	Modules       []tenantModuleEntitlement `json:"modules"`
}

type tenantModuleEntitlement struct {
	Key        string   `json:"key"`
	Submodules []string `json:"submodules"`
}

type inviteUserRequest struct {
	Email    string `json:"email"`
	FullName string `json:"full_name"`
	RoleName string `json:"role_name"`
}

type tenantResponse struct {
	Tenant  models.Tenant               `json:"tenant"`
	Modules []tenantEntitlementResponse `json:"modules"`
}

type tenantEntitlementResponse struct {
	Key        string                    `json:"key"`
	Name       string                    `json:"name"`
	IsEnabled  bool                      `json:"is_enabled"`
	Submodules []tenantSubmoduleResponse `json:"submodules"`
}

type tenantSubmoduleResponse struct {
	Key       string `json:"key"`
	Name      string `json:"name"`
	IsEnabled bool   `json:"is_enabled"`
}

func (c Construct) CreateTenant(w http.ResponseWriter, r *http.Request) {
	var req tenantRequest
	var logoFile *multipart.FileHeader

	ct := r.Header.Get("Content-Type")
	if strings.Contains(strings.ToLower(ct), "multipart/form-data") {
		const maxMultipart = 8 << 20 // 8 MiB (form fields + file)
		if err := r.ParseMultipartForm(maxMultipart); err != nil {
			WriteError(w, http.StatusBadRequest, "invalid multipart body")
			return
		}
		var err error
		req, logoFile, err = parseTenantCreateMultipart(r)
		if err != nil {
			WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
	} else {
		if !DecodeJSON(r, &req) {
			WriteError(w, http.StatusBadRequest, "invalid request body")
			return
		}
	}

	req.Name = strings.TrimSpace(req.Name)
	req.Slug = slugify(req.Slug)
	if req.Slug == "" {
		req.Slug = slugify(req.Name)
	}
	req.InitialAdminEmail = strings.TrimSpace(req.InitialAdminEmail)
	req.InitialAdminFullName = strings.TrimSpace(req.InitialAdminFullName)
	if fields := validateTenantRequest(req); len(fields) > 0 {
		utils.BadRequest(w, "tenant validation failed", fields)
		return
	}

	tenant := models.Tenant{
		Name:                 req.Name,
		LegalName:            strings.TrimSpace(req.LegalName),
		Slug:                 req.Slug,
		CustomDomain:         stringPtrOrNil(req.CustomDomain),
		PACRANumber:          strings.TrimSpace(req.PACRANumber),
		RegistrationNumber:   strings.TrimSpace(req.RegistrationNumber),
		TPIN:                 strings.TrimSpace(req.TPIN),
		IsRegisteredBusiness: req.IsRegisteredBusiness,
		AddressLine1:         strings.TrimSpace(req.AddressLine1),
		AddressLine2:         strings.TrimSpace(req.AddressLine2),
		City:                 strings.TrimSpace(req.City),
		Province:             strings.TrimSpace(req.Province),
		Country:              defaultCountry(req.Country),
		PostalCode:           strings.TrimSpace(req.PostalCode),
		ContactEmail:         utils.NormalizeEmail(req.ContactEmail),
		ContactPhone:         strings.TrimSpace(req.ContactPhone),
		Website:              strings.TrimSpace(req.Website),
		LogoURL:              strings.TrimSpace(req.LogoURL),
		BrandSubtitle:        strings.TrimSpace(req.BrandSubtitle),
		Status:               models.TenantStatusActive,
	}

	entitlements := normalizeEntitlements(req.ActiveModules, req.Modules)
	var adminPlainPassword string
	err := c.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&tenant).Error; err != nil {
			return err
		}
		if err := syncTenantEntitlements(tx, tenant.ID, entitlements); err != nil {
			return err
		}
		var errProv error
		adminPlainPassword, errProv = c.provisionInitialTenantAdmin(tx, tenant, req.InitialAdminEmail, req.InitialAdminFullName)
		return errProv
	})
	if err != nil {
		WriteError(w, http.StatusBadRequest, "failed to create tenant: "+err.Error())
		return
	}

	c.createAuditLog(r, nil, "tenant.created", "tenant", tenant.ID.String(), "")

	provisioning := map[string]any{
		"initial_admin_email": normalizeEmail(req.InitialAdminEmail),
	}
	if adminPlainPassword != "" {
		if mailErr := utils.SendTenantAdminCredentialsEmail(
			normalizeEmail(req.InitialAdminEmail),
			tenant.Name,
			tenant.Slug,
			req.InitialAdminEmail,
			adminPlainPassword,
		); mailErr != nil {
			provisioning["credentials_email_error"] = mailErr.Error()
			provisioning["credentials_email_sent"] = false
		} else {
			provisioning["credentials_email_sent"] = true
		}
	}

	if logoFile != nil {
		url, logoErr := saveTenantLogoForTenant(tenant.ID, logoFile)
		if logoErr != nil {
			provisioning["logo_error"] = logoErr.Error()
		} else if url != "" {
			if err := c.DB.Model(&tenant).Update("logo_url", url).Error; err != nil {
				provisioning["logo_error"] = err.Error()
			} else {
				tenant.LogoURL = url
				provisioning["logo_url"] = url
			}
		}
	}

	response, err := c.tenantWithEntitlements(tenant.ID)
	if err != nil {
		utils.WriteSuccess(w, http.StatusCreated, "tenant created", map[string]any{
			"tenant":        tenant,
			"provisioning": provisioning,
		})
		return
	}
	utils.WriteSuccess(w, http.StatusCreated, "tenant created", map[string]any{
		"tenant":         response.Tenant,
		"modules":        response.Modules,
		"provisioning": provisioning,
	})
}

func (c Construct) ListTenants(w http.ResponseWriter, r *http.Request) {
	var tenants []models.Tenant
	if err := c.DB.Order("created_at DESC").Find(&tenants).Error; err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to list tenants")
		return
	}

	WriteJSON(w, http.StatusOK, tenants)
}

func (c Construct) GetTenantDetail(w http.ResponseWriter, r *http.Request) {
	tenant, ok := c.tenantFromPath(w, r)
	if !ok {
		return
	}
	response, err := c.tenantWithEntitlements(tenant.ID)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to load tenant")
		return
	}
	utils.WriteSuccess(w, http.StatusOK, "tenant retrieved", response)
}

func (c Construct) PatchTenant(w http.ResponseWriter, r *http.Request) {
	tenant, ok := c.tenantFromPath(w, r)
	if !ok {
		return
	}
	var req struct {
		Name          string `json:"name"`
		LegalName     string `json:"legal_name"`
		BrandSubtitle string `json:"brand_subtitle"`
		ContactEmail  string `json:"contact_email"`
		ContactPhone  string `json:"contact_phone"`
		Website       string `json:"website"`
		AddressLine1  string `json:"address_line_1"`
		AddressLine2  string `json:"address_line_2"`
		City          string `json:"city"`
		Province      string `json:"province"`
		Country       string `json:"country"`
		PostalCode    string `json:"postal_code"`
	}
	if !DecodeJSON(r, &req) {
		WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	name := strings.TrimSpace(req.Name)
	if name == "" {
		WriteError(w, http.StatusBadRequest, "name is required")
		return
	}
	ce := utils.NormalizeEmail(strings.TrimSpace(req.ContactEmail))
	if ce != "" && !utils.IsValidEmail(ce) {
		WriteError(w, http.StatusBadRequest, "contact_email must be a valid email")
		return
	}

	updates := map[string]interface{}{
		"name":            name,
		"legal_name":      strings.TrimSpace(req.LegalName),
		"brand_subtitle":  strings.TrimSpace(req.BrandSubtitle),
		"contact_email":   ce,
		"contact_phone":   strings.TrimSpace(req.ContactPhone),
		"website":         strings.TrimSpace(req.Website),
		"address_line1":  strings.TrimSpace(req.AddressLine1),
		"address_line2":  strings.TrimSpace(req.AddressLine2),
		"city":            strings.TrimSpace(req.City),
		"province":        strings.TrimSpace(req.Province),
		"country":         defaultCountry(req.Country),
		"postal_code":     strings.TrimSpace(req.PostalCode),
	}

	if err := c.DB.Model(&tenant).Updates(updates).Error; err != nil {
		WriteError(w, http.StatusBadRequest, "failed to update tenant: "+err.Error())
		return
	}
	if err := c.DB.First(&tenant, "id = ?", tenant.ID).Error; err != nil {
		WriteError(w, http.StatusInternalServerError, "tenant not found after update")
		return
	}
	c.createAuditLog(r, nil, "tenant.profile_updated", "tenant", tenant.ID.String(), "")
	utils.WriteSuccess(w, http.StatusOK, "tenant updated", tenant)
}

func (c Construct) PatchTenantSubscription(w http.ResponseWriter, r *http.Request) {
	tenant, ok := c.tenantFromPath(w, r)
	if !ok {
		return
	}

	var req struct {
		SubscriptionPlan          string     `json:"subscription_plan"`
		SubscriptionStatus        string     `json:"subscription_status"`
		SubscriptionRenewsAt      *time.Time `json:"subscription_renews_at"`
		ClearSubscriptionRenewsAt bool       `json:"clear_subscription_renews_at"`
		AllowCustomRoles          *bool      `json:"allow_custom_roles"`
	}
	if !DecodeJSON(r, &req) {
		WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	allowedStatus := map[string]bool{
		"active": true, "trial": true, "past_due": true, "cancelled": true, "paused": true,
	}
	updates := map[string]interface{}{}
	if strings.TrimSpace(req.SubscriptionPlan) != "" {
		updates["subscription_plan"] = strings.TrimSpace(req.SubscriptionPlan)
	}
	if strings.TrimSpace(req.SubscriptionStatus) != "" {
		st := strings.TrimSpace(strings.ToLower(req.SubscriptionStatus))
		if !allowedStatus[st] {
			WriteError(w, http.StatusBadRequest, "invalid subscription_status")
			return
		}
		updates["subscription_status"] = st
	}
	if req.ClearSubscriptionRenewsAt {
		updates["subscription_renews_at"] = nil
	} else if req.SubscriptionRenewsAt != nil {
		updates["subscription_renews_at"] = req.SubscriptionRenewsAt
	}
	if req.AllowCustomRoles != nil {
		updates["allow_custom_roles"] = *req.AllowCustomRoles
	}
	if len(updates) == 0 {
		WriteError(w, http.StatusBadRequest, "no subscription updates provided")
		return
	}

	if err := c.DB.Model(&tenant).Updates(updates).Error; err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to update subscription")
		return
	}

	c.DB.First(&tenant, "id = ?", tenant.ID)
	c.createAuditLog(r, nil, "tenant.subscription_updated", "tenant", tenant.ID.String(), "")
	utils.WriteSuccess(w, http.StatusOK, "subscription updated", tenant)
}

func (c Construct) SetTenantModules(w http.ResponseWriter, r *http.Request) {
	tenant, ok := c.tenantFromPath(w, r)
	if !ok {
		return
	}

	var req tenantModuleRequest
	if !DecodeJSON(r, &req) {
		WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	entitlements := normalizeEntitlements(req.ActiveModules, req.Modules)
	if len(entitlements) == 0 {
		WriteError(w, http.StatusBadRequest, "modules or active_modules is required")
		return
	}

	if err := c.DB.Transaction(func(tx *gorm.DB) error {
		return syncTenantEntitlements(tx, tenant.ID, entitlements)
	}); err != nil {
		WriteError(w, http.StatusBadRequest, "failed to update modules: "+err.Error())
		return
	}

	c.createAuditLog(r, nil, "tenant.modules_updated", "tenant", tenant.ID.String(), "")
	response, err := c.tenantWithEntitlements(tenant.ID)
	if err != nil {
		WriteJSON(w, http.StatusOK, map[string]string{"status": "modules_updated"})
		return
	}
	utils.WriteSuccess(w, http.StatusOK, "tenant modules updated", response)
}

func (c Construct) InviteTenantAdmin(w http.ResponseWriter, r *http.Request) {
	tenant, ok := c.tenantFromPath(w, r)
	if !ok {
		return
	}

	var req inviteUserRequest
	if !DecodeJSON(r, &req) {
		WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if normalizeEmail(req.Email) == "" {
		WriteError(w, http.StatusBadRequest, "email is required")
		return
	}

	invitedBy := userIDFromRequest(r)
	invite, token, err := c.createUserInvite(tenant.ID, req.Email, req.FullName, "tenant_admin", invitedBy)
	if err != nil {
		WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	response := map[string]any{
		"invite": invite,
		"token":  token,
	}
	if emailErr := sendInviteEmail(req.Email, token); emailErr != nil {
		response["email_error"] = emailErr.Error()
	}
	c.createAuditLog(r, nil, "auth.invite_tenant_admin", "user_invite", invite.ID.String(), "")
	WriteJSON(w, http.StatusCreated, response)
}

func (c Construct) ListTenantModules(w http.ResponseWriter, r *http.Request) {
	tenant := middlewares.GetTenant(r)
	if tenant == nil {
		WriteError(w, http.StatusBadRequest, "tenant context missing")
		return
	}

	entitlements, err := tenantEntitlements(c.DB, tenant.ID)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to list tenant modules")
		return
	}
	utils.WriteSuccess(w, http.StatusOK, "tenant modules retrieved", entitlements)
}

func (c Construct) ensureTenantModules(tenant models.Tenant, moduleKeys []string) {
	_ = syncTenantEntitlements(c.DB, tenant.ID, normalizeEntitlements(moduleKeys, nil))
}

func (c Construct) tenantFromPath(w http.ResponseWriter, r *http.Request) (models.Tenant, bool) {
	id, err := uuid.Parse(mux.Vars(r)["id"])
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid tenant id")
		return models.Tenant{}, false
	}

	var tenant models.Tenant
	if err := c.DB.First(&tenant, "id = ?", id).Error; err != nil {
		WriteError(w, http.StatusNotFound, "tenant not found")
		return models.Tenant{}, false
	}

	return tenant, true
}

func (c Construct) provisionInitialTenantAdmin(tx *gorm.DB, tenant models.Tenant, adminEmail, adminFullName string) (plainPassword string, err error) {
	email := normalizeEmail(adminEmail)
	fullName := strings.TrimSpace(adminFullName)
	var existing models.User
	q := tx.Where("email = ?", email).First(&existing)
	if q.Error == nil {
		return "", fmt.Errorf("initial admin email %q is already registered", email)
	}
	if !errors.Is(q.Error, gorm.ErrRecordNotFound) {
		return "", q.Error
	}

	plainPassword, err = utils.GenerateTemporaryPassword(14)
	if err != nil {
		return "", err
	}
	hash, err := utils.HashPassword(plainPassword)
	if err != nil {
		return "", err
	}

	tid := tenant.ID
	user := models.User{
		TenantID:           &tid,
		Email:              email,
		FullName:           fullName,
		PasswordHash:       hash,
		Status:             models.UserStatusActive,
		MustChangePassword: true,
	}
	if err := tx.Create(&user).Error; err != nil {
		return "", err
	}
	if err := c.assignRoleDB(tx, user.ID, &tid, "tenant_admin"); err != nil {
		return "", err
	}
	return plainPassword, nil
}

func parseTenantCreateMultipart(r *http.Request) (tenantRequest, *multipart.FileHeader, error) {
	var req tenantRequest
	req.Name = r.FormValue("name")
	req.LegalName = r.FormValue("legal_name")
	req.Slug = r.FormValue("slug")
	req.CustomDomain = r.FormValue("custom_domain")
	req.PACRANumber = r.FormValue("pacra_number")
	req.RegistrationNumber = r.FormValue("registration_number")
	req.TPIN = r.FormValue("tpin")
	req.AddressLine1 = r.FormValue("address_line_1")
	req.AddressLine2 = r.FormValue("address_line_2")
	req.City = r.FormValue("city")
	req.Province = r.FormValue("province")
	req.Country = r.FormValue("country")
	req.PostalCode = r.FormValue("postal_code")
	req.ContactEmail = r.FormValue("contact_email")
	req.ContactPhone = r.FormValue("contact_phone")
	req.Website = r.FormValue("website")
	req.LogoURL = r.FormValue("logo_url")
	req.BrandSubtitle = r.FormValue("brand_subtitle")
	req.InitialAdminEmail = r.FormValue("initial_admin_email")
	req.InitialAdminFullName = r.FormValue("initial_admin_full_name")

	switch strings.TrimSpace(strings.ToLower(r.FormValue("is_registered_business"))) {
	case "true", "1", "yes", "on":
		req.IsRegisteredBusiness = true
	}

	modulesJSON := strings.TrimSpace(r.FormValue("modules_json"))
	if modulesJSON != "" {
		if err := json.Unmarshal([]byte(modulesJSON), &req.Modules); err != nil {
			return tenantRequest{}, nil, fmt.Errorf("invalid modules_json")
		}
	}
	amJSON := strings.TrimSpace(r.FormValue("active_modules_json"))
	if amJSON != "" {
		if err := json.Unmarshal([]byte(amJSON), &req.ActiveModules); err != nil {
			return tenantRequest{}, nil, fmt.Errorf("invalid active_modules_json")
		}
	}

	file, header, err := r.FormFile("logo")
	if err != nil {
		if errors.Is(err, http.ErrMissingFile) {
			return req, nil, nil
		}
		return tenantRequest{}, nil, err
	}
	if closeErr := file.Close(); closeErr != nil {
		return tenantRequest{}, nil, closeErr
	}
	return req, header, nil
}

func userIDFromRequest(r *http.Request) *uuid.UUID {
	userID := middlewares.GetUserUUID(r)
	if userID == "" {
		return nil
	}

	parsed, err := uuid.Parse(userID)
	if err != nil {
		return nil
	}

	return &parsed
}

func validateTenantRequest(req tenantRequest) []utils.FieldError {
	fields := utils.CollectFieldErrors(
		utils.RequiredString("name", req.Name),
		utils.RequiredString("slug", req.Slug),
		utils.RequiredString("address_line_1", req.AddressLine1),
		utils.RequiredString("city", req.City),
		utils.RequiredString("province", req.Province),
		utils.RequiredString("initial_admin_email", req.InitialAdminEmail),
		utils.RequiredString("initial_admin_full_name", req.InitialAdminFullName),
	)

	if req.ContactEmail != "" && !utils.IsValidEmail(req.ContactEmail) {
		fields = append(fields, utils.FieldError{Field: "contact_email", Message: "must be a valid email"})
	}
	if req.InitialAdminEmail != "" && !utils.IsValidEmail(req.InitialAdminEmail) {
		fields = append(fields, utils.FieldError{Field: "initial_admin_email", Message: "must be a valid email"})
	}
	if req.IsRegisteredBusiness && strings.TrimSpace(req.PACRANumber) == "" && strings.TrimSpace(req.RegistrationNumber) == "" {
		fields = append(fields, utils.FieldError{Field: "pacra_number", Message: "PACRA or registration number is required for registered Zambian businesses"})
	}
	if len(normalizeEntitlements(req.ActiveModules, req.Modules)) == 0 {
		fields = append(fields, utils.FieldError{Field: "modules", Message: "at least one module entitlement is required"})
	}

	return fields
}

func stringPtrOrNil(value string) *string {
	value = strings.TrimSpace(strings.ToLower(value))
	if value == "" {
		return nil
	}
	return &value
}

func defaultCountry(country string) string {
	country = strings.TrimSpace(country)
	if country == "" {
		return "Zambia"
	}
	return country
}

func normalizeEntitlements(activeModules []string, modules []tenantModuleEntitlement) []tenantModuleEntitlement {
	seen := map[string]int{}
	var entitlements []tenantModuleEntitlement

	for _, module := range modules {
		key := registryKey(module.Key)
		if key == "" {
			continue
		}
		module.Key = key
		module.Submodules = normalizeKeys(module.Submodules)
		seen[key] = len(entitlements)
		entitlements = append(entitlements, module)
	}

	for _, key := range activeModules {
		key = registryKey(key)
		if key == "" {
			continue
		}
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = len(entitlements)
		entitlements = append(entitlements, tenantModuleEntitlement{Key: key})
	}

	return entitlements
}

func normalizeKeys(values []string) []string {
	seen := map[string]bool{}
	var keys []string
	for _, value := range values {
		key := registryKey(value)
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		keys = append(keys, key)
	}
	return keys
}

func registryKey(value string) string {
	value = strings.TrimSpace(strings.ToLower(value))
	value = strings.ReplaceAll(value, "-", "_")
	value = strings.ReplaceAll(value, " ", "_")
	var builder strings.Builder
	previousUnderscore := false
	for _, char := range value {
		if (char >= 'a' && char <= 'z') || (char >= '0' && char <= '9') {
			builder.WriteRune(char)
			previousUnderscore = false
			continue
		}
		if char == '_' && !previousUnderscore {
			builder.WriteRune('_')
			previousUnderscore = true
		}
	}
	return strings.Trim(builder.String(), "_")
}

func syncTenantEntitlements(db *gorm.DB, tenantID uuid.UUID, entitlements []tenantModuleEntitlement) error {
	if err := db.Model(&models.TenantModule{}).Where("tenant_id = ?", tenantID).Update("is_enabled", false).Error; err != nil {
		return err
	}
	if err := db.Model(&models.TenantSubmodule{}).Where("tenant_id = ?", tenantID).Update("is_enabled", false).Error; err != nil {
		return err
	}

	for _, entitlement := range entitlements {
		var module models.Module
		if err := db.Where("key = ?", entitlement.Key).First(&module).Error; err != nil {
			return fmt.Errorf("unknown module %q", entitlement.Key)
		}

		if err := db.Where("tenant_id = ? AND module_id = ?", tenantID, module.ID).
			Assign(models.TenantModule{IsEnabled: true}).
			FirstOrCreate(&models.TenantModule{TenantID: tenantID, ModuleID: module.ID}).Error; err != nil {
			return err
		}

		submoduleKeys := entitlement.Submodules
		var submodules []models.ModuleSubmodule
		query := db.Where("module_id = ?", module.ID)
		if len(submoduleKeys) > 0 {
			query = query.Where("key IN ?", submoduleKeys)
		}
		if err := query.Find(&submodules).Error; err != nil {
			return err
		}
		if len(submoduleKeys) > 0 && len(submodules) != len(submoduleKeys) {
			return fmt.Errorf("one or more submodules are invalid for module %q", entitlement.Key)
		}

		for _, submodule := range submodules {
			if err := db.Where("tenant_id = ? AND module_id = ? AND submodule_id = ?", tenantID, module.ID, submodule.ID).
				Assign(models.TenantSubmodule{IsEnabled: true}).
				FirstOrCreate(&models.TenantSubmodule{
					TenantID:    tenantID,
					ModuleID:    module.ID,
					SubmoduleID: submodule.ID,
				}).Error; err != nil {
				return err
			}
		}
	}

	return nil
}

func (c Construct) tenantWithEntitlements(tenantID uuid.UUID) (tenantResponse, error) {
	var tenant models.Tenant
	if err := c.DB.First(&tenant, "id = ?", tenantID).Error; err != nil {
		return tenantResponse{}, err
	}
	entitlements, err := tenantEntitlements(c.DB, tenantID)
	if err != nil {
		return tenantResponse{}, err
	}
	return tenantResponse{Tenant: tenant, Modules: entitlements}, nil
}

func tenantEntitlements(db *gorm.DB, tenantID uuid.UUID) ([]tenantEntitlementResponse, error) {
	var modules []struct {
		ID        uuid.UUID `json:"-"`
		Key       string    `json:"key"`
		Name      string    `json:"name"`
		IsEnabled bool      `json:"is_enabled"`
	}
	if err := db.Table("tenant_modules").
		Select("modules.id, modules.key, modules.name, tenant_modules.is_enabled").
		Joins("JOIN modules ON modules.id = tenant_modules.module_id").
		Where("tenant_modules.tenant_id = ?", tenantID).
		Order("modules.name ASC").
		Scan(&modules).Error; err != nil {
		return nil, err
	}

	rows := make([]tenantEntitlementResponse, 0, len(modules))
	for _, module := range modules {
		var submodules []tenantSubmoduleResponse
		if err := db.Table("module_submodules").
			Select("module_submodules.key, module_submodules.name, tenant_submodules.is_enabled").
			Joins("JOIN tenant_submodules ON tenant_submodules.submodule_id = module_submodules.id").
			Where("tenant_submodules.tenant_id = ? AND tenant_submodules.module_id = ?", tenantID, module.ID).
			Order("module_submodules.name ASC").
			Scan(&submodules).Error; err != nil {
			return nil, err
		}
		rows = append(rows, tenantEntitlementResponse{
			Key:        module.Key,
			Name:       module.Name,
			IsEnabled:  module.IsEnabled,
			Submodules: submodules,
		})
	}

	return rows, nil
}

// entitlementSlicesForJWT returns enabled module keys and submodule keys for JWT claims (tenant UI).
func entitlementSlicesForJWT(db *gorm.DB, tenantID uuid.UUID) (modules []string, subs map[string][]string, err error) {
	list, err := tenantEntitlements(db, tenantID)
	if err != nil {
		return nil, nil, err
	}
	subs = make(map[string][]string)
	for _, e := range list {
		if !e.IsEnabled {
			continue
		}
		var sk []string
		for _, s := range e.Submodules {
			if s.IsEnabled {
				sk = append(sk, s.Key)
			}
		}
		if len(sk) == 0 {
			continue
		}
		modules = append(modules, e.Key)
		subs[e.Key] = sk
	}
	return modules, subs, nil
}
