CREATE TABLE inventory_versions (
    owner_id UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    version UUID NOT NULL DEFAULT gen_random_uuid()
);

INSERT INTO inventory_versions (owner_id)
SELECT DISTINCT owner_id FROM inventory_items;

-- Sort owners before taking version row locks. One transfer invalidates both backpacks.
CREATE FUNCTION bump_inventory_versions(owners UUID[]) RETURNS void
LANGUAGE sql AS $$
    INSERT INTO inventory_versions (owner_id)
    SELECT DISTINCT owner_id FROM unnest(owners) AS affected(owner_id)
    ORDER BY owner_id
    ON CONFLICT (owner_id) DO UPDATE SET version = EXCLUDED.version;
$$;

CREATE FUNCTION inventory_membership_changed() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    PERFORM bump_inventory_versions(ARRAY(SELECT DISTINCT owner_id FROM affected_items));
    RETURN NULL;
END;
$$;

CREATE FUNCTION inventory_items_changed() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    PERFORM bump_inventory_versions(ARRAY(
        SELECT DISTINCT owners.owner_id
        FROM old_items o FULL JOIN new_items n USING (id)
        CROSS JOIN LATERAL (VALUES (o.owner_id), (n.owner_id)) AS owners(owner_id)
        WHERE owners.owner_id IS NOT NULL
          AND (o.owner_id, o.item_definition_id, o.status, o.created_at)
            IS DISTINCT FROM (n.owner_id, n.item_definition_id, n.status, n.created_at)
    ));
    RETURN NULL;
END;
$$;

CREATE FUNCTION inventory_definitions_changed() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    PERFORM bump_inventory_versions(ARRAY(
        SELECT DISTINCT i.owner_id
        FROM old_definitions o JOIN new_definitions n USING (id)
        JOIN inventory_items i ON i.item_definition_id = n.id
        WHERE (o.item_code, o.name, COALESCE(o.description, ''), COALESCE(o.image_url, ''), o.category, o.is_tradeable)
            IS DISTINCT FROM
              (n.item_code, n.name, COALESCE(n.description, ''), COALESCE(n.image_url, ''), n.category, n.is_tradeable)
    ));
    RETURN NULL;
END;
$$;

CREATE TRIGGER inventory_version_insert AFTER INSERT ON inventory_items
REFERENCING NEW TABLE AS affected_items FOR EACH STATEMENT EXECUTE FUNCTION inventory_membership_changed();
CREATE TRIGGER inventory_version_delete AFTER DELETE ON inventory_items
REFERENCING OLD TABLE AS affected_items FOR EACH STATEMENT EXECUTE FUNCTION inventory_membership_changed();
CREATE TRIGGER inventory_version_update AFTER UPDATE ON inventory_items
REFERENCING OLD TABLE AS old_items NEW TABLE AS new_items FOR EACH STATEMENT EXECUTE FUNCTION inventory_items_changed();
CREATE TRIGGER inventory_version_definition_update AFTER UPDATE ON item_definitions
REFERENCING OLD TABLE AS old_definitions NEW TABLE AS new_definitions
FOR EACH STATEMENT EXECUTE FUNCTION inventory_definitions_changed();
