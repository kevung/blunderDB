-- 085 — XG's levels carry the names XG gives them: a rollout was stored as its
-- bare code "100", XG Roller+ as "XG Roller", XG Roller as "Book". The deferred
-- pass (xgLevelsRepair, Storage.BackfillDeferred) renames what the stored
-- analysis settles, tenant by tenant, and stores the rank of the opening book
-- again (99, under XG Roller's 100): too long for Migrate on a large library,
-- and needing no lock a request waits on once bound to one tenant. "Book" stays:
-- only the source file tells the book from XG Roller.
--
-- metadata.xg_levels_repair_pending lists the tenants holding analyses, after
-- the analysis id reached in the first one ("0 1 2 …"), read here with FORCE
-- lifted for the statement, as 081 does. xg_levels_repair_since dates the
-- migration: the service imports while the pass runs, and an "XG Roller"
-- written since is right. xg_levels_import_floor is the last journal line
-- written before, up to which an .xg file is decoded again on import; read
-- from the sequence, since RLS hides the lines from this statement.
--
-- The reader floor is raised by the pass, with the first "XG Roller+" written.
--
-- Bumps domain.DatabaseVersion to 2.68.0.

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
        INSERT INTO metadata (key, value) VALUES ('xg_levels_repair_pending', '0 ' || tenants)
        ON CONFLICT (key) DO NOTHING;
        INSERT INTO metadata (key, value) VALUES ('xg_levels_repair_since', to_char(now() AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'))
        ON CONFLICT (key) DO NOTHING;
    END IF;
END $$;

INSERT INTO metadata (key, value)
SELECT 'xg_levels_import_floor', COALESCE(max(last_value), 0)::text FROM pg_sequences
 WHERE format('%I.%I', schemaname, sequencename)::regclass = pg_get_serial_sequence('import_batch_file', 'id')::regclass
ON CONFLICT (key) DO NOTHING;

