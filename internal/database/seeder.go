package database

import (
	"log"
	"time"

	"santani-sfa-api/internal/models"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

func Seed(db *gorm.DB) {
	var userCount int64
	db.Model(&models.User{}).Count(&userCount)
	if userCount > 0 {
		return
	}
	log.Println("[DB] Seeding PT Santani Agro Perkasa demo dataset...")

	hash, _ := bcrypt.GenerateFromPassword([]byte("santani123"), bcrypt.DefaultCost)
	pw := string(hash)

	users := []models.User{
		{Name: "Hendra Wijaya (Direktur)", Email: "direktur@santani.co.id", Phone: "0811-2233-4401", PasswordHash: pw, Role: models.RoleDirektur, Region: "Nasional", MonthlyTarget: 0, IsActive: true},
		{Name: "Rina Kartika (Manager)", Email: "manager@santani.co.id", Phone: "0811-2233-4402", PasswordHash: pw, Role: models.RoleManager, Region: "Jawa Barat & Tengah", MonthlyTarget: 0, IsActive: true},
		{Name: "Budi Santoso", Email: "budi.sales@santani.co.id", Phone: "0812-8800-1001", PasswordHash: pw, Role: models.RoleSales, Region: "Subang & Indramayu", MonthlyTarget: 120000000, IsActive: true},
		{Name: "Agus Pratama", Email: "agus.sales@santani.co.id", Phone: "0812-8800-1002", PasswordHash: pw, Role: models.RoleSales, Region: "Karawang & Bekasi", MonthlyTarget: 105000000, IsActive: true},
		{Name: "Dewi Lestari", Email: "dewi.sales@santani.co.id", Phone: "0812-8800-1003", PasswordHash: pw, Role: models.RoleSales, Region: "Cirebon & Majalengka", MonthlyTarget: 90000000, IsActive: true},
		{Name: "Siti Aminah (Admin Gudang)", Email: "admin@santani.co.id", Phone: "0811-2233-4405", PasswordHash: pw, Role: models.RoleAdmin, Region: "Gudang Pusat", MonthlyTarget: 0, IsActive: true},
	}
	db.Create(&users)

	budiID := users[2].ID
	agusID := users[3].ID
	dewiID := users[4].ID
	direkturID := users[0].ID

	warehouses := []models.Warehouse{
		{Code: "GDG-PST", Name: "Gudang Pusat Karawang", Address: "Jl. Industri Agro No. 18, Karawang", AccurateID: "WH-001", IsActive: true},
		{Code: "GDG-CRB", Name: "Gudang Cabang Cirebon", Address: "Jl. Bypass Pantura KM 12, Cirebon", AccurateID: "WH-002", IsActive: true},
	}
	db.Create(&warehouses)

	now := time.Now()
	products := []models.Product{
		{SKU: "PPK-NPK16", Name: "Pupuk NPK Mutiara 16-16-16 (50kg)", Category: "Pupuk", Unit: "Zak", SellPrice: 785000, HPP: 600000, Stock: 145, MinStock: 40, WarehouseID: warehouses[0].ID, WarehouseName: warehouses[0].Name, AccurateID: "ITM-001", LastSyncedAt: &now, IsActive: true},
		{SKU: "PPK-UREA50", Name: "Pupuk Urea Prill Non-Subsidi (50kg)", Category: "Pupuk", Unit: "Zak", SellPrice: 410000, HPP: 315000, Stock: 12, MinStock: 30, WarehouseID: warehouses[0].ID, WarehouseName: warehouses[0].Name, AccurateID: "ITM-002", LastSyncedAt: &now, IsActive: true},
		{SKU: "HRB-RND1L", Name: "Herbisida Roundup 486 SL (1 Liter)", Category: "Pestisida", Unit: "Botol", SellPrice: 115000, HPP: 86000, Stock: 8, MinStock: 25, WarehouseID: warehouses[0].ID, WarehouseName: warehouses[0].Name, AccurateID: "ITM-003", LastSyncedAt: &now, IsActive: true},
		{SKU: "BNH-INP32", Name: "Benih Padi Unggul Inpari 32 (5kg)", Category: "Benih", Unit: "Pack", SellPrice: 82000, HPP: 61000, Stock: 220, MinStock: 50, WarehouseID: warehouses[1].ID, WarehouseName: warehouses[1].Name, AccurateID: "ITM-004", LastSyncedAt: &now, IsActive: true},
		{SKU: "FNG-AMS250", Name: "Fungisida Amistartop 325 SC (250ml)", Category: "Pestisida", Unit: "Botol", SellPrice: 245000, HPP: 185000, Stock: 9, MinStock: 20, WarehouseID: warehouses[1].ID, WarehouseName: warehouses[1].Name, AccurateID: "ITM-005", LastSyncedAt: &now, IsActive: true},
		{SKU: "INS-VRT100", Name: "Insektisida Virtako 300 SC (100ml)", Category: "Pestisida", Unit: "Botol", SellPrice: 195000, HPP: 148000, Stock: 96, MinStock: 25, WarehouseID: warehouses[0].ID, WarehouseName: warehouses[0].Name, AccurateID: "ITM-006", LastSyncedAt: &now, IsActive: true},
	}
	db.Create(&products)

	// Seed PriceHistory & StockMutation so Riwayat Harga & HPP + Log Mutasi Stok look rich immediately
	db.Create(&[]models.PriceHistory{
		{ProductID: products[0].ID, ProductSKU: products[0].SKU, ProductName: products[0].Name, Source: "Atur Harga", OldSellPrice: 760000, NewSellPrice: products[0].SellPrice, OldHPP: 585000, NewHPP: products[0].HPP, MarginPct: 23.6, ActorName: "Direktur (Super Admin)", Notes: "Penyesuaian HPP pabrik Cikande Batch #Nov-01 dan tarif jual Q4.", CreatedAt: now.AddDate(0, 0, -18)},
		{ProductID: products[2].ID, ProductSKU: products[2].SKU, ProductName: products[2].Name, Source: "Atur Harga", OldSellPrice: 108000, NewSellPrice: products[2].SellPrice, OldHPP: 86000, NewHPP: products[2].HPP, MarginPct: 25.2, ActorName: "Direktur (Super Admin)", Notes: "Penyesuaian harga jual herbisida menjelang musim tanam.", CreatedAt: now.AddDate(0, 0, -11)},
		{ProductID: products[4].ID, ProductSKU: products[4].SKU, ProductName: products[4].Name, Source: "Restock Gudang", OldSellPrice: products[4].SellPrice, NewSellPrice: products[4].SellPrice, OldHPP: 175000, NewHPP: products[4].HPP, MarginPct: 24.5, ActorName: "Admin Operasional", Notes: "Update HPP bahan aktif sesuai faktur batch #Nov-02.", CreatedAt: now.AddDate(0, 0, -7)},
	})
	db.Create(&[]models.StockMutation{
		{ProductID: products[0].ID, ProductSKU: products[0].SKU, ProductName: products[0].Name, MutationType: "restock", QtyChange: 80, StockBefore: 65, StockAfter: 145, BatchHPP: products[0].HPP, ReferenceNo: "DO Pabrik Cikande #Nov-01", ActorName: "Admin Operasional", CreatedAt: now.AddDate(0, 0, -14)},
		{ProductID: products[3].ID, ProductSKU: products[3].SKU, ProductName: products[3].Name, MutationType: "restock", QtyChange: 100, StockBefore: 120, StockAfter: 220, BatchHPP: products[3].HPP, ReferenceNo: "DO Benih Subang #Nov-08", ActorName: "Admin Operasional", CreatedAt: now.AddDate(0, 0, -9)},
	})

	kiosks := []models.Kiosk{
		{Code: "KIO-001", Name: "UD Tani Makmur Sejahtera", OwnerName: "H. Dedi Kurniawan", Phone: "0812-9001-2231", Address: "Jl. Raya Cilamaya No. 48, Karawang", City: "Karawang", Area: "Banten & Jawa Barat", CreditLimit: 80000000, ARBalance: 27100000, Latitude: -6.2654, Longitude: 107.5582, AssignedSales: budiID, AccurateID: "CUST-001", LastSyncedAt: &now, IsActive: true},
		{Code: "KIO-002", Name: "Kios Sumber Pangan Cikande", OwnerName: "Ibu Yanti", Phone: "0815-1182-7740", Address: "Jl. Raya Serang KM 26, Cikande", City: "Serang", Area: "Banten & Jawa Barat", CreditLimit: 60000000, ARBalance: 17600000, Latitude: -6.1972, Longitude: 106.3694, AssignedSales: agusID, AccurateID: "CUST-002", LastSyncedAt: &now, IsActive: true},
		{Code: "KIO-003", Name: "CV Agro Subur Brebes", OwnerName: "Pak Slamet Riyadi", Phone: "0813-9114-5022", Address: "Jl. Pantura Bulakamba No. 19, Brebes", City: "Brebes", Area: "Jawa Tengah", CreditLimit: 90000000, ARBalance: 22150000, Latitude: -6.8732, Longitude: 108.9675, AssignedSales: dewiID, AccurateID: "CUST-003", LastSyncedAt: &now, IsActive: true},
		{Code: "KIO-004", Name: "Toko Tani Mulia Magelang", OwnerName: "Pak Hendro", Phone: "0812-2700-6619", Address: "Jl. Raya Muntilan No. 102, Magelang", City: "Magelang", Area: "Jawa Tengah", CreditLimit: 55000000, ARBalance: 0, Latitude: -7.5812, Longitude: 110.2914, AssignedSales: budiID, AccurateID: "CUST-004", LastSyncedAt: &now, IsActive: true},
		{Code: "KIO-005", Name: "UD Sinar Panen Metro", OwnerName: "Pak Wahyu Wijaya", Phone: "0852-6902-4411", Address: "Jl. Proklamator Raya No. 74, Bandarjaya", City: "Lampung Tengah", Area: "Lampung & Sumsel", CreditLimit: 100000000, ARBalance: 0, Latitude: -4.9381, Longitude: 105.2145, AssignedSales: agusID, AccurateID: "CUST-005", LastSyncedAt: &now, IsActive: true},
	}
	db.Create(&kiosks)

	vendors := []models.Vendor{
		{Code: "SUP-001", Name: "PT Petrokimia Agro Utama", VendorType: "supplier", Category: "Pabrik Pupuk NPK", ContactName: "Bpk. Hendra Gunawan", Phone: "0811-2240-901", City: "Gresik / Cikande", Address: "Kawasan Industri Gresik", DefaultTermDays: 30, BankAccount: "BCA 284-0192-881 a.n. PT Petrokimia Agro Utama", Notes: "Supplier utama pupuk NPK & Urea non-subsidi.", APBalance: 25000000, AccurateID: "VEND-001", LastSyncedAt: &now, IsActive: true},
		{Code: "SUP-002", Name: "PT Formulasi Kimia Nusantara", VendorType: "supplier", Category: "Bahan Aktif Fungisida & Insektisida", ContactName: "Ibu Ratna Sari", Phone: "0812-8831-4402", City: "Cikarang", Address: "Cikarang Industrial Estate", DefaultTermDays: 30, BankAccount: "Mandiri 133-00-0918274-5 a.n. PT Formulasi Kimia Nusantara", Notes: "Pemasok bahan aktif pestisida pertanian.", APBalance: 28500000, AccurateID: "VEND-002", LastSyncedAt: &now, IsActive: true},
		{Code: "SUP-003", Name: "CV Kemasan Prima Banten", VendorType: "supplier", Category: "Kemasan Botol HDPE & Karton", ContactName: "Bpk. Dedi Kurniawan", Phone: "0813-9902-7731", City: "Serang", Address: "Serang, Banten", DefaultTermDays: 14, BankAccount: "BRI 0341-01-004512-30-9 a.n. CV Kemasan Prima Banten", Notes: "Pengadaan botol HDPE 500 ml, 1 liter, label, dan karton luar.", APBalance: 7800000, AccurateID: "VEND-003", LastSyncedAt: &now, IsActive: true},
		{Code: "EKS-001", Name: "PT Lintas Cargo Nusantara", VendorType: "ekspedisi", Category: "Ekspedisi Darat Jawa", ContactName: "Bpk. Slamet Riyadi", Phone: "0813-2510-8834", City: "Tangerang / Pantura", Address: "Bekasi Timur", DefaultTermDays: 14, BankAccount: "BCA 491-0332-719 a.n. PT Lintas Cargo Nusantara", Notes: "Armada truk rutin rute Jawa Barat & Jawa Tengah.", APBalance: 3250000, AccurateID: "VEND-004", LastSyncedAt: &now, IsActive: true},
		{Code: "EKS-002", Name: "CV Sumatera Express Logistik", VendorType: "ekspedisi", Category: "Ekspedisi Lintas Pulau", ContactName: "Bpk. Rizal Fahmi", Phone: "0815-4012-9920", City: "Merak – Lampung", Address: "Bandar Lampung", DefaultTermDays: 14, BankAccount: "Mandiri 114-00-0774120-2 a.n. CV Sumatera Express Logistik", Notes: "Pengiriman lintas pulau Sumatera.", APBalance: 3400000, AccurateID: "VEND-005", LastSyncedAt: &now, IsActive: true},
		{Code: "SUP-004", Name: "PT Agro Kimia Nusantara", VendorType: "supplier", Category: "Distributor Bahan Baku Agrokimia", ContactName: "Bpk. Agus Pratama", Phone: "0812-7710-5582", City: "Tangerang", Address: "Tangerang, Banten", DefaultTermDays: 30, BankAccount: "BCA 527-0881-442 a.n. PT Agro Kimia Nusantara", Notes: "Cadangan bahan baku agrokimia.", APBalance: 0, AccurateID: "VEND-006", LastSyncedAt: &now, IsActive: true},
	}
	db.Create(&vendors)

	// Current month & previous 2 months orders so the 3-month trend chart & KPIs look realistic immediately
	thisMonth := time.Date(now.Year(), now.Month(), 5, 10, 0, 0, 0, time.Local)
	prev1Month := thisMonth.AddDate(0, -1, 0)
	prev2Month := thisMonth.AddDate(0, -2, 0)
	recAt1 := thisMonth.AddDate(0, 0, 2)

	orders := []models.SalesOrder{
		// Current month (3 POs totaling Rp 101.850.000, HPP Rp 77.825.000, Est Profit Rp 24.025.000 -> 23.6% margin)
		{
			OrderNo: "PO-SNT-2026-001", KioskID: kiosks[0].ID, SalesID: budiID, WarehouseID: warehouses[0].ID,
			OrderDate: thisMonth, DueDate: now.AddDate(0, 0, -20), ReceivedAt: &recAt1, PaymentTermDays: 14,
			Status: models.OrderSynced, ShippingStatus: "selesai", PaymentStatus: "parsial",
			Subtotal: 47100000, PaidAmount: 20000000, RemainingAmount: 27100000,
			TotalHPP: 36000000, EstimatedProfit: 11100000,
			ExpeditionName: "PT Lintas Cargo Nusantara", ExpeditionRef: "LCN-KRW-7910", ExpeditionCost: 2150000,
			AccurateSONo: "SO.2026.12.0001", AccurateSyncStatus: "synced", AccurateSyncedAt: &now, ApprovedBy: &direkturID, ApprovedAt: &now,
			Latitude: -6.2654, Longitude: 107.5582, Notes: "Pengiriman tahap awal musim tanam padi rendeng.",
			Items: []models.SalesOrderItem{
				{ProductID: products[0].ID, ProductSKU: products[0].SKU, ProductName: products[0].Name, Unit: products[0].Unit, Qty: 60, UnitPrice: 785000, HPPSnapshot: 600000, LineTotal: 47100000, LineHPP: 36000000},
			},
			Payments: []models.OrderPayment{
				{StageNo: 1, Amount: 12000000, PaymentMethod: "Transfer Bank", ReceiverName: "Agus Pratama", IsCrossSales: true, Notes: "Cicilan tahap 1 via transfer BCA (dikonfirmasi dari kantor).", BalanceBefore: 47100000, BalanceAfter: 35100000, Latitude: -6.2654, Longitude: 107.5582, PaidAt: now.AddDate(0, 0, -14)},
				{StageNo: 2, Amount: 8000000, PaymentMethod: "Tunai", ReceiverName: "Budi Santoso", IsCrossSales: false, Notes: "Cicilan tahap 2 dititipkan tunai saat Budi melintas rute Karawang.", BalanceBefore: 35100000, BalanceAfter: 27100000, Latitude: -6.2654, Longitude: 107.5582, PaidAt: now.AddDate(0, 0, -10)},
			},
		},
		{
			OrderNo: "PO-SNT-2026-002", KioskID: kiosks[1].ID, SalesID: agusID, WarehouseID: warehouses[0].ID,
			OrderDate: thisMonth.AddDate(0, 0, 2), DueDate: thisMonth.AddDate(0, 0, 32), PaymentTermDays: 30,
			Status: models.OrderShipped, ShippingStatus: "dikirim", PaymentStatus: "parsial",
			Subtotal: 32600000, PaidAmount: 15000000, RemainingAmount: 17600000,
			TotalHPP: 24925000, EstimatedProfit: 7675000,
			ExpeditionName: "PT Lintas Cargo Nusantara", ExpeditionRef: "LCN-KRW-8821", ExpeditionCost: 1850000,
			AccurateSyncStatus: "pending", ApprovedBy: &direkturID, ApprovedAt: &now,
			Latitude: -6.3054, Longitude: 107.3021, Notes: "Dalam perjalanan armada Gudang Karawang.",
			Items: []models.SalesOrderItem{
				{ProductID: products[1].ID, ProductSKU: products[1].SKU, ProductName: products[1].Name, Unit: products[1].Unit, Qty: 50, UnitPrice: 410000, HPPSnapshot: 315000, LineTotal: 20500000, LineHPP: 15750000},
				{ProductID: products[2].ID, ProductSKU: products[2].SKU, ProductName: products[2].Name, Unit: products[2].Unit, Qty: 105, UnitPrice: 115238, HPPSnapshot: 87381, LineTotal: 12100000, LineHPP: 9175000},
			},
			Payments: []models.OrderPayment{
				{StageNo: 1, Amount: 15000000, PaymentMethod: "Transfer Bank", ReceiverName: "Agus Pratama", IsCrossSales: false, Notes: "DP pengiriman via Transfer Mandiri.", BalanceBefore: 32600000, BalanceAfter: 17600000, Latitude: -6.3054, Longitude: 107.3021, PaidAt: now.AddDate(0, 0, -4)},
			},
		},
		{
			OrderNo: "PO-SNT-2026-003", KioskID: kiosks[2].ID, SalesID: dewiID, WarehouseID: warehouses[1].ID,
			OrderDate: thisMonth.AddDate(0, 0, 4), DueDate: thisMonth.AddDate(0, 0, 18), PaymentTermDays: 14,
			Status: models.OrderPending, ShippingStatus: "menunggu", PaymentStatus: "menunggu",
			Subtotal: 22150000, PaidAmount: 0, RemainingAmount: 22150000,
			TotalHPP: 16900000, EstimatedProfit: 5250000,
			AccurateSyncStatus: "not_synced",
			Latitude: -6.7063, Longitude: 108.4314, Notes: "Menunggu approval Direktur/Manager",
			Items: []models.SalesOrderItem{
				{ProductID: products[3].ID, ProductSKU: products[3].SKU, ProductName: products[3].Name, Unit: products[3].Unit, Qty: 150, UnitPrice: 82000, HPPSnapshot: 61000, LineTotal: 12300000, LineHPP: 9150000},
				{ProductID: products[4].ID, ProductSKU: products[4].SKU, ProductName: products[4].Name, Unit: products[4].Unit, Qty: 40, UnitPrice: 246250, HPPSnapshot: 193750, LineTotal: 9850000, LineHPP: 7750000},
			},
		},
		// Previous month (1 month ago) - Rp 196.000.000 omzet, Rp 45.825.000 profit
		{
			OrderNo: "PO-SNT-2026-1101", KioskID: kiosks[0].ID, SalesID: budiID, WarehouseID: warehouses[0].ID,
			OrderDate: prev1Month, DueDate: prev1Month.AddDate(0, 0, 30), ReceivedAt: &prev1Month, PaymentTermDays: 30,
			Status: models.OrderCompleted, ShippingStatus: "selesai", PaymentStatus: "lunas",
			Subtotal: 196000000, PaidAmount: 196000000, RemainingAmount: 0,
			TotalHPP: 150175000, EstimatedProfit: 45825000,
			AccurateSONo: "SO.2026.11.0014", AccurateSyncStatus: "synced", AccurateSyncedAt: &prev1Month,
			Latitude: -6.2833, Longitude: 107.8167,
			Items: []models.SalesOrderItem{
				{ProductID: products[0].ID, ProductSKU: products[0].SKU, ProductName: products[0].Name, Unit: products[0].Unit, Qty: 250, UnitPrice: 784000, HPPSnapshot: 600700, LineTotal: 196000000, LineHPP: 150175000},
			},
			Payments: []models.OrderPayment{
				{StageNo: 1, Amount: 196000000, PaymentMethod: "Transfer Bank", ReceiverName: "Budi Santoso", IsCrossSales: false, Notes: "Pelunasan penuh via BCA.", BalanceBefore: 196000000, BalanceAfter: 0, Latitude: -6.2833, Longitude: 107.8167, PaidAt: prev1Month.AddDate(0, 0, 12)},
			},
		},
		// 2 months ago - Rp 268.000.000 omzet, Rp 62.400.000 profit
		{
			OrderNo: "PO-SNT-2026-1001", KioskID: kiosks[1].ID, SalesID: agusID, WarehouseID: warehouses[0].ID,
			OrderDate: prev2Month, DueDate: prev2Month.AddDate(0, 0, 30), ReceivedAt: &prev2Month, PaymentTermDays: 30,
			Status: models.OrderCompleted, ShippingStatus: "selesai", PaymentStatus: "lunas",
			Subtotal: 268000000, PaidAmount: 268000000, RemainingAmount: 0,
			TotalHPP: 205600000, EstimatedProfit: 62400000,
			AccurateSONo: "SO.2026.10.0008", AccurateSyncStatus: "synced", AccurateSyncedAt: &prev2Month,
			Latitude: -6.3054, Longitude: 107.3021,
			Items: []models.SalesOrderItem{
				{ProductID: products[0].ID, ProductSKU: products[0].SKU, ProductName: products[0].Name, Unit: products[0].Unit, Qty: 340, UnitPrice: 788235, HPPSnapshot: 604706, LineTotal: 268000000, LineHPP: 205600000},
			},
			Payments: []models.OrderPayment{
				{StageNo: 1, Amount: 268000000, PaymentMethod: "Transfer Bank", ReceiverName: "Agus Pratama", IsCrossSales: false, Notes: "Pelunasan penuh.", BalanceBefore: 268000000, BalanceAfter: 0, Latitude: -6.3054, Longitude: 107.3021, PaidAt: prev2Month.AddDate(0, 0, 10)},
			},
		},
	}
	db.Create(&orders)

	// Piutang Kios (AR) - Total Rp 163.900.000 with 2 overdue totaling Rp 33.400.000
	invoices := []models.InvoiceAR{
		{InvoiceNo: "INV-2026-1008", KioskID: kiosks[0].ID, SalesID: budiID, InvoiceDate: now.AddDate(0, 0, -45), DueDate: now.AddDate(0, 0, -15), Amount: 21400000, PaidAmount: 0, Remaining: 21400000, Status: "overdue", AccurateInvID: "SI-1008"},
		{InvoiceNo: "INV-2026-1015", KioskID: kiosks[2].ID, SalesID: dewiID, InvoiceDate: now.AddDate(0, 0, -38), DueDate: now.AddDate(0, 0, -8), Amount: 12000000, PaidAmount: 0, Remaining: 12000000, Status: "overdue", AccurateInvID: "SI-1015"},
		{InvoiceNo: "INV-2026-1120", KioskID: kiosks[1].ID, SalesID: agusID, InvoiceDate: now.AddDate(0, 0, -18), DueDate: now.AddDate(0, 0, 12), Amount: 83400000, PaidAmount: 31000000, Remaining: 52400000, Status: "partial", AccurateInvID: "SI-1120"},
		{InvoiceNo: "INV-2026-1201", SalesOrderID: &orders[0].ID, KioskID: kiosks[0].ID, SalesID: budiID, InvoiceDate: now.AddDate(0, 0, -5), DueDate: now.AddDate(0, 0, 25), Amount: 78100000, PaidAmount: 0, Remaining: 78100000, Status: "unpaid", AccurateInvID: "SI-1201"},
	}
	db.Create(&invoices)

	// Cash collections: Budi holds Rp 8.000.000 for 23 days (triggers >2 days alert!) + verified cash-in totaling Rp 153.510.000 across 2 months
	verifiedAt1 := now.AddDate(0, 0, -12)
	verifiedAt2 := now.AddDate(0, -1, 5)
	collections := []models.CashCollection{
		{
			ReceiptNo: "KW-2026-1117", InvoiceARID: &invoices[0].ID, KioskID: kiosks[0].ID, SalesID: budiID,
			Amount: 8000000, PaymentMethod: "cash", CollectedAt: now.AddDate(0, 0, -23),
			DepositStatus: "held_by_sales", Notes: "Pembayaran tunai sebagian dari Kios Tani Makmur",
		},
		{
			ReceiptNo: "KW-2026-1198", InvoiceARID: &invoices[2].ID, KioskID: kiosks[1].ID, SalesID: agusID,
			Amount: 65510000, PaymentMethod: "transfer", CollectedAt: now.AddDate(0, 0, -12),
			DepositStatus: "verified", DepositedAt: &verifiedAt1, VerifiedBy: &direkturID, VerifiedAt: &verifiedAt1,
			Notes: "Transfer BCA masuk rekening perusahaan",
		},
		{
			ReceiptNo: "KW-2026-1102", KioskID: kiosks[2].ID, SalesID: dewiID,
			Amount: 88000000, PaymentMethod: "transfer", CollectedAt: now.AddDate(0, -1, 5),
			DepositStatus: "verified", DepositedAt: &verifiedAt2, VerifiedBy: &direkturID, VerifiedAt: &verifiedAt2,
			Notes: "Pelunasan tagihan bulan lalu",
		},
	}
	db.Create(&collections)

	// Hutang Usaha (AP) - 6 bills matching Supplier & Ekspedisi (~Rp 67.95 Jt open, 2 overdue, 1 pending approval >10 Jt)
	payables := []models.PayableAP{
		{
			BillNo: "INV-SUP-2026-104", VendorID: vendors[0].ID, VendorType: "supplier", SourceLabel: "Accurate Online",
			ReferenceText: "Stok: Restock Pabrik Cikande Batch #Nov-01",
			BillDate: now.AddDate(0, 0, -25), DueDate: now.AddDate(0, 0, -11),
			Amount: 45000000, PaidAmount: 20000000, Remaining: 25000000, Status: "parsial",
			ApprovalStatus: "approved", ApprovedBy: &direkturID, ApprovedByName: "Direktur (Super Admin)", ApprovedAt: &now,
			AccurateAPID: "PI-104",
			Payments: []models.PayablePayment{
				{Amount: 20000000, PaymentMethod: "Transfer Bank", ReferenceNo: "TRF-BCA-20261128-01", PaidByName: "Direktur (Super Admin)", Notes: "Cicilan pertama ke PT Petrokimia", PaidAt: now.AddDate(0, 0, -12)},
			},
		},
		{
			BillNo: "SJ-EKS-2026-088", VendorID: vendors[3].ID, VendorType: "ekspedisi", SourceLabel: "Otomatis dari PO",
			ReferenceText: "PO: PO-SNT-2026-003 · Resi: LCN-BRB-8821",
			BillDate: now.AddDate(0, 0, -18), DueDate: now.AddDate(0, 0, -7),
			Amount: 3250000, PaidAmount: 0, Remaining: 3250000, Status: "belum_lunas",
			ApprovalStatus: "auto", AccurateAPID: "PI-088",
		},
		{
			BillNo: "INV-SUP-2026-122", VendorID: vendors[2].ID, VendorType: "supplier", SourceLabel: "Input Manual",
			ReferenceText: "Kemasan Botol HDPE & Karton",
			BillDate: now.AddDate(0, 0, -6), DueDate: now.AddDate(0, 0, 8),
			Amount: 7800000, PaidAmount: 0, Remaining: 7800000, Status: "belum_lunas",
			ApprovalStatus: "auto", AccurateAPID: "PI-122",
		},
		{
			BillNo: "SJ-EKS-2026-094", VendorID: vendors[4].ID, VendorType: "ekspedisi", SourceLabel: "Otomatis dari PO",
			ReferenceText: "PO: PO-SNT-2026-008 · Resi: SEL-LMP-9402",
			BillDate: now.AddDate(0, 0, -5), DueDate: now.AddDate(0, 0, 9),
			Amount: 6400000, PaidAmount: 3000000, Remaining: 3400000, Status: "parsial",
			ApprovalStatus: "auto", AccurateAPID: "PI-094",
			Payments: []models.PayablePayment{
				{Amount: 3000000, PaymentMethod: "Transfer Bank", ReferenceNo: "TRF-BCA-20261205-02", PaidByName: "Admin Operasional", Notes: "DP ongkir lintas pulau", PaidAt: now.AddDate(0, 0, -4)},
			},
		},
		{
			BillNo: "INV-SUP-2026-119", VendorID: vendors[1].ID, VendorType: "supplier", SourceLabel: "Accurate Online",
			ReferenceText: "Stok: Restock Bahan Aktif Mankozeb & Fipronil",
			BillDate: now.AddDate(0, 0, -4), DueDate: now.AddDate(0, 0, 10),
			Amount: 28500000, PaidAmount: 0, Remaining: 28500000, Status: "belum_lunas",
			ApprovalStatus: "pending", AccurateAPID: "PI-119",
		},
		{
			BillNo: "SJ-EKS-2026-079", VendorID: vendors[3].ID, VendorType: "ekspedisi", SourceLabel: "Otomatis dari PO",
			ReferenceText: "PO: PO-SNT-2026-001 · Resi: LCN-KRW-7910",
			BillDate: now.AddDate(0, 0, -30), DueDate: now.AddDate(0, 0, -20),
			Amount: 2150000, PaidAmount: 2150000, Remaining: 0, Status: "lunas",
			ApprovalStatus: "auto", AccurateAPID: "PI-079",
			Payments: []models.PayablePayment{
				{Amount: 2150000, PaymentMethod: "Transfer Bank", ReferenceNo: "TRF-BCA-20261118-09", PaidByName: "Admin Operasional", Notes: "Pelunasan ongkir Karawang", PaidAt: now.AddDate(0, 0, -21)},
			},
		},
	}
	db.Create(&payables)

	// Sample GPS visits
	visits := []models.SalesVisit{
		{SalesID: budiID, KioskID: kiosks[0].ID, CheckInAt: now.Add(-4 * time.Hour), Latitude: -6.2833, Longitude: 107.8167, Purpose: "order", Notes: "Kunjungan rutin & follow up PO NPK"},
		{SalesID: agusID, KioskID: kiosks[1].ID, CheckInAt: now.Add(-2 * time.Hour), Latitude: -6.3054, Longitude: 107.3021, Purpose: "collection", Notes: "Penagihan invoice INV-2026-1120"},
	}
	db.Create(&visits)

	// Accurate default config (Mock mode out of the box)
	db.Create(&models.AccurateConfig{
		Mode:            "mock",
		CompanyDBName:   "PT Santani Agro Perkasa (Demo Sandbox)",
		AutoSyncMinutes: 15,
		IsConnected:     true,
		LastSyncAt:      &now,
	})

	db.Create(&models.AccurateSyncLog{
		AdapterMode:  "mock",
		Direction:    "pull",
		Entity:       "master_all",
		Status:       "success",
		RecordsCount: 15,
		Message:      "Sinkronisasi awal master produk, gudang, kios, dan vendor berhasil (Mode Sandbox).",
	})

	db.Create(&models.AuditLog{
		UserID:   &direkturID,
		UserName: users[0].Name,
		UserRole: string(users[0].Role),
		Action:   "SYSTEM_INIT",
		Entity:   "System",
		EntityID: "1",
		Detail:   "Inisialisasi data awal PT Santani Agro Perkasa",
	})
}
