-- +goose Up

-- Bugs encontrados durante as execuções ou reportados soltos.
CREATE TABLE bugs (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    project_id    INTEGER NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    seq           INTEGER NOT NULL,
    title         TEXT    NOT NULL,
    description   TEXT    NOT NULL DEFAULT '',
    steps         TEXT    NOT NULL DEFAULT '',
    actual        TEXT    NOT NULL DEFAULT '',
    expected      TEXT    NOT NULL DEFAULT '',
    severity      TEXT    NOT NULL CHECK (severity IN ('low', 'medium', 'high', 'critical')),
    status        TEXT    NOT NULL CHECK (status IN ('open', 'in_progress', 'resolved', 'closed', 'not_a_bug')),
    environment   TEXT    NOT NULL DEFAULT '',
    external_link TEXT    NOT NULL DEFAULT '',

    -- Ligações opcionais: o bug pode nascer de um caso dentro de uma execução.
    case_id       INTEGER REFERENCES test_cases (id) ON DELETE SET NULL,
    execution_id  INTEGER REFERENCES executions (id) ON DELETE SET NULL,

    reporter_id   INTEGER REFERENCES users (id) ON DELETE SET NULL,
    assignee_id   INTEGER REFERENCES users (id) ON DELETE SET NULL,

    created_at    INTEGER NOT NULL,
    updated_at    INTEGER NOT NULL
);

CREATE UNIQUE INDEX idx_bugs_seq ON bugs (project_id, seq);
CREATE INDEX idx_bugs_project_status ON bugs (project_id, status);
CREATE INDEX idx_bugs_execution ON bugs (execution_id);
CREATE INDEX idx_bugs_case ON bugs (case_id);

-- +goose Down
DROP TABLE bugs;
