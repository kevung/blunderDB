-- 081 — the 2.64.0 rule (ADR-0124): a checker play is scored within one
-- source. The positions that keep several sources are scored again by the
-- deferred pass (backfillCheckerSources, Storage.BackfillDeferred), which
-- decodes every checker analysis: too long for Migrate on a large library,
-- and needing no lock a request waits on once bound to one tenant.
--
-- metadata.checker_sources_rescore_pending lists the tenants holding
-- analyses, after the analysis id reached in the first one ("0 1 2 …"),
-- read here with FORCE lifted for the statement, as 077 does.
--
-- The reader floor is raised here, not by the pass: a 2.58-2.63 daemon left
-- running during a rolling deployment would otherwise keep writing errors
-- across engines, even on rows the pass already reached, until the pass
-- reached a page holding several sources. A library holding per-source
-- evaluations was raised to 2.58.0 when it got them; one under that has none
-- and keeps its floor. A floor of 2.58.0 or over raised by another reason (a
-- match result, 2.59.0) is raised too: the cost is a refused older binary,
-- never a wrong error.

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
        INSERT INTO metadata (key, value) VALUES ('checker_sources_rescore_pending', '0 ' || tenants)
        ON CONFLICT (key) DO NOTHING;
        UPDATE metadata SET value = '2.64.0'
         WHERE key = 'min_reader_version'
           AND value ~ '^[0-9]+\.[0-9]+\.[0-9]+$'
           AND string_to_array(value, '.')::int[] >= ARRAY[2, 58, 0]
           AND string_to_array(value, '.')::int[] < ARRAY[2, 64, 0];
    END IF;
END $$;
