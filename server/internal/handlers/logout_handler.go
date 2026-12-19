package handlers

import (
	"net/http"
	"todo_api/internal/config"

	"github.com/gin-gonic/gin"
)

func LogoutHandler(cfg *config.Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.SetSameSite(http.SameSiteLaxMode)
		c.SetCookie("token", "", -1, "/", "", cfg.WebDir != "", true)
		c.JSON(http.StatusOK, gin.H{"message": "logout success"})
	}
}
