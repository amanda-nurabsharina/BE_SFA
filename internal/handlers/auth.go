package handlers

import (
	"net/http"

	"santani-sfa-api/internal/config"
	"santani-sfa-api/internal/middleware"
	"santani-sfa-api/internal/models"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

type AuthHandler struct {
	DB  *gorm.DB
	Cfg *config.Config
}

func (h *AuthHandler) Login(c *gin.Context) {
	var req struct {
		Email    string `json:"email" binding:"required"`
		Password string `json:"password" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Email dan password wajib diisi"})
		return
	}

	var user models.User
	if err := h.DB.Where("email = ? AND is_active = ?", req.Email, true).First(&user).Error; err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Email atau password salah"})
		return
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.Password)); err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Email atau password salah"})
		return
	}

	token, err := middleware.GenerateToken(&user, h.Cfg.JWTSecret)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal membuat token"})
		return
	}

	h.DB.Create(&models.AuditLog{
		UserID: &user.ID, UserName: user.Name, UserRole: string(user.Role),
		Action: "LOGIN", Entity: "User", EntityID: user.Email,
		Detail: "User berhasil login", IPAddress: c.ClientIP(),
	})

	c.JSON(http.StatusOK, gin.H{"token": token, "user": user})
}

// SwitchRoleDemo allows quick switching between Direktur/Manager/Sales/Admin in dev/demo mode (matches mockup sidebar).
func (h *AuthHandler) SwitchRoleDemo(c *gin.Context) {
	var req struct {
		Role models.RoleType `json:"role" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Role wajib dipilih"})
		return
	}
	var user models.User
	if err := h.DB.Where("role = ? AND is_active = ?", req.Role, true).Order("id asc").First(&user).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "User untuk role tersebut tidak ditemukan"})
		return
	}
	token, err := middleware.GenerateToken(&user, h.Cfg.JWTSecret)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal membuat token"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"token": token, "user": user})
}

func (h *AuthHandler) Me(c *gin.Context) {
	uid := c.MustGet("user_id").(uint)
	var user models.User
	if err := h.DB.First(&user, uid).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "User tidak ditemukan"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"user": user})
}

func (h *AuthHandler) ListUsers(c *gin.Context) {
	var users []models.User
	q := h.DB.Order("id asc")
	if role := c.Query("role"); role != "" {
		q = q.Where("role = ?", role)
	}
	q.Find(&users)
	c.JSON(http.StatusOK, gin.H{"data": users})
}

func (h *AuthHandler) CreateUser(c *gin.Context) {
	var req struct {
		Name          string          `json:"name" binding:"required"`
		Email         string          `json:"email" binding:"required,email"`
		Phone         string          `json:"phone"`
		Password      string          `json:"password" binding:"required,min=6"`
		Role          models.RoleType `json:"role" binding:"required"`
		Region        string          `json:"region"`
		MonthlyTarget float64         `json:"monthly_target"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	hash, _ := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	u := models.User{
		Name: req.Name, Email: req.Email, Phone: req.Phone, PasswordHash: string(hash),
		Role: req.Role, Region: req.Region, MonthlyTarget: req.MonthlyTarget, IsActive: true,
	}
	if err := h.DB.Create(&u).Error; err != nil {
		c.JSON(http.StatusConflict, gin.H{"error": "Email sudah terdaftar"})
		return
	}
	recordAudit(h.DB, c, "CREATE_USER", "User", u.ID, "Menambahkan user "+u.Name+" ("+string(u.Role)+")")
	c.JSON(http.StatusCreated, gin.H{"data": u})
}

func (h *AuthHandler) UpdateUser(c *gin.Context) {
	var u models.User
	if err := h.DB.First(&u, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "User tidak ditemukan"})
		return
	}
	var req struct {
		Name          *string          `json:"name"`
		Phone         *string          `json:"phone"`
		Role          *models.RoleType `json:"role"`
		Region        *string          `json:"region"`
		MonthlyTarget *float64         `json:"monthly_target"`
		IsActive      *bool            `json:"is_active"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if req.Name != nil {
		u.Name = *req.Name
	}
	if req.Phone != nil {
		u.Phone = *req.Phone
	}
	if req.Role != nil {
		u.Role = *req.Role
	}
	if req.Region != nil {
		u.Region = *req.Region
	}
	if req.MonthlyTarget != nil {
		u.MonthlyTarget = *req.MonthlyTarget
	}
	if req.IsActive != nil {
		u.IsActive = *req.IsActive
	}
	h.DB.Save(&u)
	recordAudit(h.DB, c, "UPDATE_USER", "User", u.ID, "Update akses/target user "+u.Name)
	c.JSON(http.StatusOK, gin.H{"data": u})
}
