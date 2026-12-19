package repository

import (
	"context"
	"time"
	"todo_api/internal/models"
	"todo_api/internal/utils"

	"github.com/jackc/pgx/v5/pgxpool"
)

func GetUserByEmail(pool *pgxpool.Pool, email string) (*models.User, error) {

	var ctx context.Context
	var cancel context.CancelFunc
	ctx, cancel = context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	utils.PerformOperation(ctx)

	var query string = `
		SELECT id, email, password, created_at, updated_at
		FROM users
		WHERE email = $1
	`

	var user models.User
	err := pool.QueryRow(ctx, query, email).Scan(&user.ID, &user.Email, &user.Password, &user.CreatedAt, &user.UpdatedAt)

	if err != nil {
		return nil, err
	}

	return &user, nil
}

// CreateUser registers an account and its zero-balance G wallet atomically.
// The database UNIQUE constraint on email prevents duplicate accounts.
func CreateUser(pool *pgxpool.Pool, email, passwordHash string) (*models.User, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	const query = `
		WITH new_user AS (
			INSERT INTO users (email, password)
			VALUES ($1, $2)
			RETURNING id, email, created_at, updated_at
		), new_wallet AS (
			INSERT INTO wallets (user_id, currency_code, balance)
			SELECT id, 'G', 0 FROM new_user
			RETURNING user_id
		)
		SELECT u.id, u.email, u.created_at, u.updated_at
		FROM new_user u JOIN new_wallet w ON w.user_id = u.id
	`

	var user models.User

	err := pool.QueryRow(ctx, query, email, passwordHash).Scan(
		&user.ID,
		&user.Email,
		&user.CreatedAt,
		&user.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}

	return &user, nil
}
