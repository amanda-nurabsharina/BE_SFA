package handlers

import (
	"fmt"
	"net/http"
	"time"

	"santani-sfa-api/internal/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type MasterHandler struct {
	DB *gorm.DB
}

// --- Warehouses ---
func (h *MasterHandler) ListWarehouses(c *gin.Context) {
	var list []models.Warehouse
	h.DB.Order("id asc").Find(&list)
	c.JSON(http.StatusOK, gin.H{"data": list})
}

// --- Products / Inventory ---
func (h *MasterHandler) ListProducts(c *gin.Context) {
	var list []models.Product
	q := h.DB.Order("id asc")
	if search := c.Query("q"); search != "" {
		like := "%" + search + "%"
		q = q.Where("name LIKE ? OR sku LIKE ? OR category LIKE ?", like, like, like)
	}
	if c.Query("low_stock") == "true" {
		q = q.Where("stock <= min_stock")
	}
	q.Find(&list)
	c.JSON(http.StatusOK, gin.H{"data": list})
}

func (h *MasterHandler) CreateProduct(c *gin.Context) {
	var p models.Product
	if err := c.ShouldBindJSON(&p); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	p.IsActive = true
	if err := h.DB.Create(&p).Error; err != nil {
		c.JSON(http.StatusConflict, gin.H{"error": "SKU sudah ada atau data tidak valid"})
		return
	}
	recordAudit(h.DB, c, "CREATE_PRODUCT", "Product", p.ID, "Menambah produk "+p.Name)
	c.JSON(http.StatusCreated, gin.H{"data": p})
}

func (h *MasterHandler) UpdateProductStock(c *gin.Context) {
	var p models.Product
	if err := h.DB.First(&p, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Produk tidak ditemukan"})
		return
	}
	var req struct {
		Stock     *int     `json:"stock"`
		MinStock  *int     `json:"min_stock"`
		SellPrice *float64 `json:"sell_price"`
		HPP       *float64 `json:"hpp"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if req.Stock != nil {
		p.Stock = *req.Stock
	}
	if req.MinStock != nil {
		p.MinStock = *req.MinStock
	}
	if req.SellPrice != nil {
		p.SellPrice = *req.SellPrice
	}
	if req.HPP != nil {
		p.HPP = *req.HPP
	}
	h.DB.Save(&p)
	recordAudit(h.DB, c, "UPDATE_INVENTORY", "Product", p.ID, "Update stok/harga produk "+p.SKU)
	c.JSON(http.StatusOK, gin.H{"data": p})
}

func (h *MasterHandler) RestockProduct(c *gin.Context) {
	var p models.Product
	if err := h.DB.First(&p, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Produk tidak ditemukan"})
		return
	}
	var req struct {
		MutationType string  `json:"mutation_type"` // restock | adjustment_out | opname
		Qty          int     `json:"qty" binding:"required,min=1"`
		BatchHPP     float64 `json:"batch_hpp"`
		ReferenceNo  string  `json:"reference_no"`
		CreateAP     bool    `json:"create_ap"`
		VendorID     uint    `json:"vendor_id"`
		DueDays      int     `json:"due_days"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	uName, _ := c.Get("user_name")
	actor, _ := uName.(string)

	stockBefore := p.Stock
	qtyChange := req.Qty
	switch req.MutationType {
	case "adjustment_out":
		qtyChange = -req.Qty
		p.Stock = stockBefore - req.Qty
		if p.Stock < 0 {
			p.Stock = 0
		}
	case "opname":
		qtyChange = req.Qty - stockBefore
		p.Stock = req.Qty
	default:
		req.MutationType = "restock"
		p.Stock = stockBefore + req.Qty
	}

	oldHPP := p.HPP
	if req.BatchHPP > 0 && req.BatchHPP != p.HPP {
		p.HPP = req.BatchHPP
		marginPct := 0.0
		if p.SellPrice > 0 {
			marginPct = ((p.SellPrice - p.HPP) / p.SellPrice) * 100
		}
		h.DB.Create(&models.PriceHistory{
			ProductID: p.ID, ProductSKU: p.SKU, ProductName: p.Name,
			Source: "Restock Gudang", OldSellPrice: p.SellPrice, NewSellPrice: p.SellPrice,
			OldHPP: oldHPP, NewHPP: p.HPP, MarginPct: marginPct,
			ActorName: actor, Notes: req.ReferenceNo,
		})
	}
	h.DB.Save(&p)

	mut := models.StockMutation{
		ProductID: p.ID, ProductSKU: p.SKU, ProductName: p.Name,
		MutationType: req.MutationType, QtyChange: qtyChange,
		StockBefore: stockBefore, StockAfter: p.Stock,
		BatchHPP: p.HPP, ReferenceNo: req.ReferenceNo, ActorName: actor,
	}
	h.DB.Create(&mut)

	// Optional auto-create PayableAP for supplier restock
	if req.CreateAP && req.MutationType == "restock" {
		vID := req.VendorID
		if vID == 0 {
			vID = 1
		}
		dueDays := req.DueDays
		if dueDays <= 0 {
			dueDays = 14
		}
		totalAP := float64(req.Qty) * p.HPP
		approval := "auto"
		if totalAP > 10000000 {
			approval = "pending"
		}
		now := time.Now()
		billNo := fmt.Sprintf("INV-RST-%s-%03d", now.Format("2006"), now.Unix()%1000)
		h.DB.Create(&models.PayableAP{
			BillNo: billNo, VendorID: vID, VendorType: "supplier", SourceLabel: "Restock Gudang",
			ReferenceText: fmt.Sprintf("Stok: %s × %d (%s)", p.Name, req.Qty, req.ReferenceNo),
			BillDate: now, DueDate: now.AddDate(0, 0, dueDays),
			Amount: totalAP, PaidAmount: 0, Remaining: totalAP,
			Status: "belum_lunas", ApprovalStatus: approval,
		})
	}

	recordAudit(h.DB, c, "STOCK_MUTATION", "Product", p.SKU, fmt.Sprintf("%s %d %s (%s)", req.MutationType, req.Qty, p.Unit, req.ReferenceNo))
	c.JSON(http.StatusOK, gin.H{"data": p, "mutation": mut})
}

func (h *MasterHandler) UpdateProductPricing(c *gin.Context) {
	var p models.Product
	if err := h.DB.First(&p, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Produk tidak ditemukan"})
		return
	}
	var req struct {
		HPP       float64 `json:"hpp" binding:"required,gt=0"`
		SellPrice float64 `json:"sell_price" binding:"required,gt=0"`
		Notes     string  `json:"notes"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	uName, _ := c.Get("user_name")
	actor, _ := uName.(string)

	oldSell := p.SellPrice
	oldHPP := p.HPP
	p.HPP = req.HPP
	p.SellPrice = req.SellPrice
	h.DB.Save(&p)

	marginPct := 0.0
	if p.SellPrice > 0 {
		marginPct = ((p.SellPrice - p.HPP) / p.SellPrice) * 100
	}
	hist := models.PriceHistory{
		ProductID: p.ID, ProductSKU: p.SKU, ProductName: p.Name,
		Source: "Atur Harga", OldSellPrice: oldSell, NewSellPrice: p.SellPrice,
		OldHPP: oldHPP, NewHPP: p.HPP, MarginPct: marginPct,
		ActorName: actor, Notes: req.Notes,
	}
	h.DB.Create(&hist)
	recordAudit(h.DB, c, "UPDATE_PRICING", "Product", p.SKU, fmt.Sprintf("Ubah harga %s: Jual %.0f -> %.0f, HPP %.0f -> %.0f", p.SKU, oldSell, p.SellPrice, oldHPP, p.HPP))
	c.JSON(http.StatusOK, gin.H{"data": p, "history": hist})
}

func (h *MasterHandler) ListInventoryHistory(c *gin.Context) {
	var priceHist []models.PriceHistory
	var mutations []models.StockMutation
	h.DB.Order("created_at desc, id desc").Limit(100).Find(&priceHist)
	h.DB.Order("created_at desc, id desc").Limit(100).Find(&mutations)
	c.JSON(http.StatusOK, gin.H{
		"price_history":   priceHist,
		"stock_mutations": mutations,
	})
}

// --- Kiosks (Customers) ---
func (h *MasterHandler) ListKiosks(c *gin.Context) {
	var list []models.Kiosk
	q := h.DB.Order("id asc")
	if search := c.Query("q"); search != "" {
		like := "%" + search + "%"
		q = q.Where("name LIKE ? OR code LIKE ? OR city LIKE ?", like, like, like)
	}
	q.Find(&list)
	c.JSON(http.StatusOK, gin.H{"data": list})
}

func (h *MasterHandler) CreateKiosk(c *gin.Context) {
	var k models.Kiosk
	if err := c.ShouldBindJSON(&k); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	k.IsActive = true
	if k.Code == "" {
		var count int64
		h.DB.Model(&models.Kiosk{}).Count(&count)
		k.Code = fmt.Sprintf("KIO-%03d", count+1)
	}
	if err := h.DB.Create(&k).Error; err != nil {
		c.JSON(http.StatusConflict, gin.H{"error": "Kode kios sudah terdaftar"})
		return
	}
	recordAudit(h.DB, c, "CREATE_KIOSK", "Kiosk", k.ID, "Menambah Master Kios "+k.Name)
	c.JSON(http.StatusCreated, gin.H{"data": k})
}

func (h *MasterHandler) UpdateKiosk(c *gin.Context) {
	var k models.Kiosk
	if err := h.DB.First(&k, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Kios tidak ditemukan"})
		return
	}
	var req struct {
		Name        *string  `json:"name"`
		OwnerName   *string  `json:"owner_name"`
		Phone       *string  `json:"phone"`
		City        *string  `json:"city"`
		Area        *string  `json:"area"`
		Address     *string  `json:"address"`
		CreditLimit *float64 `json:"credit_limit"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if req.Name != nil {
		k.Name = *req.Name
	}
	if req.OwnerName != nil {
		k.OwnerName = *req.OwnerName
	}
	if req.Phone != nil {
		k.Phone = *req.Phone
	}
	if req.City != nil {
		k.City = *req.City
	}
	if req.Area != nil {
		k.Area = *req.Area
	}
	if req.Address != nil {
		k.Address = *req.Address
	}
	if req.CreditLimit != nil {
		k.CreditLimit = *req.CreditLimit
	}
	h.DB.Save(&k)
	recordAudit(h.DB, c, "UPDATE_KIOSK", "Kiosk", k.ID, "Memperbarui Master Kios "+k.Name)
	c.JSON(http.StatusOK, gin.H{"data": k})
}

// --- Vendors ---
func (h *MasterHandler) ListVendors(c *gin.Context) {
	var list []models.Vendor
	h.DB.Order("name asc").Find(&list)
	c.JSON(http.StatusOK, gin.H{"data": list})
}

func (h *MasterHandler) CreateVendor(c *gin.Context) {
	var v models.Vendor
	if err := c.ShouldBindJSON(&v); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if v.VendorType == "" {
		v.VendorType = "supplier"
	}
	if v.DefaultTermDays <= 0 {
		v.DefaultTermDays = 14
	}
	if v.Code == "" {
		prefix := "SUP"
		if v.VendorType == "ekspedisi" {
			prefix = "EKS"
		}
		var count int64
		h.DB.Model(&models.Vendor{}).Where("vendor_type = ?", v.VendorType).Count(&count)
		v.Code = fmt.Sprintf("%s-%03d", prefix, count+1)
	}
	if err := h.DB.Create(&v).Error; err != nil {
		c.JSON(http.StatusConflict, gin.H{"error": "Kode vendor sudah terdaftar"})
		return
	}
	recordAudit(h.DB, c, "CREATE_VENDOR", "Vendor", v.ID, "Menambah Master Vendor "+v.Name)
	c.JSON(http.StatusCreated, gin.H{"data": v})
}

func (h *MasterHandler) UpdateVendor(c *gin.Context) {
	var v models.Vendor
	if err := h.DB.First(&v, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Vendor tidak ditemukan"})
		return
	}
	var req struct {
		Name            *string `json:"name"`
		VendorType      *string `json:"vendor_type"`
		Category        *string `json:"category"`
		ContactName     *string `json:"contact_name"`
		Phone           *string `json:"phone"`
		City            *string `json:"city"`
		Address         *string `json:"address"`
		DefaultTermDays *int    `json:"default_term_days"`
		BankAccount     *string `json:"bank_account"`
		Notes           *string `json:"notes"`
		IsActive        *bool   `json:"is_active"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if req.Name != nil {
		v.Name = *req.Name
	}
	if req.VendorType != nil {
		v.VendorType = *req.VendorType
	}
	if req.Category != nil {
		v.Category = *req.Category
	}
	if req.ContactName != nil {
		v.ContactName = *req.ContactName
	}
	if req.Phone != nil {
		v.Phone = *req.Phone
	}
	if req.City != nil {
		v.City = *req.City
	}
	if req.Address != nil {
		v.Address = *req.Address
	}
	if req.DefaultTermDays != nil && *req.DefaultTermDays > 0 {
		v.DefaultTermDays = *req.DefaultTermDays
	}
	if req.BankAccount != nil {
		v.BankAccount = *req.BankAccount
	}
	if req.Notes != nil {
		v.Notes = *req.Notes
	}
	if req.IsActive != nil {
		v.IsActive = *req.IsActive
	}
	h.DB.Save(&v)
	recordAudit(h.DB, c, "UPDATE_VENDOR", "Vendor", v.ID, "Memperbarui Master Vendor "+v.Name)
	c.JSON(http.StatusOK, gin.H{"data": v})
}

// --- Tim Sales Performance ---
func (h *MasterHandler) ListSalesTeam(c *gin.Context) {
	var sales []models.User
	h.DB.Where("role = ?", models.RoleSales).Order("id asc").Find(&sales)

	now := time.Now()
	startMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.Local)

	type salesPerf struct {
		models.User
		OmzetMonth  float64 `json:"omzet_month"`
		POCount     int64   `json:"po_count"`
		CashHeld    float64 `json:"cash_held"`
		VisitsMonth int64   `json:"visits_month"`
	}

	var result []salesPerf
	for _, s := range sales {
		var omzet, cashHeld float64
		var poCount, visits int64
		h.DB.Model(&models.SalesOrder{}).
			Where("sales_id = ? AND order_date >= ? AND status != ?", s.ID, startMonth, models.OrderRejected).
			Select("COALESCE(SUM(subtotal), 0)").Scan(&omzet)
		h.DB.Model(&models.SalesOrder{}).
			Where("sales_id = ? AND order_date >= ?", s.ID, startMonth).Count(&poCount)
		h.DB.Model(&models.CashCollection{}).
			Where("sales_id = ? AND deposit_status = ?", s.ID, "held_by_sales").
			Select("COALESCE(SUM(amount), 0)").Scan(&cashHeld)
		h.DB.Model(&models.SalesVisit{}).
			Where("sales_id = ? AND check_in_at >= ?", s.ID, startMonth).Count(&visits)

		result = append(result, salesPerf{
			User:        s,
			OmzetMonth:  omzet,
			POCount:     poCount,
			CashHeld:    cashHeld,
			VisitsMonth: visits,
		})
	}
	c.JSON(http.StatusOK, gin.H{"data": result})
}
