-- +goose Up

-- Organização: registro único (id sempre 1).
CREATE TABLE organization (
    id                INTEGER PRIMARY KEY CHECK (id = 1),
    name              TEXT    NOT NULL,
    logo              BLOB,
    logo_mime         TEXT,
    color_primary     TEXT    NOT NULL DEFAULT '#2563eb',
    color_secondary   TEXT    NOT NULL DEFAULT '#0f172a',
    color_accent      TEXT    NOT NULL DEFAULT '#16a34a',
    default_locale    TEXT    NOT NULL DEFAULT 'pt-BR',
    created_at        INTEGER NOT NULL,
    updated_at        INTEGER NOT NULL
);

CREATE TABLE users (
    id                   INTEGER PRIMARY KEY AUTOINCREMENT,
    email                TEXT    NOT NULL,
    name                 TEXT    NOT NULL,
    password_hash        TEXT    NOT NULL,
    is_root              INTEGER NOT NULL DEFAULT 0,
    must_change_password INTEGER NOT NULL DEFAULT 0,
    locale               TEXT    NOT NULL DEFAULT 'pt-BR',
    theme                TEXT    NOT NULL DEFAULT 'system',
    active               INTEGER NOT NULL DEFAULT 1,
    created_at           INTEGER NOT NULL,
    updated_at           INTEGER NOT NULL
);

-- E-mail é único sem diferenciar maiúsculas de minúsculas.
CREATE UNIQUE INDEX idx_users_email ON users (lower(email));

CREATE TABLE projects (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    key         TEXT    NOT NULL,
    name        TEXT    NOT NULL,
    description TEXT    NOT NULL DEFAULT '',
    archived_at INTEGER,
    created_at  INTEGER NOT NULL,
    updated_at  INTEGER NOT NULL
);

CREATE UNIQUE INDEX idx_projects_key ON projects (upper(key));
CREATE INDEX idx_projects_archived ON projects (archived_at);

-- Papel do usuário DENTRO de cada projeto (admin, member, viewer).
CREATE TABLE project_members (
    project_id INTEGER NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    user_id    INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    role       TEXT    NOT NULL CHECK (role IN ('admin', 'member', 'viewer')),
    created_at INTEGER NOT NULL,
    PRIMARY KEY (project_id, user_id)
);

CREATE INDEX idx_project_members_user ON project_members (user_id);

CREATE TABLE sessions (
    id         TEXT    PRIMARY KEY,
    user_id    INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at INTEGER NOT NULL,
    expires_at INTEGER NOT NULL,
    ip         TEXT    NOT NULL DEFAULT '',
    user_agent TEXT    NOT NULL DEFAULT ''
);

CREATE INDEX idx_sessions_user ON sessions (user_id);
CREATE INDEX idx_sessions_expires ON sessions (expires_at);

-- Tentativas de login, para limitar força bruta.
CREATE TABLE login_attempts (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    email      TEXT    NOT NULL,
    ip         TEXT    NOT NULL DEFAULT '',
    at         INTEGER NOT NULL
);

CREATE INDEX idx_login_attempts_email_at ON login_attempts (lower(email), at);

-- +goose Down
DROP TABLE login_attempts;
DROP TABLE sessions;
DROP TABLE project_members;
DROP TABLE projects;
DROP TABLE users;
DROP TABLE organization;
