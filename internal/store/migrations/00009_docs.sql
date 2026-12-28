-- +goose Up

-- Documentação do projeto: páginas em Markdown, uma dentro da outra. O texto
-- aqui é o publicado; as versões anteriores e as propostas ficam em doc_versions.
-- version 0 é uma página que ainda não teve o texto aprovado.
CREATE TABLE doc_pages (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    project_id  INTEGER NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    parent_id   INTEGER REFERENCES doc_pages (id) ON DELETE CASCADE,
    title       TEXT    NOT NULL,
    body        TEXT    NOT NULL DEFAULT '',
    position    INTEGER NOT NULL DEFAULT 0,
    version     INTEGER NOT NULL DEFAULT 0,
    -- Última vez que alguém confirmou que o texto continua certo.
    reviewed_at INTEGER,
    reviewed_by INTEGER REFERENCES users (id) ON DELETE SET NULL,
    archived_at INTEGER,
    created_at  INTEGER NOT NULL,
    updated_at  INTEGER NOT NULL
);

CREATE INDEX idx_doc_pages_project ON doc_pages (project_id, parent_id, position);

-- As mesmas tags dos casos e dos bugs: é por elas que a página se liga a eles.
CREATE TABLE doc_tags (
    page_id INTEGER NOT NULL REFERENCES doc_pages (id) ON DELETE CASCADE,
    tag     TEXT    NOT NULL,
    PRIMARY KEY (page_id, tag)
);

CREATE INDEX idx_doc_tags_tag ON doc_tags (tag);

-- Cada texto publicado vira uma versão numerada. number vazio é uma proposta
-- esperando a aprovação de uma pessoa, e base é a versão de que ela partiu.
CREATE TABLE doc_versions (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    page_id     INTEGER NOT NULL REFERENCES doc_pages (id) ON DELETE CASCADE,
    number      INTEGER,
    base        INTEGER NOT NULL DEFAULT 0,
    title       TEXT    NOT NULL,
    body        TEXT    NOT NULL DEFAULT '',
    tags        TEXT    NOT NULL DEFAULT '',
    note        TEXT    NOT NULL DEFAULT '',
    author_id   INTEGER REFERENCES users (id) ON DELETE SET NULL,
    via         TEXT    NOT NULL DEFAULT '',
    approved_by INTEGER REFERENCES users (id) ON DELETE SET NULL,
    created_at  INTEGER NOT NULL
);

CREATE UNIQUE INDEX idx_doc_versions_number ON doc_versions (page_id, number);
-- Uma proposta por página de cada vez, para a comparação ter um lado só.
CREATE UNIQUE INDEX idx_doc_versions_pending ON doc_versions (page_id) WHERE number IS NULL;

-- As imagens da documentação são do projeto (owner_id é o id dele): excluir uma
-- página não quebra outra que use a mesma imagem. O SQLite não altera um CHECK,
-- então a tabela é refeita.
CREATE TABLE attachments_new (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    owner_type  TEXT    NOT NULL CHECK (owner_type IN ('result', 'bug', 'doc')),
    owner_id    INTEGER NOT NULL,
    filename    TEXT    NOT NULL,
    mime        TEXT    NOT NULL DEFAULT '',
    size        INTEGER NOT NULL DEFAULT 0,
    storage_key TEXT    NOT NULL,
    uploaded_by INTEGER REFERENCES users (id) ON DELETE SET NULL,
    created_at  INTEGER NOT NULL
);

INSERT INTO attachments_new (id, owner_type, owner_id, filename, mime, size, storage_key, uploaded_by, created_at)
SELECT id, owner_type, owner_id, filename, mime, size, storage_key, uploaded_by, created_at FROM attachments;

DROP TABLE attachments;
ALTER TABLE attachments_new RENAME TO attachments;
CREATE INDEX idx_attachments_owner ON attachments (owner_type, owner_id);

-- +goose Down
CREATE TABLE attachments_old (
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

INSERT INTO attachments_old (id, owner_type, owner_id, filename, mime, size, storage_key, uploaded_by, created_at)
SELECT id, owner_type, owner_id, filename, mime, size, storage_key, uploaded_by, created_at FROM attachments
WHERE owner_type <> 'doc';

DROP TABLE attachments;
ALTER TABLE attachments_old RENAME TO attachments;
CREATE INDEX idx_attachments_owner ON attachments (owner_type, owner_id);

DROP TABLE doc_versions;
DROP TABLE doc_tags;
DROP TABLE doc_pages;
