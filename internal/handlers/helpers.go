package handlers

import (
	"fmt"

	"santani-sfa-api/internal/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func recordAudit(db *gorm.DB, c *gin.Context, action, entity string, entityID interface{}, detail string) {
	var uidPtr *uint
	if v, ok := c.Get("user_id"); ok {
		id := v.(uint)
		uidPtr = &id
	}
	uName, _ := c.Get("user_name")
	uRole, _ := c.Get("user_role")

	nameStr, _ := uName.(string)
	roleStr := ""
	if r, ok := uRole.(models.RoleType); ok {
		roleStr = string(r)
	}

	db.Create(&models.AuditLog{
		UserID:    uidPtr,
		UserName:  nameStr,
		UserRole:  roleStr,
		Action:    action,
		Entity:    entity,
		EntityID:  fmt.Sprintf("%v", entityID),
		Detail:    detail,
		IPAddress: c.ClientIP(),
	})
}
