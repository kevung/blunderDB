-- Forward migration: the orientation of the software a position was pasted
-- from — the side of its screen where it drew the player on roll.
--
-- A display property: not in the Zobrist hash, not a retention reason,
-- neither exported nor journaled (no change_log trigger), so a table of its
-- own that no position writer reads. A new table: no existing row is
-- rewritten. Schema-visible: bumps domain.DatabaseVersion to 2.65.0.

SET LOCAL lock_timeout = '15s';

CREATE TABLE IF NOT EXISTS position_source_view (
    tenant_id   BIGINT NOT NULL,
    position_id BIGINT NOT NULL,
    mover_side  TEXT   NOT NULL CHECK (mover_side IN ('bottom', 'top')),
    PRIMARY KEY (tenant_id, position_id),
    -- Composite key: an orientation can only point at a position of its own
    -- tenant (017_composite_tenant_fk.sql).
    CONSTRAINT position_source_view_position_tenant_fkey
        FOREIGN KEY (tenant_id, position_id) REFERENCES position (tenant_id, id) ON DELETE CASCADE
);

-- Row-level security, applied only if this schema already has it. Same shape
-- as 035_study_mark.sql.
DO $$ BEGIN
    IF EXISTS (
        SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
        WHERE n.nspname = current_schema() AND c.relname = 'position' AND c.relrowsecurity
    ) THEN
        ALTER TABLE position_source_view ENABLE ROW LEVEL SECURITY;
        ALTER TABLE position_source_view FORCE ROW LEVEL SECURITY;
        DROP POLICY IF EXISTS tenant_isolation ON position_source_view;
        CREATE POLICY tenant_isolation ON position_source_view
            USING      (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint)
            WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint);
    END IF;
END $$;
