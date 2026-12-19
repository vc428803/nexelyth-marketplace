CREATE OR REPLACE FUNCTION bump_inventory_versions(owners UUID[]) RETURNS void
LANGUAGE sql AS $$
    INSERT INTO inventory_versions (owner_id)
    SELECT DISTINCT owner_id FROM unnest(owners) AS affected(owner_id)
    ORDER BY owner_id
    ON CONFLICT (owner_id) DO UPDATE SET version = EXCLUDED.version;
$$;
