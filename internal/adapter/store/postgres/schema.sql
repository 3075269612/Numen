CREATE TABLE IF NOT EXISTS runs (
    run_id      TEXT PRIMARY KEY,
    session_id  TEXT NOT NULL,
    user_id     TEXT NOT NULL,
    status      TEXT NOT NULL,
    stage       TEXT,
    created_at  TIMESTAMPTZ NOT NULL,
    started_at  TIMESTAMPTZ,
    ended_at    TIMESTAMPTZ,
    data        JSONB NOT NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS runs_active_session_unique
    ON runs (session_id)
    WHERE status NOT IN (
        'succeeded', 'failed', 'cancelled', 'timed_out', 'interrupted', 'budget_exceeded'
    );

CREATE INDEX IF NOT EXISTS runs_session_id_idx ON runs (session_id);
CREATE INDEX IF NOT EXISTS runs_user_id_idx ON runs (user_id);
CREATE INDEX IF NOT EXISTS runs_status_idx ON runs (status);

CREATE TABLE IF NOT EXISTS traces (
    trace_id    TEXT PRIMARY KEY,
    run_id      TEXT NOT NULL,
    session_id  TEXT NOT NULL,
    step        INTEGER NOT NULL,
    event_type  TEXT NOT NULL,
    timestamp   TIMESTAMPTZ NOT NULL,
    data        JSONB NOT NULL
);

CREATE INDEX IF NOT EXISTS traces_run_step_idx ON traces (run_id, step);
CREATE INDEX IF NOT EXISTS traces_session_timestamp_idx ON traces (session_id, timestamp);

CREATE TABLE IF NOT EXISTS approvals (
    approval_id TEXT PRIMARY KEY,
    call_id     TEXT NOT NULL UNIQUE,
    run_id      TEXT NOT NULL,
    status      TEXT NOT NULL,
    data        JSONB NOT NULL
);

CREATE INDEX IF NOT EXISTS approvals_run_id_idx ON approvals (run_id);
CREATE INDEX IF NOT EXISTS approvals_status_idx ON approvals (status);

CREATE TABLE IF NOT EXISTS tool_executions (
    record_id   TEXT PRIMARY KEY,
    run_id      TEXT NOT NULL,
    session_id  TEXT NOT NULL,
    tool_name   TEXT NOT NULL,
    call_id     TEXT NOT NULL UNIQUE,
    started_at  TIMESTAMPTZ NOT NULL,
    data        JSONB NOT NULL
);

CREATE INDEX IF NOT EXISTS tool_executions_run_idx ON tool_executions (run_id);
CREATE INDEX IF NOT EXISTS tool_executions_session_idx ON tool_executions (session_id);
CREATE INDEX IF NOT EXISTS tool_executions_tool_idx ON tool_executions (tool_name);

CREATE TABLE IF NOT EXISTS sessions (
    session_id      TEXT PRIMARY KEY,
    user_id         TEXT NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL,
    last_message_at TIMESTAMPTZ,
    message_count   INTEGER NOT NULL DEFAULT 0,
    data            JSONB NOT NULL
);

CREATE INDEX IF NOT EXISTS sessions_user_id_idx ON sessions (user_id);

CREATE TABLE IF NOT EXISTS messages (
    id          BIGSERIAL PRIMARY KEY,
    session_id  TEXT NOT NULL,
    seq         BIGINT NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL,
    data        JSONB NOT NULL
);

CREATE INDEX IF NOT EXISTS messages_session_seq_idx ON messages (session_id, seq);

CREATE TABLE IF NOT EXISTS memory_entries (
    memory_id   TEXT PRIMARY KEY,
    user_id     TEXT NOT NULL,
    role_id     TEXT NOT NULL,
    category    TEXT NOT NULL,
    content     TEXT NOT NULL,
    archived    BOOLEAN NOT NULL DEFAULT FALSE,
    confidence  INTEGER NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL,
    updated_at  TIMESTAMPTZ NOT NULL,
    data        JSONB NOT NULL
);

CREATE INDEX IF NOT EXISTS memory_entries_scope_idx
    ON memory_entries (user_id, role_id, category);

CREATE TABLE IF NOT EXISTS semantic_index (
    memory_id   TEXT PRIMARY KEY,
    user_id     TEXT NOT NULL,
    role_id     TEXT NOT NULL,
    category    TEXT NOT NULL,
    vector      JSONB NOT NULL,
    version     INTEGER NOT NULL DEFAULT 1,
    updated_at  TIMESTAMPTZ NOT NULL
);

CREATE INDEX IF NOT EXISTS semantic_index_scope_idx
    ON semantic_index (user_id, role_id, category);

CREATE TABLE IF NOT EXISTS skills (
    skill_id         TEXT PRIMARY KEY,
    name             TEXT NOT NULL,
    description      TEXT NOT NULL,
    body             TEXT NOT NULL,
    status           TEXT NOT NULL,
    enabled          BOOLEAN NOT NULL DEFAULT FALSE,
    pinned           BOOLEAN NOT NULL DEFAULT FALSE,
    source_trace_id  TEXT,
    source_trace_ids JSONB NOT NULL DEFAULT '[]'::jsonb,
    use_count        INTEGER NOT NULL DEFAULT 0,
    patch_count      INTEGER NOT NULL DEFAULT 0,
    archive_count    INTEGER NOT NULL DEFAULT 0,
    enable_count     INTEGER NOT NULL DEFAULT 0,
    pin_count        INTEGER NOT NULL DEFAULT 0,
    last_used_at     TIMESTAMPTZ,
    created_at       TIMESTAMPTZ NOT NULL,
    updated_at       TIMESTAMPTZ NOT NULL,
    data             JSONB NOT NULL
);

CREATE INDEX IF NOT EXISTS skills_status_idx ON skills (status);

CREATE TABLE IF NOT EXISTS skill_sources (
    id          BIGSERIAL PRIMARY KEY,
    skill_id    TEXT NOT NULL,
    trace_id    TEXT NOT NULL,
    action      TEXT NOT NULL,
    user_id     TEXT,
    session_id  TEXT,
    role_id     TEXT,
    recorded_at TIMESTAMPTZ NOT NULL
);

CREATE INDEX IF NOT EXISTS skill_sources_skill_idx ON skill_sources (skill_id, recorded_at);

CREATE TABLE IF NOT EXISTS reviews (
    review_id   TEXT PRIMARY KEY,
    run_id      TEXT NOT NULL,
    status      TEXT NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL,
    finished_at TIMESTAMPTZ,
    data        JSONB NOT NULL
);

CREATE INDEX IF NOT EXISTS reviews_run_idx ON reviews (run_id);
