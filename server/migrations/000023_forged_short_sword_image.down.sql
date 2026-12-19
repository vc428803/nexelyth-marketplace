BEGIN;

UPDATE auction_listings AS auction
SET item_image_url = ''
FROM inventory_items AS item
JOIN item_definitions AS definition ON definition.id = item.item_definition_id
WHERE auction.inventory_item_id = item.id
  AND definition.item_code = 'FORGED_SHORT_SWORD'
  AND auction.item_image_url = 'https://nexelyth-assets.pages.dev/weapons/forged-short-sword-icon-v02.webp';

UPDATE item_definitions
SET image_url = NULL
WHERE item_code = 'FORGED_SHORT_SWORD'
  AND image_url = 'https://nexelyth-assets.pages.dev/weapons/forged-short-sword-icon-v02.webp';

COMMIT;
