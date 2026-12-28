-- +goose Up

-- Registro das tags do projeto: o vocabulário que a equipe já usa, de onde
-- saem as sugestões enquanto alguém digita. Toda tag gravada num caso, num bug
-- ou numa página entra aqui pelos gatilhos abaixo, venha da tela, da API ou de
-- uma importação.
CREATE TABLE tags (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    project_id INTEGER NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    name       TEXT    NOT NULL,
    created_at INTEGER NOT NULL
);

CREATE UNIQUE INDEX idx_tags_name ON tags (project_id, name);

INSERT OR IGNORE INTO tags (project_id, name, created_at)
SELECT DISTINCT c.project_id, t.tag, CAST(strftime('%s', 'now') AS INTEGER)
FROM case_tags t
JOIN case_versions v ON v.id = t.version_id
JOIN test_cases c ON c.id = v.case_id;

INSERT OR IGNORE INTO tags (project_id, name, created_at)
SELECT DISTINCT b.project_id, t.tag, CAST(strftime('%s', 'now') AS INTEGER)
FROM bug_tags t
JOIN bugs b ON b.id = t.bug_id;

INSERT OR IGNORE INTO tags (project_id, name, created_at)
SELECT DISTINCT p.project_id, t.tag, CAST(strftime('%s', 'now') AS INTEGER)
FROM doc_tags t
JOIN doc_pages p ON p.id = t.page_id;

-- +goose StatementBegin
CREATE TRIGGER trg_case_tags_registry AFTER INSERT ON case_tags
BEGIN
    INSERT OR IGNORE INTO tags (project_id, name, created_at)
    SELECT c.project_id, NEW.tag, CAST(strftime('%s', 'now') AS INTEGER)
    FROM case_versions v
    JOIN test_cases c ON c.id = v.case_id
    WHERE v.id = NEW.version_id;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER trg_bug_tags_registry AFTER INSERT ON bug_tags
BEGIN
    INSERT OR IGNORE INTO tags (project_id, name, created_at)
    SELECT project_id, NEW.tag, CAST(strftime('%s', 'now') AS INTEGER)
    FROM bugs
    WHERE id = NEW.bug_id;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER trg_doc_tags_registry AFTER INSERT ON doc_tags
BEGIN
    INSERT OR IGNORE INTO tags (project_id, name, created_at)
    SELECT project_id, NEW.tag, CAST(strftime('%s', 'now') AS INTEGER)
    FROM doc_pages
    WHERE id = NEW.page_id;
END;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER trg_doc_tags_registry;
DROP TRIGGER trg_bug_tags_registry;
DROP TRIGGER trg_case_tags_registry;
DROP TABLE tags;
