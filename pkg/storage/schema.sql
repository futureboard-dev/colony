CREATE TABLE IF NOT EXISTS sessions (
    id           TEXT    PRIMARY KEY,
    mission_name TEXT    NOT NULL,
    task_id      TEXT    NOT NULL DEFAULT '',
    started_at   DATETIME NOT NULL,
    finished_at  DATETIME,
    status       TEXT    NOT NULL DEFAULT 'running',
    pid          INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS steps (
    id          INTEGER  PRIMARY KEY AUTOINCREMENT,
    session_id  TEXT     NOT NULL,
    step_num    INTEGER  NOT NULL,
    sub_step    TEXT     NOT NULL DEFAULT '',
    agent_id    TEXT     NOT NULL,
    role        TEXT     NOT NULL,
    input_text  TEXT,
    output_json TEXT,
    decision    TEXT,
    output      TEXT    NOT NULL DEFAULT '',
    duration_ms INTEGER,
    started_at  DATETIME NOT NULL,
    finished_at DATETIME,
    FOREIGN KEY (session_id) REFERENCES sessions(id)
);

CREATE TABLE IF NOT EXISTS tasks (
    id            TEXT    PRIMARY KEY,
    description   TEXT    NOT NULL,
    spec_path     TEXT    NOT NULL DEFAULT '',
    base_branch   TEXT    NOT NULL DEFAULT '',
    gate_overrides TEXT   NOT NULL DEFAULT '',
    lang          TEXT    NOT NULL DEFAULT '',
    state         TEXT    NOT NULL DEFAULT 'open',
    cycle_count   INTEGER NOT NULL DEFAULT 0,
    last_feedback TEXT    NOT NULL DEFAULT '',
    review_feedback TEXT  NOT NULL DEFAULT '',
    block_tool    TEXT    NOT NULL DEFAULT '',
    block_hint    TEXT    NOT NULL DEFAULT '',
    block_attempts INTEGER NOT NULL DEFAULT 0,
    branch        TEXT    NOT NULL DEFAULT '',
    pr_url        TEXT    NOT NULL DEFAULT '',
    created_at    DATETIME NOT NULL,
    updated_at    DATETIME,
    deleted_at    DATETIME
);

CREATE TABLE IF NOT EXISTS task_groups (
    id           TEXT    PRIMARY KEY,
    name         TEXT    NOT NULL,
    epic_branch  TEXT    NOT NULL,
    base_branch  TEXT    NOT NULL DEFAULT '',
    lang         TEXT    NOT NULL DEFAULT '',
    state        TEXT    NOT NULL DEFAULT 'open',
    pr_url       TEXT    NOT NULL DEFAULT '',
    created_at   DATETIME NOT NULL,
    updated_at   DATETIME
);

CREATE TABLE IF NOT EXISTS runs (
    id          TEXT     PRIMARY KEY,
    kind        TEXT     NOT NULL,
    project     TEXT     NOT NULL,
    language    TEXT     NOT NULL DEFAULT '',
    model       TEXT     NOT NULL DEFAULT '',
    mode        TEXT     NOT NULL DEFAULT '',
    branch      TEXT     NOT NULL DEFAULT '',
    status      TEXT     NOT NULL DEFAULT 'running',
    approved    INTEGER  NOT NULL DEFAULT 0,
    rejected    INTEGER  NOT NULL DEFAULT 0,
    log_path    TEXT     NOT NULL DEFAULT '',
    started_at  DATETIME NOT NULL,
    finished_at DATETIME
);
