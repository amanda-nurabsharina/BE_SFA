package handlers

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"santani-sfa-api/internal/config"
	"santani-sfa-api/internal/database"
	"santani-sfa-api/internal/middleware"
	"santani-sfa-api/internal/models"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func setupTestRouter(t *testing.T) (*gin.Engine, *gorm.DB, string) {
	t.Helper()
	gin.SetMode(gin.TestMode)

	db, err := gorm.Open(sqlite.Open("file::memory:?cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite memory: %v", err)
	}
	if err := db.AutoMigrate(
		&models.User{}, &models.Warehouse{}, &models.Product{}, &models.PriceHistory{}, &models.StockMutation{}, &models.Kiosk{},
		&models.Vendor{}, &models.SalesOrder{}, &models.SalesOrderItem{}, &models.OrderPayment{},
		&models.InvoiceAR{}, &models.CashCollection{}, &models.PayableAP{}, &models.PayablePayment{},
		&models.SalesVisit{}, &models.AccurateConfig{}, &models.AccurateSyncLog{},
		&models.AuditLog{}, &models.AppRelease{},
	); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	database.Seed(db)

	cfg := &config.Config{JWTSecret: "test-secret", PublicAPIURL: "http://localhost:8080", StorageLocalDir: t.TempDir()}
	var dir models.User
	db.Where("role = ?", models.RoleDirektur).First(&dir)
	token, _ := middleware.GenerateToken(&dir, cfg.JWTSecret)

	r := gin.New()
	dashH := &DashboardHandler{DB: db}
	orderH := &OrderHandler{DB: db}
	finH := &FinanceHandler{DB: db}
	accH := &AccurateHandler{DB: db}

	auth := r.Group("/api/v1")
	auth.Use(middleware.AuthRequired(cfg.JWTSecret))
	{
		auth.GET("/dashboard/executive", dashH.Executive)
		auth.POST("/orders", orderH.Create)
		auth.POST("/orders/:id/approve", orderH.ApproveAndSync)
		auth.POST("/cash-collections/:id/verify", finH.VerifyDeposit)
		auth.GET("/accurate/export-xml", accH.ExportAccurate5XML)
		auth.POST("/accurate/import-csv", accH.ImportAccurate5CSV)
	}
	return r, db, token
}

func TestExecutiveDashboardAndOrderFlow(t *testing.T) {
	r, db, token := setupTestRouter(t)

	// 1. Check Executive Dashboard seeded KPIs
	req := httptest.NewRequest("GET", "/api/v1/dashboard/executive", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var dashResp struct {
		Data struct {
			OmzetThisMonth     float64 `json:"omzet_this_month"`
			EstGrossProfit     float64 `json:"est_gross_profit"`
			TotalCashHeldAlert float64 `json:"total_cash_held_alert"`
		} `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &dashResp)
	if dashResp.Data.OmzetThisMonth != 101850000 {
		t.Fatalf("expected seeded omzet 101850000, got %.0f", dashResp.Data.OmzetThisMonth)
	}
	if dashResp.Data.TotalCashHeldAlert != 8000000 {
		t.Fatalf("expected cash held alert 8000000, got %.0f", dashResp.Data.TotalCashHeldAlert)
	}

	// 2. Create multi-item PO and verify Snapshot HPP & Approve + Stock Deduction
	var prod models.Product
	db.First(&prod)
	origStock := prod.Stock

	poPayload := `{"kiosk_id":1,"notes":"Test Multi-Item","items":[{"product_id":1,"qty":5},{"product_id":4,"qty":10}]}`
	req2 := httptest.NewRequest("POST", "/api/v1/orders", strings.NewReader(poPayload))
	req2.Header.Set("Authorization", "Bearer "+token)
	req2.Header.Set("Content-Type", "application/json")
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, req2)
	if w2.Code != http.StatusCreated {
		t.Fatalf("create PO failed (%d): %s", w2.Code, w2.Body.String())
	}
	var poResp struct {
		Data models.SalesOrder `json:"data"`
	}
	_ = json.Unmarshal(w2.Body.Bytes(), &poResp)
	if len(poResp.Data.Items) != 2 || poResp.Data.EstimatedProfit <= 0 {
		t.Fatalf("expected 2 items & positive estimated profit, got %+v", poResp.Data)
	}

	// Approve PO
	req3 := httptest.NewRequest("POST", "/api/v1/orders/6/approve", nil)
	req3.Header.Set("Authorization", "Bearer "+token)
	w3 := httptest.NewRecorder()
	r.ServeHTTP(w3, req3)
	if w3.Code != http.StatusOK {
		t.Fatalf("approve PO failed (%d): %s", w3.Code, w3.Body.String())
	}
	db.First(&prod, 1)
	if prod.Stock != origStock-5 {
		t.Fatalf("expected stock %d after approval, got %d", origStock-5, prod.Stock)
	}

	// 3. Test Accurate 5 XML Export
	req4 := httptest.NewRequest("GET", "/api/v1/accurate/export-xml", nil)
	req4.Header.Set("Authorization", "Bearer "+token)
	w4 := httptest.NewRecorder()
	r.ServeHTTP(w4, req4)
	if w4.Code != http.StatusOK || !strings.Contains(w4.Body.String(), "<NMEXML") {
		t.Fatalf("expected NMEXML payload, got %d: %s", w4.Code, w4.Body.String())
	}

	// 4. Test Accurate 5 CSV Import
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("entity", "products")
	fw, _ := mw.CreateFormFile("file", "items.csv")
	_, _ = fw.Write([]byte("sku,name,category,unit,sell_price,hpp,stock,min_stock\nPPK-NEW1,Pupuk KCL Mahkota 50kg,Pupuk,Zak,520000,410000,80,20\n"))
	_ = mw.Close()

	req5 := httptest.NewRequest("POST", "/api/v1/accurate/import-csv", &buf)
	req5.Header.Set("Authorization", "Bearer "+token)
	req5.Header.Set("Content-Type", mw.FormDataContentType())
	w5 := httptest.NewRecorder()
	r.ServeHTTP(w5, req5)
	if w5.Code != http.StatusOK {
		t.Fatalf("CSV import failed (%d): %s", w5.Code, w5.Body.String())
	}
	var imported models.Product
	if err := db.Where("sku = ?", "PPK-NEW1").First(&imported).Error; err != nil {
		t.Fatalf("imported CSV product not found in DB: %v", err)
	}
}
