UPDATE inventory_items SET status = 'AVAILABLE', updated_at = NOW() WHERE status = 'TRADE_READY';
ALTER TABLE inventory_items DROP CONSTRAINT inventory_items_status_check;
ALTER TABLE inventory_items ADD CONSTRAINT inventory_items_status_check
    CHECK (status IN ('AVAILABLE', 'LISTED'));
