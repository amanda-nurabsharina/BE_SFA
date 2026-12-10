package handlers

import (
	"encoding/csv"
	"fmt"
	"net/http"

	"santani-sfa-api/internal/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type ReportHandler struct {
	DB *gorm.DB
}

func (h *ReportHandler) ListAuditLogs(c *gin.Context) {
	var logs []models.AuditLog
	h.DB.Order("created_at desc").Limit(150).Find(&logs)
	c.JSON(http.StatusOK, gin.H{"data": logs})
}

func (h *ReportHandler) ExportSalesCSV(c *gin.Context) {
	var orders []models.SalesOrder
	h.DB.Preload("Kiosk").Preload("Sales").Order("order_date desc").Find(&orders)

	c.Header("Content-Type", "text/csv; charset=utf-8")
	c.Header("Content-Disposition", `attachment; filename="laporan-po-santani.csv"`)

	w := csv.NewWriter(c.Writer)
	_ = w.Write([]string{"No PO", "Tanggal", "Kios", "Sales", "Status", "Omzet (Rp)", "Snapshot HPP (Rp)", "Est. Laba Kotor (Rp)", "Accurate SO"})
	for _, o := range orders {
		kioskName := "-"
		if o.Kiosk != nil {
			kioskName = o.Kiosk.Name
		}
		salesName := "-"
		if o.Sales != nil {
			salesName = o.Sales.Name
		}
		_ = w.Write([]string{
			o.OrderNo,
			o.OrderDate.Format("2006-01-02"),
			kioskName,
			salesName,
			string(o.Status),
			fmt.Sprintf("%.0f", o.Subtotal),
			fmt.Sprintf("%.0f", o.TotalHPP),
			fmt.Sprintf("%.0f", o.EstimatedProfit),
			o.AccurateSONo,
		})
	}
	w.Flush()
}
