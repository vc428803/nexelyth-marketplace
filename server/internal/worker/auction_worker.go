package worker

import (
	"context"
	"log/slog"
	"time"

	"todo_api/internal/repository"
	"todo_api/internal/stream"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	// 每 5 秒開始一輪到期檢查。
	auctionCheckInterval = 5 * time.Second

	// 單次查詢逾時
	auctionQueryTimeout = 15 * time.Second

	// 每次最多取出 100 筆待結算拍賣
	auctionBatchSize = 100
)

// StartAuctionWorker 啟動拍賣結算背景工作。
//
// 執行流程：
// 1. 啟動時立即檢查逾期拍賣
// 2. 每 5 秒重新掃描到期拍賣
// 3. 收到 ctx.Done() 後停止
func StartAuctionWorker(
	ctx context.Context,
	pool *pgxpool.Pool,
	auctionHub *stream.AuctionEventHub,
) {
	slog.Info(
		"Auction worker started",
		"interval", auctionCheckInterval.String(),
	)

	// ========================================
	// 1. 啟動立即補結算
	// ========================================
	if ctx.Err() != nil {
		return
	}

	checkExpiredAuctions(ctx, pool, auctionHub)

	// ========================================
	// 2. 建立定期檢查 Ticker
	// ========================================
	ticker := time.NewTicker(auctionCheckInterval)
	defer ticker.Stop()

	// ========================================
	// 3. 持續等待排程或取消訊號
	// ========================================
	for {
		select {
		case <-ctx.Done():
			slog.Info("Auction worker cancelled")
			return

		case <-ticker.C:
			// 避免取消訊號與 Ticker 同時觸發時，
			// 又開始新的資料庫查詢。
			if ctx.Err() != nil {
				return
			}

			checkExpiredAuctions(ctx, pool, auctionHub)
		}
	}
}

type dueAuction struct {
	ID      string
	EndTime time.Time
}

func checkExpiredAuctions(ctx context.Context, pool *pgxpool.Pool, auctionHub *stream.AuctionEventHub) {
	cutoff := time.Now()
	var after dueAuction
	for ctx.Err() == nil {
		batch, err := loadExpiredBatch(ctx, pool, cutoff, after)
		if err != nil {
			if ctx.Err() == nil {
				slog.Error("Failed to load expired auctions", "error", err)
			}
			return
		}
		if len(batch) == 0 {
			return
		}
		settleExpiredBatch(ctx, pool, auctionHub, batch)
		if len(batch) < auctionBatchSize {
			return
		}
		// Advance even when an individual settlement fails. The next sweep retries it.
		after = batch[len(batch)-1]
	}
}

func loadExpiredBatch(ctx context.Context, pool *pgxpool.Pool, cutoff time.Time, after dueAuction) ([]dueAuction, error) {
	queryCtx, cancel := context.WithTimeout(ctx, auctionQueryTimeout)
	defer cancel()

	var afterEnd *time.Time
	var afterID *string
	if after.ID != "" {
		afterEnd, afterID = &after.EndTime, &after.ID
	}
	rows, err := pool.Query(queryCtx, `
		SELECT id, end_time
		FROM auction_listings
		WHERE status = 'active' AND end_time <= $1
		  AND ($2::timestamptz IS NULL OR (end_time, id) > ($2, $3::uuid))
		ORDER BY end_time, id
		LIMIT $4
	`, cutoff, afterEnd, afterID, auctionBatchSize)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[dueAuction])
}

func settleExpiredBatch(ctx context.Context, pool *pgxpool.Pool, auctionHub *stream.AuctionEventHub, batch []dueAuction) {
	successCount := 0
	failedCount := 0
	skippedCount := 0

	for _, auction := range batch {
		listingID := auction.ID

		// 每筆結算前檢查取消訊號。
		if ctx.Err() != nil {
			slog.Info(
				"Auction settlement batch cancelled",
				"success", successCount,
				"failed", failedCount,
				"skipped", skippedCount,
			)
			return
		}

		// 執行結算，直接取得本次交易結果。
		result, err := repository.SettleAuctionWithResult(
			ctx,
			pool,
			listingID,
		)

		if err != nil {
			// 關閉時取消的操作不視為一般失敗。
			if ctx.Err() != nil {
				slog.Info(
					"Auction settlement interrupted",
					"listingID", listingID,
				)
				return
			}

			failedCount++

			slog.Error(
				"Auction settlement failed",
				"listingID", listingID,
				"error", err,
			)

			// 單筆失敗不阻止其他拍賣結算。
			continue
		}

		// 已結算過的拍賣，不重複發布 SSE。
		if !result.Settled {
			skippedCount++

			slog.Info(
				"Auction already settled, skipping SSE event",
				"listingID", listingID,
				"status", result.Status,
			)
			continue
		}

		// Repository 已確認本次 Transaction Commit 成功。
		successCount++

		slog.Info(
			"Auction settlement completed",
			"listingID", listingID,
			"status", result.Status,
		)

		// 直接使用 Repository 回傳的最終狀態。
		// 不需要重新查詢 GetAuctionListingByID()。
		if !publishAuctionSettlementEvent(
			auctionHub,
			listingID,
			result.Status,
		) {
			slog.Warn(
				"Unexpected auction status after settlement",
				"listingID", listingID,
				"status", result.Status,
			)
			continue
		}

		slog.Info(
			"Auction settlement SSE event published",
			"listingID", listingID,
			"status", result.Status,
		)
	}

	// ========================================
	// 7. 輸出本次執行結果
	// ========================================
	slog.Info(
		"Auction settlement batch finished",
		"total", len(batch),
		"success", successCount,
		"failed", failedCount,
		"skipped", skippedCount,
	)
}

func publishAuctionSettlementEvent(
	hub *stream.AuctionEventHub,
	listingID string,
	status string,
) bool {
	var eventType string

	switch status {
	case "completed":
		eventType = "auction.completed"

	case "expired":
		eventType = "auction.expired"

	default:
		return false
	}

	hub.Publish(stream.AuctionEvent{
		Type:      eventType,
		ListingID: listingID,
		Timestamp: time.Now().UTC(),
	})

	return true
}
