package handlers

import (
	"net/http"

	"santani-sfa-api/internal/models"
	"santani-sfa-api/internal/services/accurate"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type AccurateHandler struct {
	DB *gorm.DB
}

func (h *AccurateHandler) GetConfig(c *gin.Context) {
	var cfg models.AccurateConfig
	if err := h.DB.First(&cfg).Error; err != nil {
		cfg = models.AccurateConfig{Mode: "mock", AutoSyncMinutes: 15, IsConnected: true}
		h.DB.Create(&cfg)
	}
	cfg.HasClientSecret = cfg.ClientSecret != ""
	cfg.HasDesktopPass = cfg.DesktopPassword != ""
	c.JSON(http.StatusOK, gin.H{"data": cfg})
}

func (h *AccurateHandler) UpdateConfig(c *gin.Context) {
	var cfg models.AccurateConfig
	if err := h.DB.First(&cfg).Error; err != nil {
		h.DB.Create(&cfg)
	}
	var req struct {
		Mode            string `json:"mode"`
		CompanyDBName   string `json:"company_db_name"`
		ClientID        string `json:"client_id"`
		ClientSecret    string `json:"client_secret"`
		RedirectURI     string `json:"redirect_uri"`
		Host            string `json:"host"`
		SessionID       string `json:"session_id"`
		AccessToken     string `json:"access_token"`
		RefreshToken    string `json:"refresh_token"`
		FirebirdDSN     string `json:"firebird_dsn"`
		DesktopUsername string `json:"desktop_username"`
		DesktopPassword string `json:"desktop_password"`
		AutoSyncMinutes int    `json:"auto_sync_minutes"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if req.Mode != "" {
		cfg.Mode = req.Mode
	}
	if req.CompanyDBName != "" {
		cfg.CompanyDBName = req.CompanyDBName
	}
	if req.ClientID != "" {
		cfg.ClientID = req.ClientID
	}
	if req.ClientSecret != "" {
		cfg.ClientSecret = req.ClientSecret
	}
	if req.RedirectURI != "" {
		cfg.RedirectURI = req.RedirectURI
	}
	if req.Host != "" {
		cfg.Host = req.Host
	}
	if req.SessionID != "" {
		cfg.SessionID = req.SessionID
	}
	if req.AccessToken != "" {
		cfg.AccessToken = req.AccessToken
	}
	if req.RefreshToken != "" {
		cfg.RefreshToken = req.RefreshToken
	}
	if req.FirebirdDSN != "" {
		cfg.FirebirdDSN = req.FirebirdDSN
	}
	if req.DesktopUsername != "" {
		cfg.DesktopUsername = req.DesktopUsername
	}
	if req.DesktopPassword != "" {
		cfg.DesktopPassword = req.DesktopPassword
	}
	if req.AutoSyncMinutes > 0 {
		cfg.AutoSyncMinutes = req.AutoSyncMinutes
	}
	h.DB.Save(&cfg)

	conn := accurate.NewConnector(cfg.Mode)
	ok, msg := conn.TestConnection(&cfg)
	cfg.IsConnected = ok
	h.DB.Save(&cfg)
	cfg.HasClientSecret = cfg.ClientSecret != ""
	cfg.HasDesktopPass = cfg.DesktopPassword != ""

	recordAudit(h.DB, c, "UPDATE_ACCURATE_CONFIG", "AccurateConfig", cfg.ID, "Mode integrasi diubah ke "+cfg.Mode)
	c.JSON(http.StatusOK, gin.H{"data": cfg, "test_ok": ok, "test_message": msg})
}

func (h *AccurateHandler) TriggerSync(c *gin.Context) {
	var cfg models.AccurateConfig
	h.DB.First(&cfg)
	conn := accurate.NewConnector(cfg.Mode)
	res, err := conn.PullMasterData(h.DB, &cfg)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error(), "result": res})
		return
	}
	recordAudit(h.DB, c, "ACCURATE_SYNC", "Accurate", cfg.Mode, res.Message)
	c.JSON(http.StatusOK, gin.H{"data": res})
}

func (h *AccurateHandler) ListSyncLogs(c *gin.Context) {
	var logs []models.AccurateSyncLog
	h.DB.Order("created_at desc").Limit(100).Find(&logs)
	c.JSON(http.StatusOK, gin.H{"data": logs})
}

// ExportAccurate5XML exports approved/synced Sales Orders as an Accurate 5 Desktop XML import file.
func (h *AccurateHandler) ExportAccurate5XML(c *gin.Context) {
	var orders []models.SalesOrder
	h.DB.Preload("Kiosk").Preload("Items").
		Where("status IN ?", []models.OrderStatus{models.OrderApproved, models.OrderSynced, models.OrderShipped}).
		Order("order_date desc").Find(&orders)

	xmlBytes, err := accurate.GenerateAccurate5XML(orders)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.Header("Content-Disposition", `attachment; filename="santani-sales-orders-accurate5.xml"`)
	c.Data(http.StatusOK, "application/xml; charset=utf-8", xmlBytes)
}
