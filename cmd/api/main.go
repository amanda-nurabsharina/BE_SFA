package main

import (
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"santani-sfa-api/internal/config"
	"santani-sfa-api/internal/database"
	"santani-sfa-api/internal/handlers"
	"santani-sfa-api/internal/middleware"
	"santani-sfa-api/internal/models"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
)

func main() {
	cfg := config.Load()

	// Ensure storage directories exist
	_ = os.MkdirAll(filepath.Join(cfg.StorageLocalDir, "apks"), 0o755)
	_ = os.MkdirAll(filepath.Join(cfg.StorageLocalDir, "uploads"), 0o755)

	db, err := database.Connect(cfg)
	if err != nil {
		log.Fatalf("Failed to connect database: %v", err)
	}
	database.Seed(db)

	if cfg.AppEnv == "production" {
		gin.SetMode(gin.ReleaseMode)
	}

	r := gin.Default()
	r.Use(cors.New(cors.Config{
		AllowOrigins:     cfg.CORSOrigins,
		AllowMethods:     []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Authorization"},
		ExposeHeaders:    []string{"Content-Disposition"},
		AllowCredentials: true,
		MaxAge:           12 * time.Hour,
	}))

	// Static serve uploaded delivery photos (Surat Jalan)
	r.Static("/uploads", filepath.Join(cfg.StorageLocalDir, "uploads"))

	// Health check
	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"status":  "ok",
			"app":     cfg.AppName,
			"db":      cfg.DBDriver,
			"version": "1.0.0",
		})
	})

	authH := &handlers.AuthHandler{DB: db, Cfg: cfg}
	dashH := &handlers.DashboardHandler{DB: db}
	masterH := &handlers.MasterHandler{DB: db}
	orderH := &handlers.OrderHandler{DB: db, Cfg: cfg}
	finH := &handlers.FinanceHandler{DB: db, Cfg: cfg}
	visitH := &handlers.VisitHandler{DB: db}
	accH := &handlers.AccurateHandler{DB: db, Cfg: cfg}
	relH := &handlers.ReleaseHandler{DB: db, Cfg: cfg}
	repH := &handlers.ReportHandler{DB: db}

	api := r.Group("/api/v1")
	{
		// Public Auth, Public APK Download & Accurate 5 Sync Agent (X-Agent-Key)
		api.POST("/auth/login", authH.Login)
		api.POST("/auth/demo-switch", authH.SwitchRoleDemo)
		api.GET("/releases/latest", relH.Latest)
		api.GET("/releases/latest/download", relH.DownloadLatest)
		api.GET("/releases/:id/download", relH.DownloadByID)
		api.POST("/accurate/agent-push", accH.AgentPush)
		api.GET("/accurate/agent-export-xml", accH.AgentExportXML)
		api.GET("/accurate/csv-template/:entity", accH.DownloadCSVTemplate)

		// Protected routes
		auth := api.Group("")
		auth.Use(middleware.AuthRequired(cfg.JWTSecret))
		{
			auth.GET("/auth/me", authH.Me)

			// Dashboards
			auth.GET("/dashboard/executive", dashH.Executive)
			auth.GET("/dashboard/sales", dashH.SalesSummary)

			// Master Data
			auth.GET("/warehouses", masterH.ListWarehouses)
			auth.GET("/products", masterH.ListProducts)
			auth.POST("/products", middleware.RequireRoles(models.RoleDirektur, models.RoleManager, models.RoleAdmin), masterH.CreateProduct)
			auth.PATCH("/products/:id", middleware.RequireRoles(models.RoleDirektur, models.RoleManager, models.RoleAdmin), masterH.UpdateProductStock)
			auth.POST("/products/:id/restock", middleware.RequireRoles(models.RoleDirektur, models.RoleManager, models.RoleAdmin), masterH.RestockProduct)
			auth.POST("/products/:id/pricing", middleware.RequireRoles(models.RoleDirektur, models.RoleAdmin), masterH.UpdateProductPricing)
			auth.GET("/inventory/history", masterH.ListInventoryHistory)

			auth.GET("/kiosks", masterH.ListKiosks)
			auth.POST("/kiosks", masterH.CreateKiosk)
			auth.PUT("/kiosks/:id", masterH.UpdateKiosk)

			auth.GET("/vendors", masterH.ListVendors)
			auth.POST("/vendors", middleware.RequireRoles(models.RoleDirektur, models.RoleManager, models.RoleAdmin), masterH.CreateVendor)
			auth.PUT("/vendors/:id", middleware.RequireRoles(models.RoleDirektur, models.RoleManager, models.RoleAdmin), masterH.UpdateVendor)

			auth.GET("/sales-team", masterH.ListSalesTeam)

			// Orders (PO / Sales Order)
			auth.GET("/orders", orderH.List)
			auth.POST("/orders", orderH.Create)
			auth.POST("/orders/:id/approve", middleware.RequireRoles(models.RoleDirektur, models.RoleManager, models.RoleAdmin), orderH.ApproveAndSync)
			auth.PATCH("/orders/:id/status", middleware.RequireRoles(models.RoleDirektur, models.RoleManager, models.RoleAdmin), orderH.UpdateStatus)
			auth.PATCH("/orders/:id/shipping", orderH.UpdateShippingStatus)
			auth.POST("/orders/:id/payments", orderH.RecordPayment)
			auth.POST("/orders/:id/complete-delivery", orderH.CompleteDelivery)
			auth.POST("/orders/:id/cancel", middleware.RequireRoles(models.RoleDirektur, models.RoleManager, models.RoleAdmin), orderH.CancelOrder)

			// Finance: Penagihan (AR), Setoran Tunai, Hutang Usaha (AP)
			auth.GET("/invoices-ar", finH.ListInvoicesAR)
			auth.GET("/cash-collections", finH.ListCashCollections)
			auth.POST("/cash-collections", finH.CreateCashCollection)
			auth.POST("/cash-collections/batch-verify", middleware.RequireRoles(models.RoleDirektur, models.RoleManager, models.RoleAdmin), finH.BatchVerifyDeposits)
			auth.POST("/cash-collections/:id/verify", middleware.RequireRoles(models.RoleDirektur, models.RoleManager, models.RoleAdmin), finH.VerifyDeposit)

			auth.GET("/payables-ap", finH.ListPayablesAP)
			auth.POST("/payables-ap", middleware.RequireRoles(models.RoleDirektur, models.RoleManager, models.RoleAdmin), finH.CreatePayableAP)
			auth.POST("/payables-ap/:id/approve", middleware.RequireRoles(models.RoleDirektur, models.RoleManager), finH.ApprovePayableAP)
			auth.POST("/payables-ap/:id/payments", middleware.RequireRoles(models.RoleDirektur, models.RoleManager, models.RoleAdmin), finH.RecordPayablePayment)

			// Sales GPS Visits
			auth.GET("/visits", visitH.List)
			auth.POST("/visits/check-in", visitH.CheckIn)

			// Accurate Integration
			auth.GET("/accurate/config", accH.GetConfig)
			auth.PUT("/accurate/config", middleware.RequireRoles(models.RoleDirektur, models.RoleAdmin), accH.UpdateConfig)
			auth.POST("/accurate/sync", middleware.RequireRoles(models.RoleDirektur, models.RoleManager, models.RoleAdmin), accH.TriggerSync)
			auth.POST("/accurate/import-csv", middleware.RequireRoles(models.RoleDirektur, models.RoleAdmin), accH.ImportAccurate5CSV)
			auth.GET("/accurate/logs", accH.ListSyncLogs)
			auth.GET("/accurate/export-xml", accH.ExportAccurate5XML)

			// APK Releases (Admin/Direktur upload)
			auth.GET("/releases", relH.List)
			auth.POST("/releases", middleware.RequireRoles(models.RoleDirektur, models.RoleAdmin), relH.Upload)

			// Users & RBAC
			auth.GET("/users", middleware.RequireRoles(models.RoleDirektur, models.RoleManager, models.RoleAdmin), authH.ListUsers)
			auth.POST("/users", middleware.RequireRoles(models.RoleDirektur, models.RoleAdmin), authH.CreateUser)
			auth.PATCH("/users/:id", middleware.RequireRoles(models.RoleDirektur, models.RoleAdmin), authH.UpdateUser)

			// Audit Logs & Reports
			auth.GET("/audit-logs", repH.ListAuditLogs)
			auth.GET("/reports/sales.csv", repH.ExportSalesCSV)
		}
	}

	log.Printf("[Santani SFA API] Listening on :%s (DB: %s)", cfg.Port, cfg.DBDriver)
	if err := r.Run(":" + cfg.Port); err != nil {
		log.Fatalf("Server error: %v", err)
	}
}
