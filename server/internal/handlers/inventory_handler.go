package handlers

import (
	"net/http"
	"strings"

	"todo_api/internal/config"
	"todo_api/internal/repository"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

// GetMyInventoryHandler
// 查詢目前登入玩家的 Marketplace 背包
func GetMyInventoryHandler(
	pool *pgxpool.Pool,
	cfg *config.Config,
) gin.HandlerFunc {
	return func(c *gin.Context) {

		// 沿用競拍系統的 JWT Cookie 驗證
		userID, err := getUserIDFromCookie(c, cfg)
		if err != nil {
			c.JSON(http.StatusUnauthorized, gin.H{
				"error": "unauthorized",
			})
			return
		}

		validators := c.Request.Header.Values("If-None-Match")
		snapshot, err := repository.GetInventorySnapshot(c.Request.Context(), pool, userID, func(tag string) bool {
			return matchesInventoryETag(validators, tag)
		})
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{
				"error": "failed to load inventory",
			})
			return
		}

		c.Header("ETag", snapshot.ETag)
		c.Header("Cache-Control", "private, no-cache")
		c.Writer.Header().Add("Vary", "Cookie")
		if snapshot.NotModified {
			c.Status(http.StatusNotModified)
			return
		}
		c.JSON(http.StatusOK, gin.H{"data": snapshot.Items})
	}
}

func matchesInventoryETag(headers []string, etag string) bool {
	// Inventory entity tags use weak comparison. Our tags never contain commas.
	target := strings.TrimPrefix(etag, "W/")
	for _, header := range headers {
		for _, candidate := range strings.Split(header, ",") {
			candidate = strings.TrimSpace(candidate)
			if candidate == "*" || strings.TrimPrefix(candidate, "W/") == target {
				return true
			}
		}
	}
	return false
}

func SetInventoryTradeStateHandler(pool *pgxpool.Pool, cfg *config.Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		ownerID, err := getUserIDFromCookie(c, cfg)
		if err != nil {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
			return
		}
		var itemID pgtype.UUID
		if err := itemID.Scan(c.Param("id")); err != nil || !itemID.Valid {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid inventory id"})
			return
		}
		var body struct {
			Status string `json:"status" binding:"required,oneof=TRADE_READY AVAILABLE"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid trade state"})
			return
		}
		updated, err := repository.SetInventoryTradeState(c.Request.Context(), pool, ownerID, c.Param("id"), body.Status)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "could not update trade state"})
			return
		}
		if !updated {
			c.JSON(http.StatusConflict, gin.H{"error": "item is not eligible for this trade state"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": body.Status})
	}
}

func SetInventoryEquipmentHandler(pool *pgxpool.Pool, cfg *config.Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		ownerID, err := getUserIDFromCookie(c, cfg)
		if err != nil {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
			return
		}
		var itemID pgtype.UUID
		if err := itemID.Scan(c.Param("id")); err != nil || !itemID.Valid {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid inventory id"})
			return
		}
		var body struct {
			Status string `json:"status" binding:"required,oneof=EQUIPPED AVAILABLE"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid equipment state"})
			return
		}
		updated, err := repository.SetInventoryEquipment(c.Request.Context(), pool, ownerID, c.Param("id"), body.Status)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "could not update equipment state"})
			return
		}
		if !updated {
			c.JSON(http.StatusConflict, gin.H{"error": "item is not eligible for this equipment state"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": body.Status})
	}
}
