INSERT INTO item_definitions (item_code, name, description, category, is_tradeable)
VALUES ('FORGED_SHORT_SWORD', '鍛鋼短劍', '完成樺岸果園新手任務獲得的可交易短劍。', 'equipment', true)
ON CONFLICT (item_code) DO NOTHING;

CREATE TABLE IF NOT EXISTS orchard_tutorials (
    user_id UUID PRIMARY KEY REFERENCES users(id) ON DELETE RESTRICT,
    stage SMALLINT NOT NULL DEFAULT 0 CHECK (stage BETWEEN 0 AND 3),
    reward_item_id UUID UNIQUE REFERENCES inventory_items(id) ON DELETE RESTRICT,
    CHECK ((stage = 3) = (reward_item_id IS NOT NULL))
);
