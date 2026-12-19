package stream

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
)

const inventoryChannel = "marketplace_inventory_changed"
const inventoryStreamsPerAccount = 4

var ErrInventoryStreamUnavailable = errors.New("inventory event listener unavailable")
var ErrInventoryStreamLimit = errors.New("too many inventory event streams")

// InventoryEvents fans committed changes out to the owner's open panels.
// A full channel already has an invalidation waiting, so another is redundant.
type InventoryEvents struct {
	mu          sync.Mutex
	ready       bool
	subscribers map[string]map[chan struct{}]struct{}
}

func NewInventoryEvents() *InventoryEvents {
	return &InventoryEvents{subscribers: make(map[string]map[chan struct{}]struct{})}
}

func (h *InventoryEvents) Subscribe(ownerID string) (<-chan struct{}, func(), error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.ready {
		return nil, nil, ErrInventoryStreamUnavailable
	}
	subscriptions := h.subscribers[ownerID]
	if len(subscriptions) >= inventoryStreamsPerAccount {
		return nil, nil, ErrInventoryStreamLimit
	}
	if subscriptions == nil {
		subscriptions = make(map[chan struct{}]struct{})
		h.subscribers[ownerID] = subscriptions
	}
	pending := make(chan struct{}, 1)
	subscriptions[pending] = struct{}{}
	return pending, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		delete(subscriptions, pending)
		if len(subscriptions) == 0 {
			delete(h.subscribers, ownerID)
		}
	}, nil
}

func (h *InventoryEvents) setReady(ready bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.ready = ready
	if ready {
		// A listener reconnect may have missed commits. Existing streams revalidate once.
		for _, subscriptions := range h.subscribers {
			signalInventory(subscriptions)
		}
	}
}

func (h *InventoryEvents) publish(ownerID string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	signalInventory(h.subscribers[ownerID])
}

func signalInventory(subscriptions map[chan struct{}]struct{}) {
	for pending := range subscriptions {
		select {
		case pending <- struct{}{}:
		default:
		}
	}
}

// Listen uses one direct PostgreSQL session per API process, shared by all HTTP streams.
func (h *InventoryEvents) Listen(ctx context.Context, databaseURL string) {
	cfg, err := pgx.ParseConfig(databaseURL)
	if err != nil {
		slog.Error("Invalid inventory listener connection configuration")
		return
	}
	hostLabel, _, _ := strings.Cut(cfg.Host, ".")
	if strings.HasSuffix(hostLabel, "-pooler") {
		slog.Warn("Inventory events require a direct PostgreSQL connection", "setting", "POSTGRES_LISTEN_URL")
		return
	}

	for ctx.Err() == nil {
		err := h.listen(ctx, cfg)
		if ctx.Err() != nil {
			return
		}
		// Avoid logging the connection string or credentials from connection errors.
		slog.Warn("Inventory notification listener interrupted", "errorType", fmt.Sprintf("%T", err))
		select {
		case <-ctx.Done():
			return
		case <-time.After(5 * time.Second):
		}
	}
}

func (h *InventoryEvents) listen(ctx context.Context, cfg *pgx.ConnConfig) error {
	connectCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	conn, err := pgx.ConnectConfig(connectCtx, cfg)
	if err != nil {
		return err
	}
	defer func() {
		closeCtx, stop := context.WithTimeout(context.Background(), time.Second)
		defer stop()
		_ = conn.Close(closeCtx)
	}()
	if _, err := conn.Exec(connectCtx, "LISTEN "+inventoryChannel); err != nil {
		return err
	}
	cancel()
	h.setReady(true)
	defer h.setReady(false)
	for {
		notification, err := conn.WaitForNotification(ctx)
		if err != nil {
			return err
		}
		h.publish(notification.Payload)
	}
}
