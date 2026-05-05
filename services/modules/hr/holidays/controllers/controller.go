package controllers

import (
	"net/http"

	corecontrollers "atlas-erp/services/core/controllers"

	"gorm.io/gorm"
)

type Construct struct {
	DB *gorm.DB
}

func (c Construct) Status(w http.ResponseWriter, r *http.Request) {
	corecontrollers.WriteJSON(w, http.StatusOK, map[string]string{
		"module":    "hr",
		"submodule": "holidays",
		"status":    "ready",
	})
}
