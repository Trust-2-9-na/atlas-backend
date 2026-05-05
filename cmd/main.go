package main

import (
	"context"
	"flag"
	"log"
	"log/slog"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"github.com/joho/godotenv"

	"atlas-erp/libs/database/migrations"
	"atlas-erp/services"
)

func init() {
	// Env file locations depend on working directory (atlas-backend vs atlas-backend/cmd).
	_ = godotenv.Load(".env")
	_ = godotenv.Load("cmd/.env")
	_ = godotenv.Load("../.env")
}

func handleGracefulShutdown(server *http.Server, shutdownComplete chan bool) {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	<-ctx.Done()
	log.Println("Shutdown signal received. Attempting graceful shutdown...")

	timeoutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := server.Shutdown(timeoutCtx); err != nil {
		log.Printf("Forced shutdown due to error: %v", err)
	} else {
		log.Println("Server shutdown completed gracefully.")
	}

	shutdownComplete <- true
}

func main() {
	runMigrations := flag.Bool("migrate", false, "Run database migrations")
	flag.Parse()

	if *runMigrations {
		if err := migrations.Migrate(); err != nil {
			log.Fatalf("Migration failed: %v", err)
		}
		log.Println("Migration completed successfully.")
		return
	}

	server := services.NewServer()
	shutdownComplete := make(chan bool, 1)

	go handleGracefulShutdown(server, shutdownComplete)

	slog.Info("Atlas ERP backend is running", "port", server.Addr)

	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("Server error: %v", err)
	}

	<-shutdownComplete
	log.Println("Application terminated.")
}
