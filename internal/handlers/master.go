package handlers

import (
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
	if err := h.DB.Create(&k).Error; err != nil {
		c.JSON(http.StatusConflict, gin.H{"error": "Kode kios sudah terdaftar"})
		return
	}
	recordAudit(h.DB, c, "CREATE_KIOSK", "Kiosk", k.ID, "Menambah Master Kios "+k.Name)
	c.JSON(http.StatusCreated, gin.H{"data": k})
}

// --- Vendors ---
func (h *MasterHandler) ListVendors(c *gin.Context) {
	var list []models.Vendor
	h.DB.Order("id asc").Find(&list)
	c.JSON(http.StatusOK, gin.H{"data": list})
}

func (h *MasterHandler) CreateVendor(c *gin.Context) {
	var v models.Vendor
	if err := c.ShouldBindJSON(&v); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	v.IsActive = true
	if err := h.DB.Create(&v).Error; err != nil {
		c.JSON(http.StatusConflict, gin.H{"error": "Kode vendor sudah terdaftar"})
		return
	}
	recordAudit(h.DB, c, "CREATE_VENDOR", "Vendor", v.ID, "Menambah Master Vendor "+v.Name)
	c.JSON(http.StatusCreated, gin.H{"data": v})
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
