-- +goose Up

-- Tipos de caso de teste: cadastro simples, compartilhado por toda a
-- organização (ex.: End-to-end, Carga, Smoke, Segurança).
CREATE TABLE case_types (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    name       TEXT    NOT NULL,
    active     INTEGER NOT NULL DEFAULT 1,
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL
);

CREATE UNIQUE INDEX idx_case_types_name ON case_types (lower(name));

-- Suítes: pastas aninhadas sem limite de profundidade. parent_id nulo é raiz.
CREATE TABLE suites (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    project_id INTEGER NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    parent_id  INTEGER REFERENCES suites (id) ON DELETE CASCADE,
    name       TEXT    NOT NULL,
    position   INTEGER NOT NULL DEFAULT 0,
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL
);

CREATE INDEX idx_suites_project ON suites (project_id, parent_id, position);

-- Casos de teste. O conteúdo fica nas versões; aqui mora só a identidade.
-- seq é o número dentro do projeto, usado no ID visível (ex.: APP-123).
CREATE TABLE test_cases (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    project_id  INTEGER NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    suite_id    INTEGER NOT NULL REFERENCES suites (id) ON DELETE CASCADE,
    seq         INTEGER NOT NULL,
    position    INTEGER NOT NULL DEFAULT 0,
    archived_at INTEGER,
    created_at  INTEGER NOT NULL,
    updated_at  INTEGER NOT NULL
);

CREATE UNIQUE INDEX idx_test_cases_seq ON test_cases (project_id, seq);
CREATE INDEX idx_test_cases_suite ON test_cases (suite_id, position);
CREATE INDEX idx_test_cases_archived ON test_cases (project_id, archived_at);

-- Versões do caso. Uma vez em 'ready', o conteúdo não muda mais: editar exige
-- criar uma nova versão em 'draft'.
CREATE TABLE case_versions (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    case_id       INTEGER NOT NULL REFERENCES test_cases (id) ON DELETE CASCADE,
    version       INTEGER NOT NULL,
    status        TEXT    NOT NULL CHECK (status IN ('draft', 'ready', 'obsolete')),
    title         TEXT    NOT NULL,
    preconditions TEXT    NOT NULL DEFAULT '',
    priority      TEXT    NOT NULL CHECK (priority IN ('low', 'medium', 'high', 'critical')),
    type_id       INTEGER REFERENCES case_types (id) ON DELETE SET NULL,
    automated     INTEGER NOT NULL DEFAULT 0,
    created_by    INTEGER REFERENCES users (id) ON DELETE SET NULL,
    created_at    INTEGER NOT NULL,
    updated_at    INTEGER NOT NULL
);

CREATE UNIQUE INDEX idx_case_versions_number ON case_versions (case_id, version);
CREATE INDEX idx_case_versions_status ON case_versions (case_id, status);

-- Passos: ação e resultado esperado, na ordem de execução.
CREATE TABLE case_steps (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    version_id INTEGER NOT NULL REFERENCES case_versions (id) ON DELETE CASCADE,
    position   INTEGER NOT NULL,
    action     TEXT    NOT NULL,
    expected   TEXT    NOT NULL DEFAULT ''
);

CREATE INDEX idx_case_steps_version ON case_steps (version_id, position);

-- Tags ficam por versão, então mudar as tags exige uma versão nova, assim como
-- qualquer outra alteração de conteúdo.
CREATE TABLE case_tags (
    version_id INTEGER NOT NULL REFERENCES case_versions (id) ON DELETE CASCADE,
    tag        TEXT    NOT NULL,
    PRIMARY KEY (version_id, tag)
);

CREATE INDEX idx_case_tags_tag ON case_tags (tag);

-- +goose Down
DROP TABLE case_tags;
DROP TABLE case_steps;
DROP TABLE case_versions;
DROP TABLE test_cases;
DROP TABLE suites;
DROP TABLE case_types;
