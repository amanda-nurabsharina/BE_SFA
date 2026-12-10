package handlers

import (
	"net/http"
	"time"

	"santani-sfa-api/internal/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type VisitHandler struct {
	DB *gorm.DB
}

func (h *VisitHandler) List(c *gin.Context) {
	var list []models.SalesVisit
	q := h.DB.Preload("Sales").Preload("Kiosk").Order("check_in_at desc")
	role := c.MustGet("user_role").(models.RoleType)
	uid := c.MustGet("user_id").(uint)
	if role == models.RoleSales {
		q = q.Where("sales_id = ?", uid)
	}
	q.Limit(100).Find(&list)
	c.JSON(http.StatusOK, gin.H{"data": list})
}

func (h *VisitHandler) CheckIn(c *gin.Context) {
	var req struct {
		KioskID   uint    `json:"kiosk_id" binding:"required"`
		Latitude  float64 `json:"latitude" binding:"required"`
		Longitude float64 `json:"longitude" binding:"required"`
		Purpose   string  `json:"purpose"`
		Notes     string  `json:"notes"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	uid := c.MustGet("user_id").(uint)
	purpose := req.Purpose
	if purpose == "" {
		purpose = "order"
	}
	visit := models.SalesVisit{
		SalesID:   uid,
		KioskID:   req.KioskID,
		CheckInAt: time.Now(),
		Latitude:  req.Latitude,
		Longitude: req.Longitude,
		Purpose:   purpose,
		Notes:     req.Notes,
	}
	h.DB.Create(&visit)
	h.DB.Preload("Kiosk").First(&visit, visit.ID)
	recordAudit(h.DB, c, "SALES_CHECKIN", "SalesVisit", visit.ID, "Check-in GPS di kios")
	c.JSON(http.StatusCreated, gin.H{"data": visit})
}
