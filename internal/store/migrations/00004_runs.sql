-- +goose Up

-- Run é a definição do ciclo de teste: nome, ambiente e o conjunto de casos.
-- Ela pode ser executada várias vezes.
CREATE TABLE runs (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    project_id  INTEGER NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    name        TEXT    NOT NULL,
    description TEXT    NOT NULL DEFAULT '',
    environment TEXT    NOT NULL DEFAULT '',
    build       TEXT    NOT NULL DEFAULT '',
    created_by  INTEGER REFERENCES users (id) ON DELETE SET NULL,
    archived_at INTEGER,
    created_at  INTEGER NOT NULL,
    updated_at  INTEGER NOT NULL
);

CREATE INDEX idx_runs_project ON runs (project_id, archived_at);

-- Conjunto de casos da run, com a versão de cada um fixada.
CREATE TABLE run_cases (
    run_id     INTEGER NOT NULL REFERENCES runs (id) ON DELETE CASCADE,
    case_id    INTEGER NOT NULL REFERENCES test_cases (id) ON DELETE CASCADE,
    version_id INTEGER NOT NULL REFERENCES case_versions (id) ON DELETE CASCADE,
    position   INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (run_id, case_id)
);

CREATE INDEX idx_run_cases_run ON run_cases (run_id, position);

-- Cada tentativa de rodar a run vira uma execução numerada, com resultados
-- próprios e permanentes.
CREATE TABLE executions (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    run_id     INTEGER NOT NULL REFERENCES runs (id) ON DELETE CASCADE,
    number     INTEGER NOT NULL,
    status     TEXT    NOT NULL CHECK (status IN ('open', 'closed')),
    created_by INTEGER REFERENCES users (id) ON DELETE SET NULL,
    closed_at  INTEGER,
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL
);

CREATE UNIQUE INDEX idx_executions_number ON executions (run_id, number);
CREATE INDEX idx_executions_status ON executions (run_id, status);

-- Resultado de cada caso dentro de uma execução. A versão fica registrada
-- aqui, então editar o caso depois não altera execuções passadas.
CREATE TABLE execution_results (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    execution_id INTEGER NOT NULL REFERENCES executions (id) ON DELETE CASCADE,
    case_id      INTEGER NOT NULL REFERENCES test_cases (id) ON DELETE CASCADE,
    version_id   INTEGER NOT NULL REFERENCES case_versions (id) ON DELETE CASCADE,
    position     INTEGER NOT NULL DEFAULT 0,
    status       TEXT    NOT NULL CHECK (status IN ('not_run', 'passed', 'failed', 'blocked', 'skipped')),
    comment      TEXT    NOT NULL DEFAULT '',
    assignee_id  INTEGER REFERENCES users (id) ON DELETE SET NULL,
    executed_by  INTEGER REFERENCES users (id) ON DELETE SET NULL,
    executed_at  INTEGER,
    created_at   INTEGER NOT NULL,
    updated_at   INTEGER NOT NULL
);

CREATE UNIQUE INDEX idx_execution_results_case ON execution_results (execution_id, case_id);
CREATE INDEX idx_execution_results_status ON execution_results (execution_id, status);

-- Resultado por passo, opcional: o QA pode marcar só o caso inteiro.
CREATE TABLE execution_step_results (
    result_id INTEGER NOT NULL REFERENCES execution_results (id) ON DELETE CASCADE,
    position  INTEGER NOT NULL,
    status    TEXT    NOT NULL CHECK (status IN ('not_run', 'passed', 'failed', 'blocked', 'skipped')),
    PRIMARY KEY (result_id, position)
);

-- Anexos genéricos: owner_type permite reaproveitar a tabela nos bugs.
CREATE TABLE attachments (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    owner_type  TEXT    NOT NULL CHECK (owner_type IN ('result', 'bug')),
    owner_id    INTEGER NOT NULL,
    filename    TEXT    NOT NULL,
    mime        TEXT    NOT NULL DEFAULT '',
    size        INTEGER NOT NULL DEFAULT 0,
    storage_key TEXT    NOT NULL,
    uploaded_by INTEGER REFERENCES users (id) ON DELETE SET NULL,
    created_at  INTEGER NOT NULL
);

CREATE INDEX idx_attachments_owner ON attachments (owner_type, owner_id);

-- +goose Down
DROP TABLE attachments;
DROP TABLE execution_step_results;
DROP TABLE execution_results;
DROP TABLE executions;
DROP TABLE run_cases;
DROP TABLE runs;
