-- Forward migration to schema 2.70.0: a Match's video is a list of pieces
-- (ADR-0082 rule 4).
--
--   * match_videos — one row per piece, in order (rank from 0): its local
--     file, its internet link read when that file is missing, and the Match's
--     interval in that media in milliseconds, NULL for the media's start and
--     its end. A piece with nothing in it has no row.
--   * match.video_source stays, a copy of the first piece's source for a
--     binary older than 2.70.0; the source already there becomes that piece.
--   * A piece has no uuid: writing one journals its match (an update), as a
--     drawing journals its position (057).
-- Schema-visible: bumps domain.DatabaseVersion to 2.70.0.

SET LOCAL lock_timeout = '15s';

CREATE TABLE IF NOT EXISTS match_videos (
    tenant_id BIGINT NOT NULL,
    match_id  BIGINT NOT NULL,
    rank      INTEGER NOT NULL CHECK (rank >= 0),
    source    TEXT,
    url       TEXT,
    start_ms  BIGINT CHECK (start_ms >= 0),
    end_ms    BIGINT CHECK (end_ms >= 0),
    PRIMARY KEY (tenant_id, match_id, rank),
    CONSTRAINT match_videos_match_tenant_fkey
        FOREIGN KEY (tenant_id, match_id) REFERENCES match (tenant_id, id) ON DELETE CASCADE
);

INSERT INTO match_videos (tenant_id, match_id, rank, source)
SELECT tenant_id, id, 0, video_source FROM match
 WHERE video_source IS NOT NULL AND video_source <> ''
ON CONFLICT DO NOTHING;

-- Row-level security, applied only if this schema already has it. Same shape
-- as 083_move_verification.sql.
DO $$ BEGIN
    IF EXISTS (
        SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
        WHERE n.nspname = current_schema() AND c.relname = 'position' AND c.relrowsecurity
    ) THEN
        ALTER TABLE match_videos ENABLE ROW LEVEL SECURITY;
        ALTER TABLE match_videos FORCE ROW LEVEL SECURITY;
        DROP POLICY IF EXISTS tenant_isolation ON match_videos;
        CREATE POLICY tenant_isolation ON match_videos
            USING      (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint)
            WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::bigint);
    END IF;
END $$;

-- A match being deleted takes its pieces by cascade: it is gone by then, and
-- its own delete entry stands.
CREATE OR REPLACE FUNCTION blunderdb_journal_of_match() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE
    mid bigint;
    tid bigint;
    u uuid;
BEGIN
    IF blunderdb_applying_at() IS NOT NULL THEN
        RETURN NULL;
    END IF;
    IF TG_OP = 'DELETE' THEN
        mid := OLD.match_id; tid := OLD.tenant_id;
    ELSE
        mid := NEW.match_id; tid := NEW.tenant_id;
    END IF;
    SELECT m.uuid INTO u FROM match m WHERE m.id = mid AND m.tenant_id = tid;
    IF u IS NOT NULL AND NOT blunderdb_journal_off(tid) THEN
        INSERT INTO change_log (tenant_id, uuid, family, op) VALUES (tid, u, 'match', 'update')
        ON CONFLICT (tenant_id, uuid) DO UPDATE
            SET seq = nextval('change_log_seq'), family = 'match', op = 'update', changed_at = blunderdb_stamp_after(change_log.changed_at), xid = pg_current_xact_id()
        WHERE NOT blunderdb_journal_same_write(change_log.xid, change_log.op, change_log.changed_at, EXCLUDED.op);
    END IF;
    RETURN NULL;
END $$;

DROP TRIGGER IF EXISTS change_log_match_videos ON match_videos;
CREATE TRIGGER change_log_match_videos AFTER INSERT OR UPDATE OR DELETE ON match_videos
    FOR EACH ROW EXECUTE FUNCTION blunderdb_journal_of_match();
