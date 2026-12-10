package handlers

import (
	"fmt"
	"net/http"
	"time"

	"santani-sfa-api/internal/models"
	"santani-sfa-api/internal/services/accurate"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type OrderHandler struct {
	DB *gorm.DB
}

func (h *OrderHandler) List(c *gin.Context) {
	var orders []models.SalesOrder
	q := h.DB.Preload("Kiosk").Preload("Sales").Preload("Items").Order("order_date desc, id desc")

	role := c.MustGet("user_role").(models.RoleType)
	uid := c.MustGet("user_id").(uint)
	if role == models.RoleSales {
		q = q.Where("sales_id = ?", uid)
	}
	if status := c.Query("status"); status != "" {
		q = q.Where("status = ?", status)
	}
	q.Find(&orders)
	c.JSON(http.StatusOK, gin.H{"data": orders})
}

func (h *OrderHandler) Create(c *gin.Context) {
	var req struct {
		KioskID         uint    `json:"kiosk_id" binding:"required"`
		WarehouseID     uint    `json:"warehouse_id"`
		PaymentTermDays int     `json:"payment_term_days"`
		Notes           string  `json:"notes"`
		Latitude        float64 `json:"latitude"`
		Longitude       float64 `json:"longitude"`
		Items           []struct {
			ProductID uint    `json:"product_id" binding:"required"`
			Qty       int     `json:"qty" binding:"required,min=1"`
			UnitPrice float64 `json:"unit_price"`
		} `json:"items" binding:"required,min=1"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	uid := c.MustGet("user_id").(uint)
	if req.PaymentTermDays <= 0 {
		req.PaymentTermDays = 30
	}
	if req.WarehouseID == 0 {
		req.WarehouseID = 1
	}

	var subtotal, totalHPP float64
	var items []models.SalesOrderItem
	for _, it := range req.Items {
		var prod models.Product
		if err := h.DB.First(&prod, it.ProductID).Error; err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("Produk ID %d tidak ditemukan", it.ProductID)})
			return
		}
		price := it.UnitPrice
		if price <= 0 {
			price = prod.SellPrice
		}
		lineTotal := price * float64(it.Qty)
		lineHPP := prod.HPP * float64(it.Qty)
		subtotal += lineTotal
		totalHPP += lineHPP

		items = append(items, models.SalesOrderItem{
			ProductID:   prod.ID,
			ProductSKU:  prod.SKU,
			ProductName: prod.Name,
			Unit:        prod.Unit,
			Qty:         it.Qty,
			UnitPrice:   price,
			HPPSnapshot: prod.HPP, // Snapshot HPP terkunci saat PO dibuat
			LineTotal:   lineTotal,
			LineHPP:     lineHPP,
		})
	}

	now := time.Now()
	orderNo := fmt.Sprintf("PO-%s-%04d", now.Format("200601"), now.Unix()%10000)
	order := models.SalesOrder{
		OrderNo:            orderNo,
		KioskID:            req.KioskID,
		SalesID:            uid,
		WarehouseID:        req.WarehouseID,
		OrderDate:          now,
		PaymentTermDays:    req.PaymentTermDays,
		Status:             models.OrderPending,
		Subtotal:           subtotal,
		TotalHPP:           totalHPP,
		EstimatedProfit:    subtotal - totalHPP,
		Notes:              req.Notes,
		AccurateSyncStatus: "not_synced",
		Latitude:           req.Latitude,
		Longitude:          req.Longitude,
		Items:              items,
	}

	if err := h.DB.Create(&order).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal membuat PO: " + err.Error()})
		return
	}

	h.DB.Preload("Kiosk").Preload("Sales").Preload("Items").First(&order, order.ID)
	recordAudit(h.DB, c, "CREATE_PO", "SalesOrder", order.OrderNo, fmt.Sprintf("Membuat PO %s senilai Rp %.0f", order.OrderNo, order.Subtotal))
	c.JSON(http.StatusCreated, gin.H{"data": order})
}

func (h *OrderHandler) ApproveAndSync(c *gin.Context) {
	var order models.SalesOrder
	if err := h.DB.Preload("Kiosk").Preload("Items").First(&order, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "PO tidak ditemukan"})
		return
	}

	uid := c.MustGet("user_id").(uint)
	now := time.Now()
	order.Status = models.OrderApproved
	order.ApprovedBy = &uid
	order.ApprovedAt = &now
	h.DB.Save(&order)

	// Deduct warehouse stock
	for _, it := range order.Items {
		h.DB.Model(&models.Product{}).Where("id = ?", it.ProductID).
			Update("stock", gorm.Expr("CASE WHEN stock >= ? THEN stock - ? ELSE 0 END", it.Qty, it.Qty))
	}

	// Push to Accurate using configured adapter
	var accCfg models.AccurateConfig
	h.DB.First(&accCfg)
	conn := accurate.NewConnector(accCfg.Mode)
	syncRes, _ := conn.PushSalesOrder(h.DB, &accCfg, &order)

	recordAudit(h.DB, c, "APPROVE_PO", "SalesOrder", order.OrderNo, "Menyetujui PO & push ke Accurate ("+accCfg.Mode+")")
	c.JSON(http.StatusOK, gin.H{"data": order, "sync_result": syncRes})
}

func (h *OrderHandler) UpdateStatus(c *gin.Context) {
	var order models.SalesOrder
	if err := h.DB.First(&order, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "PO tidak ditemukan"})
		return
	}
	var req struct {
		Status models.OrderStatus `json:"status" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	order.Status = req.Status
	h.DB.Save(&order)
	recordAudit(h.DB, c, "UPDATE_PO_STATUS", "SalesOrder", order.OrderNo, "Status PO diubah ke "+string(req.Status))
	c.JSON(http.StatusOK, gin.H{"data": order})
}
