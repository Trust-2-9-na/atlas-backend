package controllers

import (
	"net/http"

	"atlas-erp/services/core/utils"

	"gorm.io/gorm"
)

type Construct struct {
	DB *gorm.DB
}

func WriteJSON(w http.ResponseWriter, status int, payload any) {
	utils.WriteJSON(w, status, payload)
}

func WriteError(w http.ResponseWriter, status int, message string) {
	utils.WriteError(w, status, message)
}

func DecodeJSON(r *http.Request, target any) bool {
	return utils.DecodeJSON(r, target) == nil
}
