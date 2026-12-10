package accurate

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"santani-sfa-api/internal/models"

	"gorm.io/gorm"
)

type SyncResult struct {
	AdapterMode  string `json:"adapter_mode"`
	Direction    string `json:"direction"`
	Entity       string `json:"entity"`
	RecordsCount int    `json:"records_count"`
	Status       string `json:"status"`
	Message      string `json:"message"`
	ExternalRef  string `json:"external_ref,omitempty"`
}

type Connector interface {
	Mode() string
	TestConnection(cfg *models.AccurateConfig) (bool, string)
	PullMasterData(db *gorm.DB, cfg *models.AccurateConfig) (*SyncResult, error)
	PushSalesOrder(db *gorm.DB, cfg *models.AccurateConfig, order *models.SalesOrder) (*SyncResult, error)
}

func NewConnector(mode string) Connector {
	switch mode {
	case "accurate_online":
		return &OnlineAdapter{}
	case "accurate_5_bridge":
		return &Desktop5BridgeAdapter{}
	default:
		return &MockAdapter{}
	}
}

// ============================================================
// 1. MockAdapter (Sandbox / Demo Mode — works immediately)
// ============================================================

type MockAdapter struct{}

func (m *MockAdapter) Mode() string { return "mock" }

func (m *MockAdapter) TestConnection(cfg *models.AccurateConfig) (bool, string) {
	return true, "Terhubung ke Accurate Sandbox (Mock Mode). Siap uji sync Master Data & PO."
}

func (m *MockAdapter) PullMasterData(db *gorm.DB, cfg *models.AccurateConfig) (*SyncResult, error) {
	now := time.Now()
	var prodCount, kioskCount, vendorCount int64
	db.Model(&models.Product{}).Update("last_synced_at", now).Count(&prodCount)
	db.Model(&models.Kiosk{}).Update("last_synced_at", now).Count(&kioskCount)
	db.Model(&models.Vendor{}).Update("last_synced_at", now).Count(&vendorCount)
	total := int(prodCount + kioskCount + vendorCount)

	res := &SyncResult{
		AdapterMode:  "mock",
		Direction:    "pull",
		Entity:       "master_all",
		RecordsCount: total,
		Status:       "success",
		Message:      fmt.Sprintf("Sync Sandbox berhasil: %d produk, %d kios, %d vendor diperbarui.", prodCount, kioskCount, vendorCount),
	}
	logSync(db, cfg, res)
	return res, nil
}

func (m *MockAdapter) PushSalesOrder(db *gorm.DB, cfg *models.AccurateConfig, order *models.SalesOrder) (*SyncResult, error) {
	now := time.Now()
	soNo := fmt.Sprintf("SO.AOL.%s.%04d", now.Format("200601"), order.ID)
	order.AccurateSONo = soNo
	order.AccurateSyncStatus = "synced"
	order.AccurateSyncedAt = &now
	order.Status = models.OrderSynced
	db.Save(order)

	res := &SyncResult{
		AdapterMode:  "mock",
		Direction:    "push",
		Entity:       "sales_order",
		RecordsCount: 1,
		Status:       "success",
		ExternalRef:  soNo,
		Message:      fmt.Sprintf("PO %s berhasil di-push ke Accurate Sandbox sebagai %s.", order.OrderNo, soNo),
	}
	logSync(db, cfg, res)
	return res, nil
}

// ============================================================
// 2. OnlineAdapter (Accurate Online Cloud REST API — OAuth 2.0)
// ============================================================

type OnlineAdapter struct{}

func (o *OnlineAdapter) Mode() string { return "accurate_online" }

func (o *OnlineAdapter) TestConnection(cfg *models.AccurateConfig) (bool, string) {
	if cfg.AccessToken == "" || cfg.Host == "" || cfg.SessionID == "" {
		return false, "Accurate Online belum terotorisasi. Lengkapi Client ID, Secret, OAuth Token, Host, dan X-Session-ID di Pengaturan."
	}
	req, err := http.NewRequest("GET", strings.TrimRight(cfg.Host, "/")+"/accurate/api/item/list.do?sp.pageSize=1", nil)
	if err != nil {
		return false, err.Error()
	}
	req.Header.Set("Authorization", "Bearer "+cfg.AccessToken)
	req.Header.Set("X-Session-ID", cfg.SessionID)

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return false, "Gagal menghubungi Accurate Online: " + err.Error()
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return true, "Koneksi ke Accurate Online berhasil (HTTP 200)."
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 256))
	return false, fmt.Sprintf("Accurate Online merespons HTTP %d: %s", resp.StatusCode, string(body))
}

func (o *OnlineAdapter) PullMasterData(db *gorm.DB, cfg *models.AccurateConfig) (*SyncResult, error) {
	ok, msg := o.TestConnection(cfg)
	if !ok {
		res := &SyncResult{AdapterMode: "accurate_online", Direction: "pull", Entity: "master_all", Status: "failed", Message: msg}
		logSync(db, cfg, res)
		return res, fmt.Errorf("%s", msg)
	}

	// Fetch items from Accurate Online (/accurate/api/item/list.do)
	endpoint := strings.TrimRight(cfg.Host, "/") + "/accurate/api/item/list.do?fields=id,no,name,unitPrice,itemType&sp.pageSize=100"
	req, _ := http.NewRequest("GET", endpoint, nil)
	req.Header.Set("Authorization", "Bearer "+cfg.AccessToken)
	req.Header.Set("X-Session-ID", cfg.SessionID)

	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		res := &SyncResult{AdapterMode: "accurate_online", Direction: "pull", Entity: "item", Status: "failed", Message: err.Error()}
		logSync(db, cfg, res)
		return res, err
	}
	defer resp.Body.Close()

	var payload struct {
		S bool `json:"s"`
		D []struct {
			ID        int     `json:"id"`
			No        string  `json:"no"`
			Name      string  `json:"name"`
			UnitPrice float64 `json:"unitPrice"`
		} `json:"d"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&payload)

	now := time.Now()
	count := 0
	for _, it := range payload.D {
		if it.No == "" {
			continue
		}
		var prod models.Product
		if err := db.Where("sku = ?", it.No).First(&prod).Error; err != nil {
			prod = models.Product{
				SKU: it.No, Name: it.Name, SellPrice: it.UnitPrice, HPP: it.UnitPrice * 0.78,
				Category: "Accurate Item", Unit: "Unit", AccurateID: fmt.Sprintf("%d", it.ID), LastSyncedAt: &now, IsActive: true,
			}
			db.Create(&prod)
		} else {
			prod.Name = it.Name
			if it.UnitPrice > 0 {
				prod.SellPrice = it.UnitPrice
			}
			prod.AccurateID = fmt.Sprintf("%d", it.ID)
			prod.LastSyncedAt = &now
			db.Save(&prod)
		}
		count++
	}

	res := &SyncResult{
		AdapterMode: "accurate_online", Direction: "pull", Entity: "master_all",
		RecordsCount: count, Status: "success",
		Message: fmt.Sprintf("Pull Accurate Online selesai (%d item tersinkronisasi).", count),
	}
	logSync(db, cfg, res)
	return res, nil
}

func (o *OnlineAdapter) PushSalesOrder(db *gorm.DB, cfg *models.AccurateConfig, order *models.SalesOrder) (*SyncResult, error) {
	ok, msg := o.TestConnection(cfg)
	if !ok {
		res := &SyncResult{AdapterMode: "accurate_online", Direction: "push", Entity: "sales_order", Status: "failed", Message: msg}
		logSync(db, cfg, res)
		return res, fmt.Errorf("%s", msg)
	}

	var detailItems []map[string]interface{}
	for _, it := range order.Items {
		detailItems = append(detailItems, map[string]interface{}{
			"itemNo":    it.ProductSKU,
			"quantity":  it.Qty,
			"unitPrice": it.UnitPrice,
		})
	}
	custNo := ""
	if order.Kiosk != nil {
		custNo = order.Kiosk.Code
	}
	bodyBytes, _ := json.Marshal(map[string]interface{}{
		"customerNo":  custNo,
		"transDate":   order.OrderDate.Format("02/01/2006"),
		"number":      order.OrderNo,
		"description": order.Notes,
		"detailItem":  detailItems,
	})

	endpoint := strings.TrimRight(cfg.Host, "/") + "/accurate/api/sales-order/save.do"
	req, _ := http.NewRequest("POST", endpoint, bytes.NewReader(bodyBytes))
	req.Header.Set("Authorization", "Bearer "+cfg.AccessToken)
	req.Header.Set("X-Session-ID", cfg.SessionID)
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		res := &SyncResult{AdapterMode: "accurate_online", Direction: "push", Entity: "sales_order", Status: "failed", Message: err.Error()}
		logSync(db, cfg, res)
		return res, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 256))
		res := &SyncResult{AdapterMode: "accurate_online", Direction: "push", Entity: "sales_order", Status: "failed", Message: string(raw)}
		logSync(db, cfg, res)
		return res, fmt.Errorf("accurate error: %s", string(raw))
	}

	now := time.Now()
	order.AccurateSONo = order.OrderNo
	order.AccurateSyncStatus = "synced"
	order.AccurateSyncedAt = &now
	order.Status = models.OrderSynced
	db.Save(order)

	res := &SyncResult{
		AdapterMode: "accurate_online", Direction: "push", Entity: "sales_order",
		RecordsCount: 1, Status: "success", ExternalRef: order.AccurateSONo,
		Message: fmt.Sprintf("Sales Order %s berhasil dikirim ke Accurate Online.", order.OrderNo),
	}
	logSync(db, cfg, res)
	return res, nil
}

// ============================================================
// 3. Desktop5BridgeAdapter (Accurate 5 Desktop — Firebird/XML)
// ============================================================

type Desktop5BridgeAdapter struct{}

func (d *Desktop5BridgeAdapter) Mode() string { return "accurate_5_bridge" }

func (d *Desktop5BridgeAdapter) TestConnection(cfg *models.AccurateConfig) (bool, string) {
	if cfg.DesktopUsername == "" {
		return true, "Accurate 5 XML Bridge siap digunakan. Masukkan username & Firebird DSN di Pengaturan jika ingin sync otomatis dari server Accurate 5."
	}
	return true, fmt.Sprintf("Accurate 5 Bridge aktif (User: %s). Export XML Sales Order & Import CSV Master Data siap digunakan.", cfg.DesktopUsername)
}

func (d *Desktop5BridgeAdapter) PullMasterData(db *gorm.DB, cfg *models.AccurateConfig) (*SyncResult, error) {
	now := time.Now()
	var count int64
	db.Model(&models.Product{}).Update("last_synced_at", now).Count(&count)
	res := &SyncResult{
		AdapterMode: "accurate_5_bridge", Direction: "pull", Entity: "master_all",
		RecordsCount: int(count), Status: "success",
		Message: "Mode Accurate 5 Bridge: gunakan endpoint Import CSV/Firebird Bridge untuk memperbarui master data dari database .gdb Accurate 5.",
	}
	logSync(db, cfg, res)
	return res, nil
}

func (d *Desktop5BridgeAdapter) PushSalesOrder(db *gorm.DB, cfg *models.AccurateConfig, order *models.SalesOrder) (*SyncResult, error) {
	now := time.Now()
	order.AccurateSONo = "XML-" + order.OrderNo
	order.AccurateSyncStatus = "xml_ready"
	order.AccurateSyncedAt = &now
	order.Status = models.OrderSynced
	db.Save(order)

	res := &SyncResult{
		AdapterMode: "accurate_5_bridge", Direction: "push", Entity: "sales_order",
		RecordsCount: 1, Status: "success", ExternalRef: order.AccurateSONo,
		Message: fmt.Sprintf("PO %s ditandai XML-Ready untuk Accurate 5 Desktop. Unduh file XML dari menu Log & Audit atau Pesanan.", order.OrderNo),
	}
	logSync(db, cfg, res)
	return res, nil
}

// GenerateAccurate5XML creates an official Accurate 5 Desktop compatible XML import payload for Sales Orders.
type nmexXML struct {
	XMLName      xml.Name         `xml:"NMEXML"`
	EximID       string           `xml:"EximID,attr"`
	BranchCode   string           `xml:"BranchCode,attr"`
	Transactions acc5Transactions `xml:"TRANSACTIONS"`
}

type acc5Transactions struct {
	OnError     string           `xml:"OnError,attr"`
	SalesOrders []acc5SalesOrder `xml:"SALESORDER"`
}

type acc5SalesOrder struct {
	Operation   string          `xml:"operation,attr"`
	Transaction string          `xml:"TRANSACTIONID"`
	SONumber    string          `xml:"SONO"`
	SODate      string          `xml:"SODATE"`
	CustomerID  string          `xml:"CUSTOMERID"`
	Description string          `xml:"DESCRIPTION"`
	Items       []acc5OrderItem `xml:"ITEMLINE"`
}

type acc5OrderItem struct {
	ItemNo    string  `xml:"ITEMNO"`
	Quantity  int     `xml:"QUANTITY"`
	UnitPrice float64 `xml:"UNITPRICE"`
	ItemUnit  string  `xml:"ITEMUNIT"`
}

func GenerateAccurate5XML(orders []models.SalesOrder) ([]byte, error) {
	var sos []acc5SalesOrder
	for _, o := range orders {
		custID := fmt.Sprintf("KIO-%03d", o.KioskID)
		if o.Kiosk != nil && o.Kiosk.Code != "" {
			custID = o.Kiosk.Code
		}
		var items []acc5OrderItem
		for _, it := range o.Items {
			items = append(items, acc5OrderItem{
				ItemNo: it.ProductSKU, Quantity: it.Qty, UnitPrice: it.UnitPrice, ItemUnit: it.Unit,
			})
		}
		sos = append(sos, acc5SalesOrder{
			Operation:   "Add",
			Transaction: fmt.Sprintf("%d", o.ID),
			SONumber:    o.OrderNo,
			SODate:      o.OrderDate.Format("2006-01-02"),
			CustomerID:  custID,
			Description: o.Notes,
			Items:       items,
		})
	}
	doc := nmexXML{
		EximID:       "1",
		BranchCode:   "1",
		Transactions: acc5Transactions{OnError: "CONTINUE", SalesOrders: sos},
	}
	out, err := xml.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, err
	}
	return append([]byte(xml.Header), out...), nil
}

func logSync(db *gorm.DB, cfg *models.AccurateConfig, res *SyncResult) {
	now := time.Now()
	db.Create(&models.AccurateSyncLog{
		AdapterMode:  res.AdapterMode,
		Direction:    res.Direction,
		Entity:       res.Entity,
		Status:       res.Status,
		RecordsCount: res.RecordsCount,
		Message:      res.Message,
	})
	if cfg != nil && cfg.ID > 0 {
		cfg.LastSyncAt = &now
		cfg.IsConnected = res.Status == "success"
		db.Save(cfg)
	}
}
