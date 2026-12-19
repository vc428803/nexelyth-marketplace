BEGIN;

UPDATE item_definitions
SET image_url = 'https://nexelyth-assets.pages.dev/weapons/forged-short-sword-icon-v02.webp'
WHERE item_code = 'FORGED_SHORT_SWORD';

UPDATE auction_listings AS auction
SET item_image_url = definition.image_url
FROM inventory_items AS item
JOIN item_definitions AS definition ON definition.id = item.item_definition_id
WHERE auction.inventory_item_id = item.id
  AND definition.item_code = 'FORGED_SHORT_SWORD'
  AND auction.status = 'active'
  AND auction.item_image_url IS DISTINCT FROM definition.image_url;

COMMIT;
