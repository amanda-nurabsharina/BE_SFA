package handlers

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"santani-sfa-api/internal/config"
	"santani-sfa-api/internal/models"
	"santani-sfa-api/internal/services/accurate"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type OrderHandler struct {
	DB  *gorm.DB
	Cfg *config.Config
}

func (h *OrderHandler) List(c *gin.Context) {
	var orders []models.SalesOrder
	q := h.DB.Preload("Kiosk").Preload("Sales").Preload("Items").Preload("Payments", func(db *gorm.DB) *gorm.DB {
		return db.Order("stage_no asc, id asc")
	}).Order("order_date desc, id desc")

	role := c.MustGet("user_role").(models.RoleType)
	uid := c.MustGet("user_id").(uint)
	if role == models.RoleSales {
		q = q.Where("sales_id = ?", uid)
	}
	if status := c.Query("status"); status != "" {
		q = q.Where("status = ?", status)
	}
	if payStatus := c.Query("payment_status"); payStatus != "" {
		q = q.Where("payment_status = ?", payStatus)
	}
	q.Find(&orders)
	c.JSON(http.StatusOK, gin.H{"data": orders})
}

func (h *OrderHandler) Create(c *gin.Context) {
	var req struct {
		KioskID         uint    `json:"kiosk_id" binding:"required"`
		WarehouseID     uint    `json:"warehouse_id"`
		PaymentTermDays int     `json:"payment_term_days"`
		ExpeditionName  string  `json:"expedition_name"`
		ExpeditionRef   string  `json:"expedition_ref"`
		ExpeditionCost  float64 `json:"expedition_cost"`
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
	if req.PaymentTermDays < 0 {
		req.PaymentTermDays = 14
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
			HPPSnapshot: prod.HPP,
			LineTotal:   lineTotal,
			LineHPP:     lineHPP,
		})
	}

	now := time.Now()
	dueDate := now.AddDate(0, 0, req.PaymentTermDays)
	orderNo := fmt.Sprintf("PO-SNT-%s-%03d", now.Format("2006"), now.Unix()%1000)
	order := models.SalesOrder{
		OrderNo:            orderNo,
		KioskID:            req.KioskID,
		SalesID:            uid,
		WarehouseID:        req.WarehouseID,
		OrderDate:          now,
		DueDate:            dueDate,
		PaymentTermDays:    req.PaymentTermDays,
		Status:             models.OrderPending,
		ShippingStatus:     "menunggu",
		PaymentStatus:      "menunggu",
		Subtotal:           subtotal,
		PaidAmount:         0,
		RemainingAmount:    subtotal,
		TotalHPP:           totalHPP,
		EstimatedProfit:    subtotal - totalHPP,
		ExpeditionName:     req.ExpeditionName,
		ExpeditionRef:      req.ExpeditionRef,
		ExpeditionCost:     req.ExpeditionCost,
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

	h.DB.Preload("Kiosk").Preload("Sales").Preload("Items").Preload("Payments").First(&order, order.ID)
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
	if order.ShippingStatus == "menunggu" {
		order.ShippingStatus = "diproses"
	}
	if order.PaymentStatus == "menunggu" {
		order.PaymentStatus = "belum_lunas"
	}
	order.ApprovedBy = &uid
	order.ApprovedAt = &now
	h.DB.Save(&order)

	for _, it := range order.Items {
		h.DB.Model(&models.Product{}).Where("id = ?", it.ProductID).
			Update("stock", gorm.Expr("CASE WHEN stock >= ? THEN stock - ? ELSE 0 END", it.Qty, it.Qty))
	}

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

func (h *OrderHandler) UpdateShippingStatus(c *gin.Context) {
	var order models.SalesOrder
	if err := h.DB.First(&order, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "PO tidak ditemukan"})
		return
	}
	var req struct {
		ShippingStatus string `json:"shipping_status" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	allowed := map[string]bool{"menunggu": true, "diproses": true, "dikirim": true, "selesai": true}
	if !allowed[req.ShippingStatus] {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Status kirim harus menunggu, diproses, dikirim, atau selesai"})
		return
	}
	order.ShippingStatus = req.ShippingStatus
	now := time.Now()
	if req.ShippingStatus == "selesai" {
		order.ReceivedAt = &now
		order.Status = models.OrderCompleted
	} else if req.ShippingStatus == "dikirim" {
		order.Status = models.OrderShipped
	}
	if order.PaymentStatus == "menunggu" && req.ShippingStatus != "menunggu" {
		order.PaymentStatus = "belum_lunas"
	}
	h.DB.Save(&order)
	recordAudit(h.DB, c, "UPDATE_SHIPPING", "SalesOrder", order.OrderNo, "Status kirim diubah ke "+req.ShippingStatus)
	c.JSON(http.StatusOK, gin.H{"data": order})
}

func (h *OrderHandler) RecordPayment(c *gin.Context) {
	var order models.SalesOrder
	if err := h.DB.Preload("Sales").Preload("Payments").First(&order, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "PO tidak ditemukan"})
		return
	}
	var req struct {
		Amount        float64 `json:"amount" binding:"required,gt=0"`
		PaymentMethod string  `json:"payment_method"`
		ReceiverName  string  `json:"receiver_name"`
		Notes         string  `json:"notes"`
		Latitude      float64 `json:"latitude"`
		Longitude     float64 `json:"longitude"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	pay := h.applyOrderPayment(c, &order, req.Amount, req.PaymentMethod, req.ReceiverName, req.Notes, req.Latitude, req.Longitude)
	h.DB.Preload("Kiosk").Preload("Sales").Preload("Items").Preload("Payments").First(&order, order.ID)
	c.JSON(http.StatusCreated, gin.H{"data": order, "payment": pay})
}

func (h *OrderHandler) CompleteDelivery(c *gin.Context) {
	var order models.SalesOrder
	if err := h.DB.Preload("Sales").Preload("Payments").First(&order, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "PO tidak ditemukan"})
		return
	}

	notes := strings.TrimSpace(c.PostForm("delivery_notes"))
	if notes == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Penjelasan / catatan pengiriman sampai wajib diisi"})
		return
	}
	lat, _ := strconv.ParseFloat(c.PostForm("delivery_lat"), 64)
	lng, _ := strconv.ParseFloat(c.PostForm("delivery_lng"), 64)

	photo, err := c.FormFile("photo")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Foto bukti surat jalan wajib diunggah"})
		return
	}

	storageDir := "./storage"
	publicURL := "http://localhost:8080"
	if h.Cfg != nil {
		storageDir = h.Cfg.StorageLocalDir
		publicURL = h.Cfg.PublicAPIURL
	}
	uploadDir := filepath.Join(storageDir, "uploads")
	_ = os.MkdirAll(uploadDir, 0o755)
	ext := filepath.Ext(photo.Filename)
	if ext == "" {
		ext = ".jpg"
	}
	fname := fmt.Sprintf("sj-%s-%d%s", order.OrderNo, time.Now().Unix(), ext)
	dst := filepath.Join(uploadDir, fname)
	if err := c.SaveUploadedFile(photo, dst); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal menyimpan foto surat jalan"})
		return
	}

	now := time.Now()
	order.ShippingStatus = "selesai"
	order.Status = models.OrderCompleted
	order.ReceivedAt = &now
	order.DeliveryNotes = notes
	order.DeliveryLat = lat
	order.DeliveryLng = lng
	order.DeliveryPhotoURL = fmt.Sprintf("%s/uploads/%s", publicURL, fname)
	if order.PaymentStatus == "menunggu" {
		order.PaymentStatus = "belum_lunas"
	}
	h.DB.Save(&order)

	// Optional COD payment at delivery
	payAmt, _ := strconv.ParseFloat(c.PostForm("payment_amount"), 64)
	if payAmt > 0 {
		payMethod := c.PostForm("payment_method")
		payNotes := c.PostForm("payment_notes")
		h.applyOrderPayment(c, &order, payAmt, payMethod, "", payNotes, lat, lng)
	}

	recordAudit(h.DB, c, "COMPLETE_DELIVERY", "SalesOrder", order.OrderNo, "Konfirmasi pengiriman selesai + foto surat jalan")
	h.DB.Preload("Kiosk").Preload("Sales").Preload("Items").Preload("Payments").First(&order, order.ID)
	c.JSON(http.StatusOK, gin.H{"data": order})
}

func (h *OrderHandler) CancelOrder(c *gin.Context) {
	var order models.SalesOrder
	if err := h.DB.Preload("Items").First(&order, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "PO tidak ditemukan"})
		return
	}
	var req struct {
		Reason string `json:"reason"`
	}
	_ = c.ShouldBindJSON(&req)
	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Alasan pembatalan PO wajib diisi untuk Audit Log"})
		return
	}

	// Restore warehouse stock for all items in the cancelled PO
	for _, it := range order.Items {
		h.DB.Model(&models.Product{}).Where("id = ?", it.ProductID).
			Update("stock", gorm.Expr("stock + ?", it.Qty))
	}

	order.Status = models.OrderRejected
	order.PaymentStatus = "dibatalkan"
	if order.Notes != "" {
		order.Notes += " | Dibatalkan: " + reason
	} else {
		order.Notes = "Dibatalkan: " + reason
	}
	h.DB.Save(&order)
	recordAudit(h.DB, c, "CANCEL_PO", "SalesOrder", order.OrderNo, "PO dibatalkan & stok dikembalikan. Alasan: "+reason)
	c.JSON(http.StatusOK, gin.H{"data": order})
}

func (h *OrderHandler) applyOrderPayment(c *gin.Context, order *models.SalesOrder, amount float64, method, receiver, notes string, lat, lng float64) *models.OrderPayment {
	if method == "" {
		method = "Transfer Bank"
	}
	if receiver == "" {
		if uName, ok := c.Get("user_name"); ok {
			receiver, _ = uName.(string)
		}
	}
	isCross := order.Sales != nil && receiver != "" && !strings.EqualFold(receiver, order.Sales.Name)

	balBefore := order.RemainingAmount
	if balBefore <= 0 && order.PaidAmount == 0 {
		balBefore = order.Subtotal
	}
	balAfter := balBefore - amount
	if balAfter < 0 {
		balAfter = 0
	}

	stageNo := len(order.Payments) + 1
	now := time.Now()
	pay := &models.OrderPayment{
		SalesOrderID:  order.ID,
		StageNo:       stageNo,
		Amount:        amount,
		PaymentMethod: method,
		ReceiverName:  receiver,
		IsCrossSales:  isCross,
		Notes:         notes,
		BalanceBefore: balBefore,
		BalanceAfter:  balAfter,
		Latitude:      lat,
		Longitude:     lng,
		PaidAt:        now,
	}
	h.DB.Create(pay)

	order.PaidAmount += amount
	order.RemainingAmount = balAfter
	if balAfter <= 0 {
		order.PaymentStatus = "lunas"
	} else {
		order.PaymentStatus = "parsial"
	}
	h.DB.Save(order)

	// Mirror to CashCollection for Executive Dashboard Cash-In & >2 days cash alert
	uid := c.MustGet("user_id").(uint)
	isCash := strings.Contains(strings.ToLower(method), "tunai") || strings.Contains(strings.ToLower(method), "cash")
	pm := "transfer"
	depStatus := "verified"
	var verAt *time.Time
	var verBy *uint
	if isCash {
		pm = "cash"
		depStatus = "held_by_sales"
	} else {
		verAt = &now
		verBy = &uid
	}
	h.DB.Create(&models.CashCollection{
		ReceiptNo:     fmt.Sprintf("KW-%s-%04d", now.Format("200601"), now.UnixNano()%10000),
		KioskID:       order.KioskID,
		SalesID:       uid,
		Amount:        amount,
		PaymentMethod: pm,
		CollectedAt:   now,
		DepositStatus: depStatus,
		DepositedAt:   verAt,
		VerifiedBy:    verBy,
		VerifiedAt:    verAt,
		Notes:         fmt.Sprintf("Pembayaran %s Tahap #%d (%s)", order.OrderNo, stageNo, notes),
	})

	recordAudit(h.DB, c, "ORDER_PAYMENT", "SalesOrder", order.OrderNo, fmt.Sprintf("Terima bayar Rp %.0f (%s)", amount, method))
	return pay
}
