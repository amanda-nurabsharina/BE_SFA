package handlers

import (
	"encoding/csv"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"santani-sfa-api/internal/models"
	"santani-sfa-api/internal/services/accurate"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type AccurateHandler struct {
	DB *gorm.DB
}

func (h *AccurateHandler) GetConfig(c *gin.Context) {
	var cfg models.AccurateConfig
	if err := h.DB.First(&cfg).Error; err != nil {
		cfg = models.AccurateConfig{Mode: "mock", AutoSyncMinutes: 15, IsConnected: true}
		h.DB.Create(&cfg)
	}
	cfg.HasClientSecret = cfg.ClientSecret != ""
	cfg.HasDesktopPass = cfg.DesktopPassword != ""
	c.JSON(http.StatusOK, gin.H{"data": cfg})
}

func (h *AccurateHandler) UpdateConfig(c *gin.Context) {
	var cfg models.AccurateConfig
	if err := h.DB.First(&cfg).Error; err != nil {
		h.DB.Create(&cfg)
	}
	var req struct {
		Mode            string `json:"mode"`
		CompanyDBName   string `json:"company_db_name"`
		ClientID        string `json:"client_id"`
		ClientSecret    string `json:"client_secret"`
		RedirectURI     string `json:"redirect_uri"`
		Host            string `json:"host"`
		SessionID       string `json:"session_id"`
		AccessToken     string `json:"access_token"`
		RefreshToken    string `json:"refresh_token"`
		FirebirdDSN     string `json:"firebird_dsn"`
		DesktopUsername string `json:"desktop_username"`
		DesktopPassword string `json:"desktop_password"`
		AutoSyncMinutes int    `json:"auto_sync_minutes"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if req.Mode != "" {
		cfg.Mode = req.Mode
	}
	if req.CompanyDBName != "" {
		cfg.CompanyDBName = req.CompanyDBName
	}
	if req.ClientID != "" {
		cfg.ClientID = req.ClientID
	}
	if req.ClientSecret != "" {
		cfg.ClientSecret = req.ClientSecret
	}
	if req.RedirectURI != "" {
		cfg.RedirectURI = req.RedirectURI
	}
	if req.Host != "" {
		cfg.Host = req.Host
	}
	if req.SessionID != "" {
		cfg.SessionID = req.SessionID
	}
	if req.AccessToken != "" {
		cfg.AccessToken = req.AccessToken
	}
	if req.RefreshToken != "" {
		cfg.RefreshToken = req.RefreshToken
	}
	if req.FirebirdDSN != "" {
		cfg.FirebirdDSN = req.FirebirdDSN
	}
	if req.DesktopUsername != "" {
		cfg.DesktopUsername = req.DesktopUsername
	}
	if req.DesktopPassword != "" {
		cfg.DesktopPassword = req.DesktopPassword
	}
	if req.AutoSyncMinutes > 0 {
		cfg.AutoSyncMinutes = req.AutoSyncMinutes
	}
	h.DB.Save(&cfg)

	conn := accurate.NewConnector(cfg.Mode)
	ok, msg := conn.TestConnection(&cfg)
	cfg.IsConnected = ok
	h.DB.Save(&cfg)
	cfg.HasClientSecret = cfg.ClientSecret != ""
	cfg.HasDesktopPass = cfg.DesktopPassword != ""

	recordAudit(h.DB, c, "UPDATE_ACCURATE_CONFIG", "AccurateConfig", cfg.ID, "Mode integrasi diubah ke "+cfg.Mode)
	c.JSON(http.StatusOK, gin.H{"data": cfg, "test_ok": ok, "test_message": msg})
}

func (h *AccurateHandler) TriggerSync(c *gin.Context) {
	var cfg models.AccurateConfig
	h.DB.First(&cfg)
	conn := accurate.NewConnector(cfg.Mode)
	res, err := conn.PullMasterData(h.DB, &cfg)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error(), "result": res})
		return
	}
	recordAudit(h.DB, c, "ACCURATE_SYNC", "Accurate", cfg.Mode, res.Message)
	c.JSON(http.StatusOK, gin.H{"data": res})
}

func (h *AccurateHandler) ListSyncLogs(c *gin.Context) {
	var logs []models.AccurateSyncLog
	h.DB.Order("created_at desc").Limit(100).Find(&logs)
	c.JSON(http.StatusOK, gin.H{"data": logs})
}

// ExportAccurate5XML exports approved/synced Sales Orders as an Accurate 5 Desktop XML import file.
func (h *AccurateHandler) ExportAccurate5XML(c *gin.Context) {
	var orders []models.SalesOrder
	h.DB.Preload("Kiosk").Preload("Items").
		Where("status IN ?", []models.OrderStatus{models.OrderApproved, models.OrderSynced, models.OrderShipped}).
		Order("order_date desc").Find(&orders)

	xmlBytes, err := accurate.GenerateAccurate5XML(orders)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.Header("Content-Disposition", `attachment; filename="santani-sales-orders-accurate5.xml"`)
	c.Data(http.StatusOK, "application/xml; charset=utf-8", xmlBytes)
}

// ImportAccurate5CSV imports master data (products/kiosks/vendors) exported as CSV from Accurate 5 Desktop.
// Products CSV columns: sku,name,category,unit,sell_price,hpp,stock,min_stock
// Kiosks CSV columns: code,name,owner_name,phone,address,city,credit_limit
// Vendors CSV columns: code,name,category,contact_name,phone,address
func (h *AccurateHandler) ImportAccurate5CSV(c *gin.Context) {
	entity := strings.ToLower(strings.TrimSpace(c.PostForm("entity")))
	if entity == "" {
		entity = "products"
	}
	file, err := c.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "File CSV wajib diunggah pada field 'file'"})
		return
	}
	f, err := file.Open()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Gagal membuka file CSV"})
		return
	}
	defer f.Close()

	reader := csv.NewReader(f)
	reader.TrimLeadingSpace = true
	// Skip header row
	if _, err := reader.Read(); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "File CSV kosong atau tidak valid"})
		return
	}

	now := time.Now()
	imported := 0
	for {
		rec, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil || len(rec) < 2 {
			continue
		}
		switch entity {
		case "products":
			sku := strings.TrimSpace(rec[0])
			name := strings.TrimSpace(rec[1])
			if sku == "" || name == "" {
				continue
			}
			cat := colOr(rec, 2, "Pertanian")
			unit := colOr(rec, 3, "Zak")
			sell, _ := strconv.ParseFloat(colOr(rec, 4, "0"), 64)
			hpp, _ := strconv.ParseFloat(colOr(rec, 5, "0"), 64)
			stock, _ := strconv.Atoi(colOr(rec, 6, "0"))
			minStock, _ := strconv.Atoi(colOr(rec, 7, "20"))

			var prod models.Product
			if err := h.DB.Where("sku = ?", sku).First(&prod).Error; err != nil {
				prod = models.Product{
					SKU: sku, Name: name, Category: cat, Unit: unit,
					SellPrice: sell, HPP: hpp, Stock: stock, MinStock: minStock,
					WarehouseID: 1, WarehouseName: "Gudang Pusat Karawang",
					LastSyncedAt: &now, IsActive: true,
				}
				h.DB.Create(&prod)
			} else {
				prod.Name = name
				prod.Category = cat
				prod.Unit = unit
				if sell > 0 {
					prod.SellPrice = sell
				}
				if hpp > 0 {
					prod.HPP = hpp
				}
				prod.Stock = stock
				prod.MinStock = minStock
				prod.LastSyncedAt = &now
				h.DB.Save(&prod)
			}
			imported++

		case "kiosks":
			code := strings.TrimSpace(rec[0])
			name := strings.TrimSpace(rec[1])
			if code == "" || name == "" {
				continue
			}
			limit, _ := strconv.ParseFloat(colOr(rec, 6, "50000000"), 64)
			var k models.Kiosk
			if err := h.DB.Where("code = ?", code).First(&k).Error; err != nil {
				k = models.Kiosk{
					Code: code, Name: name, OwnerName: colOr(rec, 2, ""),
					Phone: colOr(rec, 3, ""), Address: colOr(rec, 4, ""),
					City: colOr(rec, 5, ""), CreditLimit: limit,
					LastSyncedAt: &now, IsActive: true,
				}
				h.DB.Create(&k)
			} else {
				k.Name = name
				k.OwnerName = colOr(rec, 2, k.OwnerName)
				k.Phone = colOr(rec, 3, k.Phone)
				k.Address = colOr(rec, 4, k.Address)
				k.City = colOr(rec, 5, k.City)
				if limit > 0 {
					k.CreditLimit = limit
				}
				k.LastSyncedAt = &now
				h.DB.Save(&k)
			}
			imported++

		case "vendors":
			code := strings.TrimSpace(rec[0])
			name := strings.TrimSpace(rec[1])
			if code == "" || name == "" {
				continue
			}
			var v models.Vendor
			if err := h.DB.Where("code = ?", code).First(&v).Error; err != nil {
				v = models.Vendor{
					Code: code, Name: name, Category: colOr(rec, 2, "Supplier"),
					ContactName: colOr(rec, 3, ""), Phone: colOr(rec, 4, ""),
					Address: colOr(rec, 5, ""), LastSyncedAt: &now, IsActive: true,
				}
				h.DB.Create(&v)
			} else {
				v.Name = name
				v.Category = colOr(rec, 2, v.Category)
				v.ContactName = colOr(rec, 3, v.ContactName)
				v.Phone = colOr(rec, 4, v.Phone)
				v.Address = colOr(rec, 5, v.Address)
				v.LastSyncedAt = &now
				h.DB.Save(&v)
			}
			imported++
		}
	}

	msg := fmt.Sprintf("Import CSV Accurate 5 (%s) berhasil: %d baris diproses.", entity, imported)
	h.DB.Create(&models.AccurateSyncLog{
		AdapterMode: "accurate_5_bridge", Direction: "pull", Entity: entity,
		Status: "success", RecordsCount: imported, Message: msg,
	})
	recordAudit(h.DB, c, "IMPORT_ACCURATE_CSV", entity, imported, msg)
	c.JSON(http.StatusOK, gin.H{"imported": imported, "entity": entity, "message": msg})
}

func colOr(rec []string, idx int, fallback string) string {
	if idx < len(rec) {
		v := strings.TrimSpace(rec[idx])
		if v != "" {
			return v
		}
	}
	return fallback
}
