DROP TRIGGER inventory_version_definition_update ON item_definitions;
DROP TRIGGER inventory_version_update ON inventory_items;
DROP TRIGGER inventory_version_delete ON inventory_items;
DROP TRIGGER inventory_version_insert ON inventory_items;
DROP FUNCTION inventory_definitions_changed();
DROP FUNCTION inventory_items_changed();
DROP FUNCTION inventory_membership_changed();
DROP FUNCTION bump_inventory_versions(UUID[]);
DROP TABLE inventory_versions;
