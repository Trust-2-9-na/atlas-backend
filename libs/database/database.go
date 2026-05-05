package database

import (
	"context"
	"log"
	"os"
	"sync"

	"atlas-erp/libs/configs"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type Service struct {
	db *gorm.DB
}

var (
	instance *Service
	once     sync.Once
)

func New() *Service {
	once.Do(func() {
		cfg := configs.Load()
		if cfg.DatabaseURL == "" {
			log.Fatal("DATABASE_URL is required")
		}

		db, err := gorm.Open(postgres.Open(cfg.DatabaseURL), &gorm.Config{
			Logger: logger.New(
				log.New(os.Stdout, "\r\n", log.LstdFlags),
				logger.Config{
					SlowThreshold:             cfg.DBSlowQueryThreshold,
					LogLevel:                  logger.Warn,
					IgnoreRecordNotFoundError: true,
					Colorful:                  true,
				},
			),
		})
		if err != nil {
			log.Fatalf("failed to connect database: %v", err)
		}

		sqlDB, err := db.DB()
		if err != nil {
			log.Fatalf("failed to access database pool: %v", err)
		}

		sqlDB.SetMaxIdleConns(cfg.DBMaxIdleConns)
		sqlDB.SetMaxOpenConns(cfg.DBMaxOpenConns)
		sqlDB.SetConnMaxLifetime(cfg.DBConnMaxLifetime)
		sqlDB.SetConnMaxIdleTime(cfg.DBConnMaxIdleTime)

		instance = &Service{db: db}
	})

	return instance
}

func (s *Service) DB() *gorm.DB {
	return s.db
}

func (s *Service) Health(ctx context.Context) error {
	sqlDB, err := s.db.DB()
	if err != nil {
		return err
	}
	return sqlDB.PingContext(ctx)
}
