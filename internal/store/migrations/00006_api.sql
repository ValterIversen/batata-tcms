-- +goose Up

-- Tokens pessoais de API. Guardamos apenas o hash: o token em si é mostrado uma
-- única vez, no momento da criação.
CREATE TABLE api_tokens (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id      INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name         TEXT    NOT NULL,
    token_hash   TEXT    NOT NULL,
    prefix       TEXT    NOT NULL,
    last_used_at INTEGER,
    revoked_at   INTEGER,
    created_at   INTEGER NOT NULL
);

CREATE UNIQUE INDEX idx_api_tokens_hash ON api_tokens (token_hash);
CREATE INDEX idx_api_tokens_user ON api_tokens (user_id, revoked_at);

-- Webhooks por projeto: avisam sistemas externos quando algo acontece.
CREATE TABLE webhooks (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    project_id  INTEGER NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    url         TEXT    NOT NULL,
    secret      TEXT    NOT NULL DEFAULT '',
    events      TEXT    NOT NULL DEFAULT '',
    active      INTEGER NOT NULL DEFAULT 1,

    -- Resultado da última tentativa, para diagnosticar sem precisar de log.
    last_status INTEGER,
    last_error  TEXT    NOT NULL DEFAULT '',
    last_sent_at INTEGER,

    created_at  INTEGER NOT NULL,
    updated_at  INTEGER NOT NULL
);

CREATE INDEX idx_webhooks_project ON webhooks (project_id, active);

-- +goose Down
DROP TABLE webhooks;
DROP TABLE api_tokens;
