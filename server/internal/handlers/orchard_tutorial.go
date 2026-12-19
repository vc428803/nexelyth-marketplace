package handlers

import (
	"errors"
	"log/slog"
	"net/http"
	"todo_api/internal/config"
	"todo_api/internal/repository"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
)

func OrchardTutorialHandler(pool *pgxpool.Pool, cfg *config.Config, stage int16) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "private, no-store")
		userID, err := getUserIDFromCookie(c, cfg)
		if err != nil {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
			return
		}
		var tutorial repository.OrchardTutorial
		if stage == 0 {
			tutorial, err = repository.GetOrchardTutorial(c.Request.Context(), pool, userID)
		} else {
			tutorial, err = repository.AdvanceOrchardTutorial(c.Request.Context(), pool, userID, stage)
		}
		if errors.Is(err, repository.ErrOrchardTutorialOrder) {
			c.JSON(http.StatusConflict, gin.H{"error": err.Error(), "data": tutorial})
			return
		}
		if err != nil {
			slog.Error("Orchard tutorial update failed", "stage", stage, "error", err)
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "orchard tutorial unavailable"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"data": tutorial})
	}
}
