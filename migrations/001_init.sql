CREATE TABLE sequences (
    name  TEXT PRIMARY KEY,
    value INTEGER NOT NULL
);

INSERT INTO sequences(name, value) VALUES
    ('mem', 0),
    ('dec', 0),
    ('hof', 0),
    ('tsk', 0);

CREATE TABLE memories (
    id            TEXT PRIMARY KEY,
    type          TEXT NOT NULL,
    title         TEXT NOT NULL,
    summary       TEXT NOT NULL,
    details       TEXT NOT NULL DEFAULT '',
    source_type   TEXT NOT NULL DEFAULT '',
    source_path   TEXT NOT NULL DEFAULT '',
    source_commit TEXT NOT NULL DEFAULT '',
    confidence    TEXT NOT NULL DEFAULT 'medium',
    created_at    TEXT NOT NULL,
    updated_at    TEXT NOT NULL,
    superseded_by TEXT REFERENCES memories(id)
);

CREATE TABLE decisions (
    id            TEXT PRIMARY KEY,
    topic         TEXT NOT NULL,
    decision      TEXT NOT NULL,
    reason        TEXT NOT NULL,
    source_path   TEXT NOT NULL DEFAULT '',
    source_commit TEXT NOT NULL DEFAULT '',
    created_at    TEXT NOT NULL,
    updated_at    TEXT NOT NULL,
    superseded_by TEXT REFERENCES decisions(id)
);

CREATE TABLE handoffs (
    id            TEXT PRIMARY KEY,
    agent         TEXT NOT NULL,
    task          TEXT NOT NULL,
    status        TEXT NOT NULL,
    summary       TEXT NOT NULL,
    files         TEXT NOT NULL DEFAULT '[]',
    decisions     TEXT NOT NULL DEFAULT '[]',
    unresolved    TEXT NOT NULL DEFAULT '[]',
    next_step     TEXT NOT NULL DEFAULT '',
    source_commit TEXT NOT NULL DEFAULT '',
    created_at    TEXT NOT NULL
);

CREATE TABLE tasks (
    id         TEXT PRIMARY KEY,
    agent      TEXT NOT NULL,
    task       TEXT NOT NULL,
    status     TEXT NOT NULL,
    paths      TEXT NOT NULL DEFAULT '[]',
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    expires_at TEXT NOT NULL
);

CREATE INDEX idx_memories_type ON memories(type);
CREATE INDEX idx_memories_updated ON memories(updated_at);
CREATE INDEX idx_decisions_topic ON decisions(topic);
CREATE INDEX idx_handoffs_task ON handoffs(task);
CREATE INDEX idx_handoffs_created ON handoffs(created_at DESC);
CREATE INDEX idx_tasks_active ON tasks(status, expires_at);

-- kind is memory|decision|handoff. type is the memory type or the kind itself.
CREATE VIRTUAL TABLE search_fts USING fts5(
    id UNINDEXED,
    kind UNINDEXED,
    type UNINDEXED,
    title,
    summary,
    body,
    source_path UNINDEXED,
    source_commit UNINDEXED,
    tokenize = 'porter unicode61'
);

CREATE TRIGGER memories_ai AFTER INSERT ON memories BEGIN
    INSERT INTO search_fts(id, kind, type, title, summary, body, source_path, source_commit)
    VALUES (new.id, 'memory', new.type, new.title, new.summary, new.details, new.source_path, new.source_commit);
END;

CREATE TRIGGER memories_ad AFTER DELETE ON memories BEGIN
    DELETE FROM search_fts WHERE id = old.id;
END;

CREATE TRIGGER memories_au AFTER UPDATE ON memories BEGIN
    DELETE FROM search_fts WHERE id = old.id;
    INSERT INTO search_fts(id, kind, type, title, summary, body, source_path, source_commit)
    VALUES (new.id, 'memory', new.type, new.title, new.summary, new.details, new.source_path, new.source_commit);
END;

CREATE TRIGGER decisions_ai AFTER INSERT ON decisions BEGIN
    INSERT INTO search_fts(id, kind, type, title, summary, body, source_path, source_commit)
    VALUES (new.id, 'decision', 'decision', new.topic, new.decision, new.reason, new.source_path, new.source_commit);
END;

CREATE TRIGGER decisions_ad AFTER DELETE ON decisions BEGIN
    DELETE FROM search_fts WHERE id = old.id;
END;

CREATE TRIGGER decisions_au AFTER UPDATE ON decisions BEGIN
    DELETE FROM search_fts WHERE id = old.id;
    INSERT INTO search_fts(id, kind, type, title, summary, body, source_path, source_commit)
    VALUES (new.id, 'decision', 'decision', new.topic, new.decision, new.reason, new.source_path, new.source_commit);
END;

CREATE TRIGGER handoffs_ai AFTER INSERT ON handoffs BEGIN
    INSERT INTO search_fts(id, kind, type, title, summary, body, source_path, source_commit)
    VALUES (
        new.id,
        'handoff',
        'handoff',
        new.task,
        new.summary,
        new.unresolved || ' ' || new.next_step || ' ' || new.decisions,
        '',
        new.source_commit
    );
END;

CREATE TRIGGER handoffs_ad AFTER DELETE ON handoffs BEGIN
    DELETE FROM search_fts WHERE id = old.id;
END;

CREATE TRIGGER handoffs_au AFTER UPDATE ON handoffs BEGIN
    DELETE FROM search_fts WHERE id = old.id;
    INSERT INTO search_fts(id, kind, type, title, summary, body, source_path, source_commit)
    VALUES (
        new.id,
        'handoff',
        'handoff',
        new.task,
        new.summary,
        new.unresolved || ' ' || new.next_step || ' ' || new.decisions,
        '',
        new.source_commit
    );
END;
