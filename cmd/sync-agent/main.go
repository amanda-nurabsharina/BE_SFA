package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
	_ "github.com/nakagami/firebirdsql"
)

type AgentConfig struct {
	APIURL          string
	AgentKey        string
	DatabaseAlias   string
	FirebirdDSN     string
	XMLOutputDir    string
	IntervalMinutes int
}

type SyncProduct struct {
	SKU       string  `json:"sku"`
	Name      string  `json:"name"`
	Category  string  `json:"category"`
	Unit      string  `json:"unit"`
	SellPrice float64 `json:"sell_price"`
	HPP       float64 `json:"hpp"`
	Stock     int     `json:"stock"`
	MinStock  int     `json:"min_stock"`
}

type SyncKiosk struct {
	Code        string  `json:"code"`
	Name        string  `json:"name"`
	Phone       string  `json:"phone"`
	Address     string  `json:"address"`
	City        string  `json:"city"`
	CreditLimit float64 `json:"credit_limit"`
	ARBalance   float64 `json:"ar_balance"`
}

type SyncVendor struct {
	Code            string  `json:"code"`
	Name            string  `json:"name"`
	VendorType      string  `json:"vendor_type"`
	Phone           string  `json:"phone"`
	City            string  `json:"city"`
	DefaultTermDays int     `json:"default_term_days"`
	APBalance       float64 `json:"ap_balance"`
}

func loadAgentConfig(envPath string) *AgentConfig {
	_ = godotenv.Load(envPath)
	interval, _ := strconv.Atoi(getEnv("SYNC_INTERVAL_MINUTES", "15"))
	if interval <= 0 {
		interval = 15
	}
	return &AgentConfig{
		APIURL:          strings.TrimRight(getEnv("SANTANI_API_URL", "http://localhost:8080"), "/"),
		AgentKey:        getEnv("ACCURATE_AGENT_KEY", "santani-acc5-agent-key-2026"),
		DatabaseAlias:   getEnv("ACCURATE_DB_ALIAS", "PRATAMA"),
		FirebirdDSN:     getEnv("FIREBIRD_DSN", ""),
		XMLOutputDir:    getEnv("XML_OUTPUT_DIR", `C:\SantaniSync`),
		IntervalMinutes: interval,
	}
}

func getEnv(k, fb string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return fb
}

func main() {
	once := flag.Bool("once", false, "Jalankan 1 kali sync lalu keluar")
	envFile := flag.String("env", "agent.env", "Path file konfigurasi agent.env")
	flag.Parse()

	cfg := loadAgentConfig(*envFile)
	log.Printf("=== Santani Accurate 5 Enterprise Sync Agent ===")
	log.Printf("Target API     : %s", cfg.APIURL)
	log.Printf("Database Alias : %s", cfg.DatabaseAlias)
	log.Printf("XML Output Dir : %s", cfg.XMLOutputDir)
	log.Printf("Interval       : %d menit", cfg.IntervalMinutes)

	runCycle := func() {
		// 1. Read-Only Pull from Accurate 5 Firebird DB -> Push to Santani SFA API
		if cfg.FirebirdDSN != "" {
			if err := syncFirebirdToSantani(cfg); err != nil {
				log.Printf("[ERROR] Sync Firebird gagal: %v", err)
			}
		} else {
			log.Printf("[INFO] FIREBIRD_DSN belum diisi di %s — lewati pull Firebird (tetap cek download XML PO).", *envFile)
		}

		// 2. Auto-Download approved POs from Santani SFA -> Accurate 5 NMEXML file
		if err := downloadApprovedPOXML(cfg); err != nil {
			log.Printf("[ERROR] Download XML PO gagal: %v", err)
		}
	}

	runCycle()
	if *once {
		return
	}

	ticker := time.NewTicker(time.Duration(cfg.IntervalMinutes) * time.Minute)
	defer ticker.Stop()
	for range ticker.C {
		runCycle()
	}
}

// syncFirebirdToSantani executes strictly READ-ONLY SELECT queries against Accurate 5 Enterprise Firebird (.gdb).
func syncFirebirdToSantani(cfg *AgentConfig) error {
	log.Printf("[1/2] Menghubungkan READ-ONLY ke Firebird Accurate 5...")
	db, err := sql.Open("firebirdsql", cfg.FirebirdDSN)
	if err != nil {
		return fmt.Errorf("open firebird: %w", err)
	}
	defer db.Close()

	if err := db.Ping(); err != nil {
		return fmt.Errorf("ping firebird (pastikan port 3050 & path .gdb benar): %w", err)
	}

	// Query ITEM (Master Produk, Harga Jual, HPP/Cost, Stok)
	var products []SyncProduct
	rows, err := db.Query(`
		SELECT FIRST 2000
			COALESCE(ITEMNO, ''),
			COALESCE(ITEMDESCRIPTION, ''),
			COALESCE(UNIT1, 'Unit'),
			COALESCE(UNITPRICE, 0),
			COALESCE(COST, 0),
			COALESCE(QUANTITY, 0),
			COALESCE(MINIMUMQTY, 20)
		FROM ITEM
		WHERE COALESCE(SUSPENDED, 0) = 0
	`)
	if err != nil {
		log.Printf("[WARN] Query ITEM: %v", err)
	} else {
		defer rows.Close()
		for rows.Next() {
			var sku, name, unit string
			var sell, hpp, qty, minQty float64
			if err := rows.Scan(&sku, &name, &unit, &sell, &hpp, &qty, &minQty); err == nil && strings.TrimSpace(sku) != "" {
				products = append(products, SyncProduct{
					SKU: strings.TrimSpace(sku), Name: strings.TrimSpace(name),
					Category: "Accurate 5", Unit: strings.TrimSpace(unit),
					SellPrice: sell, HPP: hpp, Stock: int(qty), MinStock: int(minQty),
				})
			}
		}
	}

	// Query PERSONDATA (PERSONTYPE = 0 -> Customer/Kios, PERSONTYPE = 1 -> Vendor/Supplier)
	var kiosks []SyncKiosk
	var vendors []SyncVendor
	pRows, err := db.Query(`
		SELECT FIRST 2000
			COALESCE(PERSONNO, ''),
			COALESCE(NAME, ''),
			COALESCE(PERSONTYPE, 0),
			COALESCE(PHONE, ''),
			COALESCE(ADDRESSLINE1, ''),
			COALESCE(CITY, ''),
			COALESCE(CREDITLIMIT, 0),
			COALESCE(BALANCE, 0)
		FROM PERSONDATA
		WHERE COALESCE(SUSPENDED, 0) = 0
	`)
	if err != nil {
		log.Printf("[WARN] Query PERSONDATA: %v", err)
	} else {
		defer pRows.Close()
		for pRows.Next() {
			var code, name, phone, addr, city string
			var pType int
			var limit, bal float64
			if err := pRows.Scan(&code, &name, &pType, &phone, &addr, &city, &limit, &bal); err == nil && strings.TrimSpace(code) != "" {
				if pType == 0 {
					kiosks = append(kiosks, SyncKiosk{
						Code: strings.TrimSpace(code), Name: strings.TrimSpace(name),
						Phone: strings.TrimSpace(phone), Address: strings.TrimSpace(addr),
						City: strings.TrimSpace(city), CreditLimit: limit, ARBalance: bal,
					})
				} else if pType == 1 {
					vendors = append(vendors, SyncVendor{
						Code: strings.TrimSpace(code), Name: strings.TrimSpace(name),
						VendorType: "supplier", Phone: strings.TrimSpace(phone),
						City: strings.TrimSpace(city), DefaultTermDays: 14, APBalance: bal,
					})
				}
			}
		}
	}

	payload := map[string]interface{}{
		"database_alias": cfg.DatabaseAlias,
		"products":       products,
		"kiosks":         kiosks,
		"vendors":        vendors,
	}
	body, _ := json.Marshal(payload)

	req, err := http.NewRequest("POST", cfg.APIURL+"/api/v1/accurate/agent-push", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Agent-Key", cfg.AgentKey)

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("push to Santani API: %w", err)
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("Santani API HTTP %d: %s", resp.StatusCode, string(respBody))
	}
	log.Printf("[OK] Push ke Santani SFA berhasil: %d produk, %d kios, %d vendor (%s)", len(products), len(kiosks), len(vendors), string(respBody))
	return nil
}

func downloadApprovedPOXML(cfg *AgentConfig) error {
	log.Printf("[2/2] Mengunduh XML Sales Order terbaru untuk Accurate 5...")
	req, err := http.NewRequest("GET", cfg.APIURL+"/api/v1/accurate/agent-export-xml", nil)
	if err != nil {
		return err
	}
	req.Header.Set("X-Agent-Key", cfg.AgentKey)

	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 256))
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(raw))
	}
	xmlData, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}

	if err := os.MkdirAll(cfg.XMLOutputDir, 0o755); err != nil {
		return err
	}
	outPath := filepath.Join(cfg.XMLOutputDir, "PO_Siap_Import.xml")
	if err := os.WriteFile(outPath, xmlData, 0o644); err != nil {
		return err
	}
	log.Printf("[OK] File XML tersimpan di: %s (%d bytes). Siap 1-klik Impor Transaksi di Accurate 5!", outPath, len(xmlData))
	return nil
}
