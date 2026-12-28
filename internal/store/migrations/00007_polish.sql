-- +goose Up

-- Arquivar uma suíte arquiva também as subsuítes e os casos dela, todos com o
-- mesmo horário. É esse horário que diz, ao restaurar, o que foi junto e o que
-- já estava arquivado antes.
ALTER TABLE suites ADD COLUMN archived_at INTEGER;

-- Responsáveis da run: cada execução nova divide os casos entre eles.
CREATE TABLE run_assignees (
    run_id  INTEGER NOT NULL REFERENCES runs (id) ON DELETE CASCADE,
    user_id INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    PRIMARY KEY (run_id, user_id)
);

-- Pedidos de recuperação de senha por e-mail. Como nos tokens de API, só o hash
-- fica guardado.
CREATE TABLE password_resets (
    token_hash TEXT    PRIMARY KEY,
    user_id    INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    expires_at INTEGER NOT NULL,
    created_at INTEGER NOT NULL
);

CREATE INDEX idx_password_resets_user ON password_resets (user_id, created_at);

-- A lista de casos sai pronta na ordem do índice, sem ordenar o projeto inteiro
-- para mostrar uma página.
CREATE INDEX idx_test_cases_order ON test_cases (project_id, suite_id, position, seq);

-- Histórico de um caso: diz se ele já foi executado.
CREATE INDEX idx_execution_results_by_case ON execution_results (case_id);

-- +goose Down
DROP INDEX idx_execution_results_by_case;
DROP INDEX idx_test_cases_order;
DROP TABLE password_resets;
DROP TABLE run_assignees;
ALTER TABLE suites DROP COLUMN archived_at;
