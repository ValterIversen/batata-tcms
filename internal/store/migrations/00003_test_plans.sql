-- +goose Up

-- Planos de teste: conjuntos nomeados de casos, com a versão de cada um
-- fixada, para montar runs rapidamente.
CREATE TABLE test_plans (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    project_id  INTEGER NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    name        TEXT    NOT NULL,
    description TEXT    NOT NULL DEFAULT '',
    active      INTEGER NOT NULL DEFAULT 1,
    created_at  INTEGER NOT NULL,
    updated_at  INTEGER NOT NULL
);

CREATE INDEX idx_test_plans_project ON test_plans (project_id, active);
CREATE UNIQUE INDEX idx_test_plans_name ON test_plans (project_id, lower(name));

-- Itens do plano. version_id aponta para a versão exata escolhida, de modo que
-- editar o caso depois não muda o plano.
CREATE TABLE test_plan_items (
    plan_id    INTEGER NOT NULL REFERENCES test_plans (id) ON DELETE CASCADE,
    case_id    INTEGER NOT NULL REFERENCES test_cases (id) ON DELETE CASCADE,
    version_id INTEGER NOT NULL REFERENCES case_versions (id) ON DELETE CASCADE,
    position   INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (plan_id, case_id)
);

CREATE INDEX idx_test_plan_items_plan ON test_plan_items (plan_id, position);

-- +goose Down
DROP TABLE test_plan_items;
DROP TABLE test_plans;
