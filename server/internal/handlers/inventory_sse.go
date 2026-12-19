package handlers

import (
	"context"
	"errors"
	"io"
	"net/http"
	"time"

	"todo_api/internal/config"
	"todo_api/internal/stream"

	"github.com/gin-gonic/gin"
)

func InventorySSEHandler(cfg *config.Config, hub *stream.InventoryEvents, shutdown context.Context) gin.HandlerFunc {
	return func(c *gin.Context) {
		ownerID, err := getUserIDFromCookie(c, cfg)
		if err != nil {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
			return
		}
		events, unsubscribe, err := hub.Subscribe(ownerID)
		if err != nil {
			status := http.StatusServiceUnavailable
			if errors.Is(err, stream.ErrInventoryStreamLimit) {
				status = http.StatusTooManyRequests
			}
			c.Header("Retry-After", "30")
			c.JSON(status, gin.H{"error": err.Error()})
			return
		}
		defer unsubscribe()

		w := c.Writer
		c.Header("Content-Type", "text/event-stream")
		c.Header("Cache-Control", "no-store")
		c.Header("X-Accel-Buffering", "no")
		controller := http.NewResponseController(w)
		send := func(frame string) error {
			_ = controller.SetWriteDeadline(time.Now().Add(5 * time.Second))
			if _, err := io.WriteString(w, frame); err != nil {
				return err
			}
			return controller.Flush()
		}
		// Register before ready so the next snapshot cannot miss a committed change.
		if send("event: inventory.ready\ndata: {}\n\n") != nil {
			return
		}
		heartbeat := time.NewTicker(25 * time.Second)
		defer heartbeat.Stop()
		// Reconnecting periodically also revalidates the authenticated session.
		expires := time.NewTimer(15 * time.Minute)
		defer expires.Stop()
		for {
			select {
			case <-c.Request.Context().Done():
				return
			case <-shutdown.Done():
				return
			case <-expires.C:
				return
			case <-events:
				if send("event: inventory.changed\ndata: {}\n\n") != nil {
					return
				}
			case <-heartbeat.C:
				if send(": ping\n\n") != nil {
					return
				}
			}
		}
	}
}
