package database

import (
	"fmt"
	"log"
	"os"
	"path/filepath"

	"santani-sfa-api/internal/config"
	"santani-sfa-api/internal/models"

	"github.com/glebarez/sqlite"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func Connect(cfg *config.Config) (*gorm.DB, error) {
	var dialector gorm.Dialector

	if cfg.DBDriver == "postgres" {
		dsn := fmt.Sprintf(
			"host=%s user=%s password=%s dbname=%s port=%s sslmode=%s TimeZone=Asia/Jakarta",
			cfg.DBHost, cfg.DBUser, cfg.DBPassword, cfg.DBName, cfg.DBPort, cfg.DBSSLMode,
		)
		dialector = postgres.Open(dsn)
		log.Printf("[DB] Connecting to PostgreSQL %s:%s/%s", cfg.DBHost, cfg.DBPort, cfg.DBName)
	} else {
		dir := filepath.Dir(cfg.DBSQLitePath)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("create sqlite dir: %w", err)
		}
		dialector = sqlite.Open(cfg.DBSQLitePath)
		log.Printf("[DB] Running Local Dev Mode with pure-Go SQLite: %s", cfg.DBSQLitePath)
	}

	db, err := gorm.Open(dialector, &gorm.Config{
		Logger: logger.Default.LogMode(logger.Warn),
	})
	if err != nil {
		return nil, err
	}

	if err := db.AutoMigrate(
		&models.User{},
		&models.Warehouse{},
		&models.Product{},
		&models.PriceHistory{},
		&models.StockMutation{},
		&models.Kiosk{},
		&models.Vendor{},
		&models.SalesOrder{},
		&models.SalesOrderItem{},
		&models.OrderPayment{},
		&models.InvoiceAR{},
		&models.CashCollection{},
		&models.PayableAP{},
		&models.PayablePayment{},
		&models.SalesVisit{},
		&models.AccurateConfig{},
		&models.AccurateSyncLog{},
		&models.AuditLog{},
		&models.AppRelease{},
	); err != nil {
		return nil, fmt.Errorf("auto migrate: %w", err)
	}

	return db, nil
}
