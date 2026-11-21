package repository

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Wallet struct {
	Currency        string `json:"currency"`
	Balance         int64  `json:"balance"`
	ReservedBalance int64  `json:"reserved_balance"`
	TotalBalance    int64  `json:"total_balance"`
}

func GetWalletByUserID(
	ctx context.Context,
	pool *pgxpool.Pool,
	userID string,
) (Wallet, error) {
	var wallet Wallet

	err := pool.QueryRow(ctx, `
		SELECT
			w.currency_code,
			w.balance,
			COALESCE((
				SELECT SUM(afh.amount)
				FROM auction_fund_holds afh
				WHERE afh.bidder_id = w.user_id
				  AND afh.status = 'HELD'
			), 0)
		FROM wallets w
		WHERE w.user_id = $1
		  AND w.currency_code = 'G'
	`, userID).Scan(
		&wallet.Currency,
		&wallet.Balance,
		&wallet.ReservedBalance,
	)

	if err != nil {
		return wallet, err
	}

	wallet.TotalBalance = wallet.Balance + wallet.ReservedBalance

	return wallet, nil
}
