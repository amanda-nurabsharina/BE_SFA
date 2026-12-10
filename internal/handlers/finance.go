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

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type FinanceHandler struct {
	DB  *gorm.DB
	Cfg *config.Config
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

// BatchVerifyDeposits confirms one or more cash collections handed over to office with a mandatory proof photo.
func (h *FinanceHandler) BatchVerifyDeposits(c *gin.Context) {
	idsRaw := strings.TrimSpace(c.PostForm("ids"))
	if idsRaw == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Pilih minimal 1 transaksi kas tunai"})
		return
	}
	photo, err := c.FormFile("photo")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Foto bukti serah-terima setoran tunai wajib diunggah"})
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
	fname := fmt.Sprintf("setor-%d%s", time.Now().Unix(), ext)
	dst := filepath.Join(uploadDir, fname)
	if err := c.SaveUploadedFile(photo, dst); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal menyimpan foto bukti setoran"})
		return
	}
	proofURL := fmt.Sprintf("%s/uploads/%s", publicURL, fname)

	receiptRef := strings.TrimSpace(c.PostForm("receipt_no"))
	notes := strings.TrimSpace(c.PostForm("notes"))
	receiverOffice := strings.TrimSpace(c.PostForm("received_by"))

	uid := c.MustGet("user_id").(uint)
	now := time.Now()
	var verifiedCount int
	var totalAmt float64

	for _, idStr := range strings.Split(idsRaw, ",") {
		id, err := strconv.Atoi(strings.TrimSpace(idStr))
		if err != nil || id <= 0 {
			continue
		}
		var col models.CashCollection
		if err := h.DB.First(&col, id).Error; err != nil {
			continue
		}
		col.DepositStatus = "verified"
		col.DepositProofURL = proofURL
		col.DepositedAt = &now
		col.VerifiedBy = &uid
		col.VerifiedAt = &now
		if receiptRef != "" {
			col.ReceiptNo = receiptRef
		}
		if notes != "" || receiverOffice != "" {
			extra := strings.TrimSpace(receiverOffice + " — " + notes)
			if col.Notes != "" {
				col.Notes = col.Notes + " | Kantor: " + extra
			} else {
				col.Notes = "Kantor: " + extra
			}
		}
		h.DB.Save(&col)
		verifiedCount++
		totalAmt += col.Amount
	}

	recordAudit(h.DB, c, "BATCH_VERIFY_DEPOSIT", "CashCollection", receiptRef, fmt.Sprintf("Konfirmasi %d setoran tunai total Rp %.0f", verifiedCount, totalAmt))
	c.JSON(http.StatusOK, gin.H{"verified_count": verifiedCount, "total_amount": totalAmt, "proof_url": proofURL})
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
