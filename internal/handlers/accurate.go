package handlers

import (
	"bufio"
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"santani-sfa-api/internal/config"
	"santani-sfa-api/internal/models"
	"santani-sfa-api/internal/services/accurate"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type AccurateHandler struct {
	DB  *gorm.DB
	Cfg *config.Config
}

func (h *AccurateHandler) GetConfig(c *gin.Context) {
	var cfg models.AccurateConfig
	if err := h.DB.First(&cfg).Error; err != nil {
		cfg = models.AccurateConfig{Mode: "accurate_5_bridge", CompanyDBName: "PRATAMA", AutoSyncMinutes: 15, IsConnected: true}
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

func (h *AccurateHandler) ExportAccurate5XML(c *gin.Context) {
	var orders []models.SalesOrder
	h.DB.Preload("Kiosk").Preload("Items").
		Where("status IN ?", []models.OrderStatus{models.OrderApproved, models.OrderSynced, models.OrderShipped, models.OrderCompleted}).
		Order("order_date desc").Find(&orders)

	xmlBytes, err := accurate.GenerateAccurate5XML(orders)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.Header("Content-Disposition", `attachment; filename="santani-sales-orders-accurate5.xml"`)
	c.Data(http.StatusOK, "application/xml; charset=utf-8", xmlBytes)
}

// AgentExportXML allows the local Accurate 5 Sync Agent to download approved POs as NMEXML using X-Agent-Key.
func (h *AccurateHandler) AgentExportXML(c *gin.Context) {
	if !h.checkAgentKey(c) {
		return
	}
	h.ExportAccurate5XML(c)
}

// AgentPush receives automated Read-Only Firebird sync batches from santani-accurate-agent.exe on the client's server.
func (h *AccurateHandler) AgentPush(c *gin.Context) {
	if !h.checkAgentKey(c) {
		return
	}
	var payload struct {
		DatabaseAlias string `json:"database_alias"`
		Products      []struct {
			SKU       string  `json:"sku"`
			Name      string  `json:"name"`
			Category  string  `json:"category"`
			Unit      string  `json:"unit"`
			SellPrice float64 `json:"sell_price"`
			HPP       float64 `json:"hpp"`
			Stock     int     `json:"stock"`
			MinStock  int     `json:"min_stock"`
		} `json:"products"`
		Kiosks []struct {
			Code        string  `json:"code"`
			Name        string  `json:"name"`
			OwnerName   string  `json:"owner_name"`
			Phone       string  `json:"phone"`
			Address     string  `json:"address"`
			City        string  `json:"city"`
			CreditLimit float64 `json:"credit_limit"`
			ARBalance   float64 `json:"ar_balance"`
		} `json:"kiosks"`
		Vendors []struct {
			Code            string  `json:"code"`
			Name            string  `json:"name"`
			VendorType      string  `json:"vendor_type"`
			Category        string  `json:"category"`
			ContactName     string  `json:"contact_name"`
			Phone           string  `json:"phone"`
			City            string  `json:"city"`
			DefaultTermDays int     `json:"default_term_days"`
			APBalance       float64 `json:"ap_balance"`
		} `json:"vendors"`
	}
	if err := c.ShouldBindJSON(&payload); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	now := time.Now()
	pCount, kCount, vCount := 0, 0, 0

	for _, it := range payload.Products {
		if strings.TrimSpace(it.SKU) == "" || strings.TrimSpace(it.Name) == "" {
			continue
		}
		var prod models.Product
		if err := h.DB.Where("sku = ?", it.SKU).First(&prod).Error; err != nil {
			prod = models.Product{
				SKU: it.SKU, Name: it.Name, Category: defaultStr(it.Category, "Pertanian"),
				Unit: defaultStr(it.Unit, "Unit"), SellPrice: it.SellPrice, HPP: it.HPP,
				Stock: it.Stock, MinStock: maxInt(it.MinStock, 20), WarehouseID: 1,
				WarehouseName: "Gudang Accurate (" + defaultStr(payload.DatabaseAlias, "PRATAMA") + ")",
				LastSyncedAt:  &now, IsActive: true,
			}
			h.DB.Create(&prod)
		} else {
			prod.Name = it.Name
			if it.Category != "" {
				prod.Category = it.Category
			}
			if it.Unit != "" {
				prod.Unit = it.Unit
			}
			if it.SellPrice > 0 {
				prod.SellPrice = it.SellPrice
			}
			if it.HPP > 0 {
				prod.HPP = it.HPP
			}
			prod.Stock = it.Stock
			prod.LastSyncedAt = &now
			h.DB.Save(&prod)
		}
		pCount++
	}

	for _, it := range payload.Kiosks {
		if strings.TrimSpace(it.Code) == "" || strings.TrimSpace(it.Name) == "" {
			continue
		}
		var k models.Kiosk
		if err := h.DB.Where("code = ?", it.Code).First(&k).Error; err != nil {
			k = models.Kiosk{
				Code: it.Code, Name: it.Name, OwnerName: it.OwnerName, Phone: it.Phone,
				Address: it.Address, City: it.City, CreditLimit: it.CreditLimit, ARBalance: it.ARBalance,
				LastSyncedAt: &now, IsActive: true,
			}
			h.DB.Create(&k)
		} else {
			k.Name = it.Name
			if it.Phone != "" {
				k.Phone = it.Phone
			}
			if it.Address != "" {
				k.Address = it.Address
			}
			if it.City != "" {
				k.City = it.City
			}
			if it.CreditLimit > 0 {
				k.CreditLimit = it.CreditLimit
			}
			k.ARBalance = it.ARBalance
			k.LastSyncedAt = &now
			h.DB.Save(&k)
		}
		kCount++
	}

	for _, it := range payload.Vendors {
		if strings.TrimSpace(it.Code) == "" || strings.TrimSpace(it.Name) == "" {
			continue
		}
		var v models.Vendor
		if err := h.DB.Where("code = ?", it.Code).First(&v).Error; err != nil {
			v = models.Vendor{
				Code: it.Code, Name: it.Name, VendorType: defaultStr(it.VendorType, "supplier"),
				Category: defaultStr(it.Category, "Supplier"), ContactName: it.ContactName,
				Phone: it.Phone, City: it.City, DefaultTermDays: maxInt(it.DefaultTermDays, 14),
				APBalance: it.APBalance, LastSyncedAt: &now, IsActive: true,
			}
			h.DB.Create(&v)
		} else {
			v.Name = it.Name
			if it.Phone != "" {
				v.Phone = it.Phone
			}
			v.APBalance = it.APBalance
			v.LastSyncedAt = &now
			h.DB.Save(&v)
		}
		vCount++
	}

	total := pCount + kCount + vCount
	msg := fmt.Sprintf("Sync Agent Accurate 5 (%s): %d produk, %d kios, %d vendor diperbarui.", defaultStr(payload.DatabaseAlias, "PRATAMA"), pCount, kCount, vCount)
	h.DB.Create(&models.AccurateSyncLog{
		AdapterMode: "accurate_5_bridge", Direction: "pull", Entity: "agent_batch",
		Status: "success", RecordsCount: total, Message: msg,
	})
	var accCfg models.AccurateConfig
	if err := h.DB.First(&accCfg).Error; err == nil {
		accCfg.Mode = "accurate_5_bridge"
		accCfg.CompanyDBName = defaultStr(payload.DatabaseAlias, accCfg.CompanyDBName)
		accCfg.IsConnected = true
		accCfg.LastSyncAt = &now
		h.DB.Save(&accCfg)
	}

	c.JSON(http.StatusOK, gin.H{"status": "ok", "products": pCount, "kiosks": kCount, "vendors": vCount, "message": msg})
}

// DownloadCSVTemplate serves ready-to-fill CSV templates for manual import from Accurate 5 Desktop Excel exports.
func (h *AccurateHandler) DownloadCSVTemplate(c *gin.Context) {
	entity := strings.ToLower(c.Param("entity"))
	templates := map[string]string{
		"products":    "sku,name,category,unit,sell_price,hpp,stock,min_stock\nSNT-PPK-001,Pupuk NPK Mutiara 50kg,Pupuk,Zak,485000,375000,120,30\n",
		"kiosks":      "code,name,owner_name,phone,address,city,area,credit_limit,ar_balance\nKIO-101,UD Tani Sejahtera,Bpk. Hendra,08123456789,Jl. Raya Pantura No 10,Karawang,Jawa Barat,80000000,15000000\n",
		"vendors":     "code,name,vendor_type,category,contact_name,phone,city,default_term_days,bank_account\nSUP-101,PT Pupuk Nusantara,supplier,Pabrik Pupuk,Ibu Rina,0215551234,Cikande,30,BCA 1234567890 a.n. PT Pupuk Nusantara\n",
		"invoices_ar": "invoice_no,kiosk_code,invoice_date,due_date,amount,paid_amount\nINV-ACC-001,KIO-001,2026-12-01,2026-12-15,25000000,10000000\n",
		"payables_ap": "bill_no,vendor_code,vendor_type,due_date,amount,paid_amount,reference_text\nAP-ACC-001,SUP-001,supplier,2026-12-20,32000000,0,Faktur Pembelian Accurate 5\n",
	}
	csvData, ok := templates[entity]
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Entity template tidak dikenal (products|kiosks|vendors|invoices_ar|payables_ap)"})
		return
	}
	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="template-accurate5-%s.csv"`, entity))
	c.Data(http.StatusOK, "text/csv; charset=utf-8", []byte(csvData))
}

// ImportAccurate5CSV imports master/finance data exported as CSV from Accurate 5 Desktop (supports ',' and ';' delimiters).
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

	rawBytes, err := io.ReadAll(f)
	if err != nil || len(rawBytes) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "File CSV kosong"})
		return
	}
	// Strip UTF-8 BOM if exported from Excel
	rawBytes = bytes.TrimPrefix(rawBytes, []byte{0xEF, 0xBB, 0xBF})

	// Auto-detect delimiter (',' vs ';' from Indonesian Excel)
	scanner := bufio.NewScanner(bytes.NewReader(rawBytes))
	comma := ','
	if scanner.Scan() {
		firstLine := scanner.Text()
		if strings.Count(firstLine, ";") > strings.Count(firstLine, ",") {
			comma = ';'
		}
	}

	reader := csv.NewReader(bytes.NewReader(rawBytes))
	reader.Comma = comma
	reader.TrimLeadingSpace = true
	reader.FieldsPerRecord = -1

	// Skip header row
	if _, err := reader.Read(); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Header CSV tidak valid"})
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
			sell := parseMoney(colOr(rec, 4, "0"))
			hpp := parseMoney(colOr(rec, 5, "0"))
			stock, _ := strconv.Atoi(cleanInt(colOr(rec, 6, "0")))
			minStock, _ := strconv.Atoi(cleanInt(colOr(rec, 7, "20")))

			var prod models.Product
			if err := h.DB.Where("sku = ?", sku).First(&prod).Error; err != nil {
				prod = models.Product{
					SKU: sku, Name: name, Category: cat, Unit: unit,
					SellPrice: sell, HPP: hpp, Stock: stock, MinStock: maxInt(minStock, 10),
					WarehouseID: 1, WarehouseName: "Gudang Accurate 5",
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
				if minStock > 0 {
					prod.MinStock = minStock
				}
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
			limit := parseMoney(colOr(rec, 7, colOr(rec, 6, "50000000")))
			arBal := parseMoney(colOr(rec, 8, "0"))
			var k models.Kiosk
			if err := h.DB.Where("code = ?", code).First(&k).Error; err != nil {
				k = models.Kiosk{
					Code: code, Name: name, OwnerName: colOr(rec, 2, ""),
					Phone: colOr(rec, 3, ""), Address: colOr(rec, 4, ""),
					City: colOr(rec, 5, ""), Area: colOr(rec, 6, ""),
					CreditLimit: limit, ARBalance: arBal, LastSyncedAt: &now, IsActive: true,
				}
				h.DB.Create(&k)
			} else {
				k.Name = name
				k.OwnerName = colOr(rec, 2, k.OwnerName)
				k.Phone = colOr(rec, 3, k.Phone)
				k.Address = colOr(rec, 4, k.Address)
				k.City = colOr(rec, 5, k.City)
				k.Area = colOr(rec, 6, k.Area)
				if limit > 0 {
					k.CreditLimit = limit
				}
				k.ARBalance = arBal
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
			term, _ := strconv.Atoi(cleanInt(colOr(rec, 7, "14")))
			var v models.Vendor
			if err := h.DB.Where("code = ?", code).First(&v).Error; err != nil {
				v = models.Vendor{
					Code: code, Name: name, VendorType: strings.ToLower(colOr(rec, 2, "supplier")),
					Category: colOr(rec, 3, "Supplier"), ContactName: colOr(rec, 4, ""),
					Phone: colOr(rec, 5, ""), City: colOr(rec, 6, ""),
					DefaultTermDays: maxInt(term, 14), BankAccount: colOr(rec, 8, ""),
					LastSyncedAt: &now, IsActive: true,
				}
				h.DB.Create(&v)
			} else {
				v.Name = name
				v.VendorType = strings.ToLower(colOr(rec, 2, v.VendorType))
				v.Category = colOr(rec, 3, v.Category)
				v.ContactName = colOr(rec, 4, v.ContactName)
				v.Phone = colOr(rec, 5, v.Phone)
				v.City = colOr(rec, 6, v.City)
				if term > 0 {
					v.DefaultTermDays = term
				}
				v.BankAccount = colOr(rec, 8, v.BankAccount)
				v.LastSyncedAt = &now
				h.DB.Save(&v)
			}
			imported++

		case "invoices_ar":
			invNo := strings.TrimSpace(rec[0])
			kioskCode := strings.TrimSpace(rec[1])
			if invNo == "" {
				continue
			}
			var k models.Kiosk
			if err := h.DB.Where("code = ?", kioskCode).First(&k).Error; err != nil {
				h.DB.First(&k)
			}
			invDate := parseDateFlex(colOr(rec, 2, ""), now)
			dueDate := parseDateFlex(colOr(rec, 3, ""), invDate.AddDate(0, 0, 14))
			amt := parseMoney(colOr(rec, 4, "0"))
			paid := parseMoney(colOr(rec, 5, "0"))
			rem := amt - paid
			if rem < 0 {
				rem = 0
			}
			st := "unpaid"
			if rem == 0 {
				st = "paid"
			} else if dueDate.Before(now) {
				st = "overdue"
			} else if paid > 0 {
				st = "partial"
			}
			var inv models.InvoiceAR
			if err := h.DB.Where("invoice_no = ?", invNo).First(&inv).Error; err != nil {
				inv = models.InvoiceAR{
					InvoiceNo: invNo, KioskID: k.ID, InvoiceDate: invDate, DueDate: dueDate,
					Amount: amt, PaidAmount: paid, Remaining: rem, Status: st, AccurateInvID: invNo,
				}
				h.DB.Create(&inv)
			} else {
				inv.Amount = amt
				inv.PaidAmount = paid
				inv.Remaining = rem
				inv.Status = st
				h.DB.Save(&inv)
			}
			imported++

		case "payables_ap":
			billNo := strings.TrimSpace(rec[0])
			vendCode := strings.TrimSpace(rec[1])
			if billNo == "" {
				continue
			}
			var v models.Vendor
			if err := h.DB.Where("code = ?", vendCode).First(&v).Error; err != nil {
				h.DB.First(&v)
			}
			vType := strings.ToLower(colOr(rec, 2, "supplier"))
			dueDate := parseDateFlex(colOr(rec, 3, ""), now.AddDate(0, 0, 14))
			amt := parseMoney(colOr(rec, 4, "0"))
			paid := parseMoney(colOr(rec, 5, "0"))
			rem := amt - paid
			if rem < 0 {
				rem = 0
			}
			st := "belum_lunas"
			if rem == 0 {
				st = "lunas"
			} else if paid > 0 {
				st = "parsial"
			}
			approval := "auto"
			if amt > 10000000 {
				approval = "pending"
			}
			var ap models.PayableAP
			if err := h.DB.Where("bill_no = ?", billNo).First(&ap).Error; err != nil {
				ap = models.PayableAP{
					BillNo: billNo, VendorID: v.ID, VendorType: vType, SourceLabel: "Import CSV Accurate 5",
					ReferenceText: colOr(rec, 6, ""), BillDate: now, DueDate: dueDate,
					Amount: amt, PaidAmount: paid, Remaining: rem, Status: st, ApprovalStatus: approval,
				}
				h.DB.Create(&ap)
			} else {
				ap.Amount = amt
				ap.PaidAmount = paid
				ap.Remaining = rem
				ap.Status = st
				h.DB.Save(&ap)
			}
			imported++
		}
	}

	msg := fmt.Sprintf("Import Manual CSV Accurate 5 (%s) berhasil: %d baris diproses.", entity, imported)
	h.DB.Create(&models.AccurateSyncLog{
		AdapterMode: "accurate_5_bridge", Direction: "pull", Entity: entity,
		Status: "success", RecordsCount: imported, Message: msg,
	})
	recordAudit(h.DB, c, "IMPORT_ACCURATE_CSV", entity, imported, msg)
	c.JSON(http.StatusOK, gin.H{"imported": imported, "entity": entity, "message": msg})
}

func (h *AccurateHandler) checkAgentKey(c *gin.Context) bool {
	expected := "santani-acc5-agent-key-2026"
	if h.Cfg != nil && h.Cfg.AccurateAgentKey != "" {
		expected = h.Cfg.AccurateAgentKey
	}
	if c.GetHeader("X-Agent-Key") != expected {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "X-Agent-Key tidak valid"})
		return false
	}
	return true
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

func defaultStr(s, fb string) string {
	if strings.TrimSpace(s) == "" {
		return fb
	}
	return s
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func parseMoney(s string) float64 {
	clean := strings.ReplaceAll(strings.TrimSpace(s), "Rp", "")
	clean = strings.ReplaceAll(clean, " ", "")
	// Handle Indonesian format 1.500.000 -> 1500000
	if strings.Count(clean, ".") > 1 {
		clean = strings.ReplaceAll(clean, ".", "")
	}
	clean = strings.ReplaceAll(clean, ",", "")
	v, _ := strconv.ParseFloat(clean, 64)
	return v
}

func cleanInt(s string) string {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, ".", "")
	s = strings.ReplaceAll(s, ",", "")
	return s
}

func parseDateFlex(s string, fallback time.Time) time.Time {
	s = strings.TrimSpace(s)
	for _, layout := range []string{"2006-01-02", "02/01/2006", "02-01-2006", "2/1/2006"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t
		}
	}
	return fallback
}
