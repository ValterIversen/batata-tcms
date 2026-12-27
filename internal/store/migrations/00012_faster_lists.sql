-- +goose Up

-- Índices medidos com um projeto de 50 mil casos (make perf).

-- A contagem por suíte e a ordem da lista de casos leem só o índice, sem abrir
-- a linha de cada caso para saber se ele está arquivado.
DROP INDEX idx_test_cases_order;
CREATE INDEX idx_test_cases_order ON test_cases (project_id, suite_id, position, seq, archived_at);

-- O relatório conta os resultados de cada execução por situação e, com filtro
-- de tag, olha o caso de cada um: tudo sai do índice.
DROP INDEX idx_execution_results_status;
CREATE INDEX idx_execution_results_status ON execution_results (execution_id, status, case_id);

-- Partindo da tag, chega às versões sem abrir a tabela.
DROP INDEX idx_case_tags_tag;
CREATE INDEX idx_case_tags_tag ON case_tags (tag, version_id);

-- +goose Down
DROP INDEX idx_case_tags_tag;
CREATE INDEX idx_case_tags_tag ON case_tags (tag);
DROP INDEX idx_execution_results_status;
CREATE INDEX idx_execution_results_status ON execution_results (execution_id, status);
DROP INDEX idx_test_cases_order;
CREATE INDEX idx_test_cases_order ON test_cases (project_id, suite_id, position, seq);
