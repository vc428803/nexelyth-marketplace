-- NOTIFY is delivered only when the inventory transaction commits.
CREATE OR REPLACE FUNCTION bump_inventory_versions(owners UUID[]) RETURNS void
LANGUAGE sql AS $$
    WITH changed AS (
        INSERT INTO inventory_versions (owner_id)
        SELECT DISTINCT owner_id FROM unnest(owners) AS affected(owner_id)
        ORDER BY owner_id
        ON CONFLICT (owner_id) DO UPDATE SET version = EXCLUDED.version
        RETURNING owner_id
    )
    SELECT pg_notify('marketplace_inventory_changed', owner_id::text) FROM changed;
$$;
