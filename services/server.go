package services

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"time"

	"atlas-erp/libs/configs"
	"atlas-erp/libs/database"
	"atlas-erp/libs/database/migrations"

	"github.com/rs/cors"
)

type Server struct {
	Addr string
	db   *database.Service
}

func NewServer() *http.Server {
	cfg := configs.Load()
	_ = database.New()
	if err := migrations.SchemaMigrate(); err != nil {
		log.Fatalf("database schema migrate: %v", err)
	}

	service := &Server{
		Addr: ":" + cfg.Port,
		db:   database.New(),
	}

	corsHandler := cors.New(cors.Options{
		AllowedOrigins:   []string{cfg.FrontendOrigin},
		AllowedMethods:   []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodOptions},
		AllowedHeaders:   []string{"Authorization", "Content-Type"},
		AllowCredentials: true,
	})

	return &http.Server{
		Addr:         service.Addr,
		Handler:      corsHandler.Handler(service.RegisterRoutes()),
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}
}

func (s *Server) healthHandler(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	status := http.StatusOK
	payload := map[string]string{
		"service": "atlas-erp-backend",
		"status":  "ok",
	}

	if err := s.db.Health(ctx); err != nil {
		status = http.StatusServiceUnavailable
		payload["status"] = "degraded"
		payload["database"] = err.Error()
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
