package handlers

import (
	"fmt"
	"net/http"
	"time"

	"santani-sfa-api/internal/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type FinanceHandler struct {
	DB *gorm.DB
}

// --- Penagihan (AR) ---
func (h *FinanceHandler) ListInvoicesAR(c *gin.Context) {
	var list []models.InvoiceAR
	q := h.DB.Preload("Kiosk").Preload("Sales").Order("due_date asc")
	role := c.MustGet("user_role").(models.RoleType)
	uid := c.MustGet("user_id").(uint)
	if role == models.RoleSales {
		q = q.Where("sales_id = ?", uid)
	}
	q.Find(&list)
	c.JSON(http.StatusOK, gin.H{"data": list})
}

// --- Cash Collections & Setoran Tunai ---
func (h *FinanceHandler) ListCashCollections(c *gin.Context) {
	var list []models.CashCollection
	q := h.DB.Preload("Kiosk").Preload("Sales").Order("collected_at desc")
	role := c.MustGet("user_role").(models.RoleType)
	uid := c.MustGet("user_id").(uint)
	if role == models.RoleSales {
		q = q.Where("sales_id = ?", uid)
	}
	q.Find(&list)
	c.JSON(http.StatusOK, gin.H{"data": list})
}

func (h *FinanceHandler) CreateCashCollection(c *gin.Context) {
	var req struct {
		InvoiceARID   *uint   `json:"invoice_ar_id"`
		KioskID       uint    `json:"kiosk_id" binding:"required"`
		Amount        float64 `json:"amount" binding:"required,gt=0"`
		PaymentMethod string  `json:"payment_method"`
		Notes         string  `json:"notes"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	uid := c.MustGet("user_id").(uint)
	method := req.PaymentMethod
	if method == "" {
		method = "cash"
	}
	status := "held_by_sales"
	if method == "transfer" {
		status = "submitted"
	}
	now := time.Now()
	col := models.CashCollection{
		ReceiptNo:     fmt.Sprintf("KW-%s-%04d", now.Format("200601"), now.Unix()%10000),
		InvoiceARID:   req.InvoiceARID,
		KioskID:       req.KioskID,
		SalesID:       uid,
		Amount:        req.Amount,
		PaymentMethod: method,
		CollectedAt:   now,
		DepositStatus: status,
		Notes:         req.Notes,
	}
	h.DB.Create(&col)
	recordAudit(h.DB, c, "CREATE_COLLECTION", "CashCollection", col.ReceiptNo, fmt.Sprintf("Penerimaan %s Rp %.0f", method, req.Amount))
	c.JSON(http.StatusCreated, gin.H{"data": col})
}

func (h *FinanceHandler) VerifyDeposit(c *gin.Context) {
	var col models.CashCollection
	if err := h.DB.First(&col, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Data setoran tidak ditemukan"})
		return
	}
	uid := c.MustGet("user_id").(uint)
	now := time.Now()
	col.DepositStatus = "verified"
	col.DepositedAt = &now
	col.VerifiedBy = &uid
	col.VerifiedAt = &now
	h.DB.Save(&col)

	// Reduce AR invoice remaining if linked
	if col.InvoiceARID != nil {
		var inv models.InvoiceAR
		if err := h.DB.First(&inv, *col.InvoiceARID).Error; err == nil {
			inv.PaidAmount += col.Amount
			inv.Remaining = inv.Amount - inv.PaidAmount
			if inv.Remaining <= 0 {
				inv.Remaining = 0
				inv.Status = "paid"
			} else {
				inv.Status = "partial"
			}
			h.DB.Save(&inv)
		}
	}

	recordAudit(h.DB, c, "VERIFY_DEPOSIT", "CashCollection", col.ReceiptNo, fmt.Sprintf("Verifikasi setoran tunai Rp %.0f", col.Amount))
	c.JSON(http.StatusOK, gin.H{"data": col})
}

// --- Hutang Usaha (AP) ---
func (h *FinanceHandler) ListPayablesAP(c *gin.Context) {
	var list []models.PayableAP
	h.DB.Preload("Vendor").Order("due_date asc").Find(&list)
	c.JSON(http.StatusOK, gin.H{"data": list})
}

func (h *FinanceHandler) ApprovePayableAP(c *gin.Context) {
	var ap models.PayableAP
	if err := h.DB.First(&ap, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Hutang usaha tidak ditemukan"})
		return
	}
	uid := c.MustGet("user_id").(uint)
	now := time.Now()
	ap.Status = "paid"
	ap.PaidAmount = ap.Amount
	ap.Remaining = 0
	ap.ApprovedBy = &uid
	ap.ApprovedAt = &now
	h.DB.Save(&ap)

	recordAudit(h.DB, c, "APPROVE_AP", "PayableAP", ap.BillNo, fmt.Sprintf("Approval pembayaran hutang %s Rp %.0f", ap.BillNo, ap.Amount))
	c.JSON(http.StatusOK, gin.H{"data": ap})
}
