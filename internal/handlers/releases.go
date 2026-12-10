package handlers

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"santani-sfa-api/internal/config"
	"santani-sfa-api/internal/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type ReleaseHandler struct {
	DB  *gorm.DB
	Cfg *config.Config
}

func (h *ReleaseHandler) List(c *gin.Context) {
	var list []models.AppRelease
	h.DB.Order("version_code desc, id desc").Find(&list)
	for i := range list {
		list[i].DownloadURL = fmt.Sprintf("%s/api/v1/releases/%d/download", h.Cfg.PublicAPIURL, list[i].ID)
	}
	c.JSON(http.StatusOK, gin.H{
		"data":                 list,
		"permanent_latest_url": h.Cfg.PublicAPIURL + "/api/v1/releases/latest/download",
	})
}

func (h *ReleaseHandler) Latest(c *gin.Context) {
	var rel models.AppRelease
	if err := h.DB.Where("is_latest = ?", true).Order("version_code desc, id desc").First(&rel).Error; err != nil {
		c.JSON(http.StatusOK, gin.H{
			"data":                 nil,
			"message":              "Belum ada file APK yang diunggah. Unggah APK melalui menu Distribusi APK di Web Admin.",
			"permanent_latest_url": h.Cfg.PublicAPIURL + "/api/v1/releases/latest/download",
		})
		return
	}
	rel.DownloadURL = h.Cfg.PublicAPIURL + "/api/v1/releases/latest/download"
	c.JSON(http.StatusOK, gin.H{"data": rel})
}

func (h *ReleaseHandler) Upload(c *gin.Context) {
	versionName := strings.TrimSpace(c.PostForm("version_name"))
	versionCodeStr := strings.TrimSpace(c.PostForm("version_code"))
	releaseNotes := strings.TrimSpace(c.PostForm("release_notes"))
	if versionName == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "version_name wajib diisi (contoh: 1.0.0)"})
		return
	}
	versionCode, err := strconv.Atoi(versionCodeStr)
	if err != nil || versionCode <= 0 {
		versionCode = 1
	}

	file, err := c.FormFile("apk")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "File APK wajib diunggah pada field 'apk'"})
		return
	}
	if !strings.HasSuffix(strings.ToLower(file.Filename), ".apk") {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Hanya file berekstensi .apk yang diizinkan"})
		return
	}

	apkDir := filepath.Join(h.Cfg.StorageLocalDir, "apks")
	if err := os.MkdirAll(apkDir, 0o755); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal membuat direktori APK"})
		return
	}

	safeName := fmt.Sprintf("santani-sales-v%s-b%d.apk", strings.ReplaceAll(versionName, " ", ""), versionCode)
	dstPath := filepath.Join(apkDir, safeName)
	if err := c.SaveUploadedFile(file, dstPath); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal menyimpan file APK: " + err.Error()})
		return
	}

	// Mark previous releases as not latest
	h.DB.Model(&models.AppRelease{}).Where("is_latest = ?", true).Update("is_latest", false)

	uName, _ := c.Get("user_name")
	uploader, _ := uName.(string)
	rel := models.AppRelease{
		VersionName:  versionName,
		VersionCode:  versionCode,
		FileName:     safeName,
		FilePath:     dstPath,
		FileSize:     file.Size,
		ReleaseNotes: releaseNotes,
		IsLatest:     true,
		UploadedBy:   uploader,
	}
	h.DB.Create(&rel)
	rel.DownloadURL = h.Cfg.PublicAPIURL + "/api/v1/releases/latest/download"

	recordAudit(h.DB, c, "UPLOAD_APK", "AppRelease", rel.VersionName, "Publish APK Android versi "+rel.VersionName)
	c.JSON(http.StatusCreated, gin.H{"data": rel})
}

func (h *ReleaseHandler) DownloadLatest(c *gin.Context) {
	var rel models.AppRelease
	if err := h.DB.Where("is_latest = ?", true).Order("version_code desc, id desc").First(&rel).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Belum ada APK yang dirilis"})
		return
	}
	h.serveAPK(c, &rel)
}

func (h *ReleaseHandler) DownloadByID(c *gin.Context) {
	var rel models.AppRelease
	if err := h.DB.First(&rel, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Rilis APK tidak ditemukan"})
		return
	}
	h.serveAPK(c, &rel)
}

func (h *ReleaseHandler) serveAPK(c *gin.Context, rel *models.AppRelease) {
	if _, err := os.Stat(rel.FilePath); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "File APK tidak ditemukan di storage server"})
		return
	}
	c.Header("Content-Type", "application/vnd.android.package-archive")
	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, rel.FileName))
	c.File(rel.FilePath)
}
