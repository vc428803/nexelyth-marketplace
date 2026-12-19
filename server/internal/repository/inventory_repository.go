package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"todo_api/internal/models"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// InventorySnapshot reads the validator and any items from the same database snapshot.
type InventorySnapshot struct {
	ETag        string
	Items       []models.InventoryItemResponse
	NotModified bool
}

func GetInventorySnapshot(ctx context.Context, pool *pgxpool.Pool, ownerID string, matches func(string) bool) (InventorySnapshot, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	tx, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return InventorySnapshot{}, err
	}
	defer tx.Rollback(ctx)

	var version string
	err = tx.QueryRow(ctx, `
        SELECT COALESCE((SELECT version::text FROM inventory_versions WHERE owner_id = $1), '0')
    `, ownerID).Scan(&version)
	if err != nil {
		return InventorySnapshot{}, fmt.Errorf("read inventory version: %w", err)
	}

	snapshot := InventorySnapshot{ETag: fmt.Sprintf(`W/"inventory-v1:%s:%s"`, ownerID, version)}
	if matches(snapshot.ETag) {
		snapshot.NotModified = true
		return snapshot, nil
	}
	snapshot.Items, err = readInventoryItems(ctx, tx, ownerID)
	return snapshot, err
}

func readInventoryItems(ctx context.Context, tx pgx.Tx, ownerID string) ([]models.InventoryItemResponse, error) {
	// JOIN 物品定義表，取得前端需要顯示的資料
	query := `
		SELECT
			i.id,
			d.item_code,
			d.name,
			COALESCE(d.description, ''),
			COALESCE(d.image_url, ''),
			d.category,
			d.is_tradeable,
			i.status
		FROM inventory_items i
		INNER JOIN item_definitions d
			ON i.item_definition_id = d.id
		WHERE i.owner_id = $1
		ORDER BY i.created_at DESC, i.id DESC
	`

	rows, err := tx.Query(ctx, query, ownerID)
	if err != nil {
		return nil, fmt.Errorf(
			"query inventory items: %w",
			err,
		)
	}
	defer rows.Close()

	items := make([]models.InventoryItemResponse, 0)

	for rows.Next() {
		var item models.InventoryItemResponse

		err := rows.Scan(
			&item.ID,
			&item.ItemCode,
			&item.Name,
			&item.Description,
			&item.ImageURL,
			&item.Category,
			&item.IsTradeable,
			&item.Status,
		)

		if err != nil {
			return nil, fmt.Errorf(
				"scan inventory item: %w",
				err,
			)
		}

		items = append(items, item)
	}

	// 檢查迭代過程中是否發生錯誤
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf(
			"iterate inventory items: %w",
			err,
		)
	}

	return items, nil
}

func SetInventoryTradeState(ctx context.Context, pool *pgxpool.Pool, ownerID, itemID, target string) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	from := "AVAILABLE"
	if target == "AVAILABLE" {
		from = "TRADE_READY"
	}
	tag, err := pool.Exec(ctx, `
        UPDATE inventory_items i
        SET status = $4, updated_at = NOW()
        FROM item_definitions d
        WHERE i.id = $1 AND i.owner_id = $2 AND i.item_definition_id = d.id
          AND i.status IN ($3, $4)
          AND ($4 = 'AVAILABLE' OR d.is_tradeable)
    `, itemID, ownerID, from, target)
	return tag.RowsAffected() == 1, err
}

// SetInventoryEquipment keeps the main hand and the auction states mutually exclusive.
func SetInventoryEquipment(ctx context.Context, pool *pgxpool.Pool, ownerID, itemID, target string) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	tx, err := pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)

	var lockedOwner string
	if err := tx.QueryRow(ctx, "SELECT id FROM users WHERE id = $1 FOR NO KEY UPDATE", ownerID).Scan(&lockedOwner); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	var status string
	err = tx.QueryRow(ctx, `
        SELECT i.status
        FROM inventory_items i JOIN item_definitions d ON d.id = i.item_definition_id
        WHERE i.id = $1 AND i.owner_id = $2 AND d.item_code = 'FORGED_SHORT_SWORD'
        FOR UPDATE OF i
    `, itemID, ownerID).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if status != "AVAILABLE" && status != "EQUIPPED" {
		return false, nil
	}
	if target == "EQUIPPED" {
		_, err = tx.Exec(ctx, `
            UPDATE inventory_items SET status = 'AVAILABLE', updated_at = NOW()
            WHERE owner_id = $1 AND status = 'EQUIPPED' AND id <> $2
        `, ownerID, itemID)
		if err != nil {
			return false, err
		}
	}
	_, err = tx.Exec(ctx, "UPDATE inventory_items SET status = $2, updated_at = NOW() WHERE id = $1", itemID, target)
	if err != nil {
		return false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return false, err
	}
	return true, nil
}
