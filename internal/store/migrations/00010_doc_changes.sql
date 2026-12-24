-- +goose Up

-- Uma versão da documentação pode registrar que o sistema testado passou a
-- funcionar de outro jeito, e não só que o texto mudou. system_version é a versão
-- do sistema em que a mudança passou a valer, como nos bugs e nas runs.
ALTER TABLE doc_versions ADD COLUMN behavior INTEGER NOT NULL DEFAULT 0;
ALTER TABLE doc_versions ADD COLUMN system_version TEXT NOT NULL DEFAULT '';

-- A linha do tempo procura as mudanças do projeto inteiro.
CREATE INDEX idx_doc_versions_behavior ON doc_versions (created_at) WHERE behavior = 1;

-- Quando alguém confirmou que a versão do caso continua certa depois de uma
-- mudança no sistema registrada na documentação. Não é conteúdo do caso, então
-- vale também para a versão pronta.
ALTER TABLE case_versions ADD COLUMN docs_checked_at INTEGER;

-- +goose Down
ALTER TABLE case_versions DROP COLUMN docs_checked_at;
DROP INDEX idx_doc_versions_behavior;
ALTER TABLE doc_versions DROP COLUMN system_version;
ALTER TABLE doc_versions DROP COLUMN behavior;
