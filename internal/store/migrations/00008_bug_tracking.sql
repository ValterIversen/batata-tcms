-- +goose Up

-- Em que versão o defeito apareceu e em qual foi corrigido.
ALTER TABLE bugs ADD COLUMN found_version TEXT NOT NULL DEFAULT '';
ALTER TABLE bugs ADD COLUMN fixed_version TEXT NOT NULL DEFAULT '';

-- Tags do bug: identificam o módulo ou a parte do produto afetada.
CREATE TABLE bug_tags (
    bug_id INTEGER NOT NULL REFERENCES bugs (id) ON DELETE CASCADE,
    tag    TEXT    NOT NULL,
    PRIMARY KEY (bug_id, tag)
);

CREATE INDEX idx_bug_tags_tag ON bug_tags (tag);

-- Histórico de situação do bug. É dele que saem o tempo de correção e os
-- reabertos. from_status vazio marca a abertura do bug, e via guarda o nome do
-- token quando a mudança veio pela API.
CREATE TABLE bug_events (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    bug_id      INTEGER NOT NULL REFERENCES bugs (id) ON DELETE CASCADE,
    user_id     INTEGER REFERENCES users (id) ON DELETE SET NULL,
    from_status TEXT    NOT NULL DEFAULT '',
    to_status   TEXT    NOT NULL,
    note        TEXT    NOT NULL DEFAULT '',
    via         TEXT    NOT NULL DEFAULT '',
    created_at  INTEGER NOT NULL
);

CREATE INDEX idx_bug_events_bug ON bug_events (bug_id, id);

-- Contas de teste do projeto. A senha fica legível de propósito: quem lê o
-- cenário precisa entrar com ela. Trocar aqui vale para todos os casos.
CREATE TABLE test_accounts (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    project_id  INTEGER NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    name        TEXT    NOT NULL,
    login       TEXT    NOT NULL,
    password    TEXT    NOT NULL DEFAULT '',
    environment TEXT    NOT NULL DEFAULT '',
    notes       TEXT    NOT NULL DEFAULT '',
    created_at  INTEGER NOT NULL,
    updated_at  INTEGER NOT NULL
);

CREATE UNIQUE INDEX idx_test_accounts_name ON test_accounts (project_id, lower(name));

-- Contas usadas em cada versão do caso.
CREATE TABLE case_accounts (
    version_id INTEGER NOT NULL REFERENCES case_versions (id) ON DELETE CASCADE,
    account_id INTEGER NOT NULL REFERENCES test_accounts (id) ON DELETE CASCADE,
    PRIMARY KEY (version_id, account_id)
);

CREATE INDEX idx_case_accounts_account ON case_accounts (account_id);

-- Objetivo do caso e os dados usados nos passos.
ALTER TABLE case_versions ADD COLUMN description TEXT NOT NULL DEFAULT '';
ALTER TABLE case_versions ADD COLUMN test_data TEXT NOT NULL DEFAULT '';

-- Nome do token quando o conteúdo ou o resultado veio pela API. Vazio quando
-- foi uma pessoa, pela tela.
ALTER TABLE case_versions ADD COLUMN via TEXT NOT NULL DEFAULT '';
ALTER TABLE execution_results ADD COLUMN via TEXT NOT NULL DEFAULT '';

-- Versão testada em cada execução: a mesma run volta a rodar a cada entrega.
ALTER TABLE executions ADD COLUMN build TEXT NOT NULL DEFAULT '';
UPDATE executions SET build = (SELECT build FROM runs WHERE id = executions.run_id);

-- Bugs que já existiam: a versão vem da execução, as tags vêm do caso e o histórico
-- começa na abertura. A data da última mudança de situação não era guardada, e
-- a melhor aproximação é a última alteração do bug.
UPDATE bugs SET found_version = COALESCE((
    SELECT build FROM executions WHERE id = bugs.execution_id
), '');

INSERT INTO bug_tags (bug_id, tag)
SELECT b.id, t.tag
FROM bugs b
JOIN case_tags t ON t.version_id = (
    SELECT id FROM case_versions WHERE case_id = b.case_id ORDER BY version DESC LIMIT 1
);

INSERT INTO bug_events (bug_id, user_id, from_status, to_status, created_at)
SELECT id, reporter_id, '', 'open', created_at FROM bugs;

INSERT INTO bug_events (bug_id, from_status, to_status, created_at)
SELECT id, 'open', status, updated_at FROM bugs WHERE status <> 'open';

-- +goose Down
ALTER TABLE executions DROP COLUMN build;
ALTER TABLE execution_results DROP COLUMN via;
ALTER TABLE case_versions DROP COLUMN via;
ALTER TABLE case_versions DROP COLUMN test_data;
ALTER TABLE case_versions DROP COLUMN description;
DROP TABLE case_accounts;
DROP TABLE test_accounts;
DROP TABLE bug_events;
DROP TABLE bug_tags;
ALTER TABLE bugs DROP COLUMN fixed_version;
ALTER TABLE bugs DROP COLUMN found_version;
