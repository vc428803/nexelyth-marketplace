ALTER TABLE inventory_items DROP CONSTRAINT inventory_items_status_check;
ALTER TABLE inventory_items ADD CONSTRAINT inventory_items_status_check
    CHECK (status IN ('AVAILABLE', 'TRADE_READY', 'LISTED', 'EQUIPPED'));

CREATE UNIQUE INDEX inventory_items_one_equipped_per_owner
    ON inventory_items(owner_id) WHERE status = 'EQUIPPED';
