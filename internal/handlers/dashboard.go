package handlers

import (
	"net/http"
	"time"

	"santani-sfa-api/internal/models"
	"santani-sfa-api/internal/services"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type DashboardHandler struct {
	DB *gorm.DB
}

func (h *DashboardHandler) Executive(c *gin.Context) {
	data, err := services.BuildExecutiveDashboard(h.DB)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": data})
}

func (h *DashboardHandler) SalesSummary(c *gin.Context) {
	uid := c.MustGet("user_id").(uint)
	now := time.Now()
	startMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.Local)

	var user models.User
	h.DB.First(&user, uid)

	var omzet float64
	var poCount, visitCount int64
	h.DB.Model(&models.SalesOrder{}).
		Where("sales_id = ? AND order_date >= ? AND status != ?", uid, startMonth, models.OrderRejected).
		Select("COALESCE(SUM(subtotal), 0)").Scan(&omzet)
	h.DB.Model(&models.SalesOrder{}).
		Where("sales_id = ? AND order_date >= ?", uid, startMonth).Count(&poCount)
	h.DB.Model(&models.SalesVisit{}).
		Where("sales_id = ? AND check_in_at >= ?", uid, startMonth).Count(&visitCount)

	var cashHeld float64
	h.DB.Model(&models.CashCollection{}).
		Where("sales_id = ? AND deposit_status = ?", uid, "held_by_sales").
		Select("COALESCE(SUM(amount), 0)").Scan(&cashHeld)

	c.JSON(http.StatusOK, gin.H{
		"data": gin.H{
			"sales_name":     user.Name,
			"region":         user.Region,
			"monthly_target": user.MonthlyTarget,
			"omzet_month":    omzet,
			"po_count":       poCount,
			"visit_count":    visitCount,
			"cash_held":      cashHeld,
		},
	})
}
