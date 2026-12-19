INSERT INTO wallets (user_id, currency_code, balance)
SELECT id, 'G', 0 FROM users
ON CONFLICT (user_id) DO NOTHING;
