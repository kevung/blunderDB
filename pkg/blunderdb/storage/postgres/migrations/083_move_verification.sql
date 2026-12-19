-- Forward migration: whether each Move of a transcribed Match was verified by
-- the person who transcribed it — typed, corrected, or a Proposition of the
-- assistant accepted on its own (ADR-0126 rule 5).
--
-- Read by local learning only: not in any analysis, statistic or .mat, neither
-- exported nor journaled (no change_log trigger), so a table of its own that
-- no move writer reads. A new table: no existing row is rewritten.
-- Schema-visible: bumps domain.DatabaseVersion to 2.66.0.

SET LOCAL lock_timeout = '15s';

CREATE TABLE IF NOT EXISTS move_verification (
    tenant_id BIGINT   NOT NULL,
    move_id   BIGINT   NOT NULL,
    verified  SMALLINT NOT NULL CHECK (verified IN (0, 1)),
    PRIMARY KEY (tenant_id, move_id),
    -- Composite key: a bit can only point at a move of its own tenant
    -- (017_composite_tenant_fk.sql).
    CONSTRAINT move_verification_move_tenant_fkey
        FOREIGN KEY (tenant_id, move_id) REFERENCES move (tenant_id, id) ON DELETE CASCADE
);

-- Row-level security, applied only if this schema already has it. Same shape
-- as 082_position_source_view.sql.
DO $$ BEGIN
    IF EXISTS (
        SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
        WHERE n.nspname = current_schema() AND c.relname = 'position' AND c.relrowsecurity
    ) THEN
        ALTER TABLE move_verification ENABLE ROW LEVEL SECURITY;
        ALTER TABLE move_verification FORCE ROW LEVEL SECURITY;
        DROP POLICY IF EXISTS tenant_isolation ON move_verification;
        CREATE POLICY tenant_isolation ON move_verification
            USING      (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint)
            WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint);
    END IF;
END $$;
