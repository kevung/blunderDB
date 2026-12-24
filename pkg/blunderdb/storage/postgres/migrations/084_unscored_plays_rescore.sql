-- 084 — a play a .mat file bears off with "2/0" is the analysis' "2/off", and
-- "8/off(2)" is read too. Such a play was left without an error; the deferred
-- pass (unscoredPlaysRescore, Storage.BackfillDeferred) scores it from the
-- stored analysis: too long for Migrate on a large library, and needing no
-- lock a request waits on once bound to one tenant.
--
-- metadata.unscored_plays_rescore_pending lists the tenants holding analyses,
-- after the analysis id reached in the first one ("0 1 2 …"), read here with
-- FORCE lifted for the statement, as 081 does.
--
-- The reader floor stays: an older binary leaves such a play without an
-- error, it never writes a wrong one.
--
-- Bumps domain.DatabaseVersion to 2.67.0.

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
        INSERT INTO metadata (key, value) VALUES ('unscored_plays_rescore_pending', '0 ' || tenants)
        ON CONFLICT (key) DO NOTHING;
    END IF;
END $$;
