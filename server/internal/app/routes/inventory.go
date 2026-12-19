package routes

import (
	"context"
	"todo_api/internal/config"
	"todo_api/internal/handlers"
	"todo_api/internal/stream"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
)

// RegisterInventoryRoutes 註冊 Marketplace 背包相關 API
func RegisterInventoryRoutes(
	router *gin.Engine,
	pool *pgxpool.Pool,
	cfg *config.Config,
	inventoryEvents *stream.InventoryEvents,
	shutdown context.Context,
) {
	tutorial := router.Group("/api/quests/orchard")
	tutorial.GET("", handlers.OrchardTutorialHandler(pool, cfg, 0))
	tutorial.POST("/begin", handlers.OrchardTutorialHandler(pool, cfg, 1))
	tutorial.POST("/practice", handlers.OrchardTutorialHandler(pool, cfg, 2))
	tutorial.POST("/claim", handlers.OrchardTutorialHandler(pool, cfg, 3))
	router.GET("/api/inventory/me/events", handlers.InventorySSEHandler(cfg, inventoryEvents, shutdown))
	router.PATCH("/api/inventory/:id/trade-state", handlers.SetInventoryTradeStateHandler(pool, cfg))
	router.PATCH("/api/inventory/:id/equipment", handlers.SetInventoryEquipmentHandler(pool, cfg))

	// 查詢目前登入玩家的背包
	router.GET(
		"/api/inventory/me",
		handlers.GetMyInventoryHandler(pool, cfg),
	)
}
