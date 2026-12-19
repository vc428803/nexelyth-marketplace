package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const orchardRewardGold = 2000

var ErrOrchardTutorialOrder = errors.New("orchard tutorial step is not available")

type OrchardTutorial struct {
	Stage        int16   `json:"stage"`
	RewardGold   int     `json:"reward_gold"`
	RewardItemID *string `json:"reward_item_id"`
}

func GetOrchardTutorial(ctx context.Context, pool *pgxpool.Pool, userID string) (OrchardTutorial, error) {
	result := OrchardTutorial{RewardGold: orchardRewardGold}
	err := pool.QueryRow(ctx, `
		SELECT stage, reward_item_id FROM orchard_tutorials WHERE user_id=$1
	`, userID).Scan(&result.Stage, &result.RewardItemID)
	if errors.Is(err, pgx.ErrNoRows) {
		err = nil
	}
	return result, err
}

func AdvanceOrchardTutorial(ctx context.Context, pool *pgxpool.Pool, userID string, stage int16) (OrchardTutorial, error) {
	result := OrchardTutorial{RewardGold: orchardRewardGold}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return result, err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `
		INSERT INTO orchard_tutorials (user_id) VALUES ($1) ON CONFLICT (user_id) DO NOTHING
	`, userID); err != nil {
		return result, err
	}
	if err := tx.QueryRow(ctx, `
		SELECT stage, reward_item_id FROM orchard_tutorials WHERE user_id=$1 FOR UPDATE
	`, userID).Scan(&result.Stage, &result.RewardItemID); err != nil {
		return result, err
	}
	if stage <= result.Stage {
		return result, nil
	}
	if stage != result.Stage+1 || stage > 3 {
		return result, ErrOrchardTutorialOrder
	}

	if stage == 3 {
		var itemID, walletID string
		var balance int64
		if err := tx.QueryRow(ctx, `
			UPDATE wallets SET balance=balance+$2, updated_at=now()
			WHERE user_id=$1 AND currency_code='G' RETURNING id,balance
		`, userID, orchardRewardGold).Scan(&walletID, &balance); err != nil {
			return result, fmt.Errorf("grant orchard gold: %w", err)
		}
		if err := tx.QueryRow(ctx, `
			INSERT INTO inventory_items (owner_id, item_definition_id)
			SELECT $1, id FROM item_definitions
			WHERE item_code='FORGED_SHORT_SWORD' AND category='equipment' AND is_tradeable
			RETURNING id
		`, userID).Scan(&itemID); err != nil {
			return result, fmt.Errorf("grant orchard sword: %w", err)
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO wallet_transactions (wallet_id,amount_delta,balance_after,transaction_type,reference_id)
			VALUES ($1,$2,$3,'REWARD',$4)
		`, walletID, orchardRewardGold, balance, itemID); err != nil {
			return result, err
		}
		result.RewardItemID = &itemID
	}

	if _, err := tx.Exec(ctx, `
		UPDATE orchard_tutorials SET stage=$2,reward_item_id=$3 WHERE user_id=$1
	`, userID, stage, result.RewardItemID); err != nil {
		return result, err
	}
	if err := tx.Commit(ctx); err != nil {
		return result, err
	}
	result.Stage = stage
	return result, nil
}
