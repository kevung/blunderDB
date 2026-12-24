-- 086 — The cubeless equities of a cube analysis are the player on roll's, and
-- the double's are priced at twice the stake. gammonNet and Grebe left both at
-- zero, an XG file's answer to a double kept them on the doubler's side, an XG
-- or gnubg file's double was given the no-double one or twice it. The deferred
-- pass (cubelessRepair, Storage.BackfillDeferred) writes what the stored chances
-- settle, tenant by tenant, as 085 does and for the same reasons.
--
-- metadata.cubeless_repair_pending lists the tenants holding analyses, after
-- the analysis id reached in the first one ("0 1 2 …"), read here with FORCE
-- lifted for the statement. cubeless_repair_since dates the migration: what the
-- service writes while the pass runs is right. cubeless_import_floor is the last
-- journal line written before, up to which an .xg or .bgf file, which alone
-- tells XG's own evaluation of the double and BGBlitz's table, is decoded again
-- on import; read from the sequence, since RLS hides the lines from this
-- statement.
--
-- The reader floor is raised by the pass, with the first analysis it writes.
--
-- Bumps domain.DatabaseVersion to 2.69.0.

SET LOCAL lock_timeout = '15s';

DO $$
DECLARE
    forced boolean;
    tenants text;
BEGIN
    SELECT relforcerowsecurity INTO forced FROM pg_class WHERE oid = 'analysis'::regclass;
    IF forced THEN
        ALTER TABLE analysis NO FORCE ROW LEVEL SECURITY;
    END IF;
    WITH RECURSIVE t(id) AS (
        (SELECT tenant_id FROM analysis ORDER BY tenant_id LIMIT 1)
        UNION ALL
        SELECT (SELECT a.tenant_id FROM analysis a WHERE a.tenant_id > t.id ORDER BY a.tenant_id LIMIT 1)
          FROM t WHERE t.id IS NOT NULL
    )
    SELECT string_agg(id::text, ' ' ORDER BY id) INTO tenants FROM t WHERE id IS NOT NULL;
    IF forced THEN
        ALTER TABLE analysis FORCE ROW LEVEL SECURITY;
    END IF;
    IF tenants IS NOT NULL THEN
        INSERT INTO metadata (key, value) VALUES ('cubeless_repair_pending', '0 ' || tenants)
        ON CONFLICT (key) DO NOTHING;
        INSERT INTO metadata (key, value) VALUES ('cubeless_repair_since', to_char(now() AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'))
        ON CONFLICT (key) DO NOTHING;
    END IF;
END $$;

INSERT INTO metadata (key, value)
SELECT 'cubeless_import_floor', COALESCE(max(last_value), 0)::text FROM pg_sequences
 WHERE format('%I.%I', schemaname, sequencename)::regclass = pg_get_serial_sequence('import_batch_file', 'id')::regclass
ON CONFLICT (key) DO NOTHING;

