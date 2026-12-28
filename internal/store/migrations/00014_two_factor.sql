-- +goose Up

-- Confirmação em duas etapas: cada pessoa liga na própria conta, e a organização
-- pode exigir de todas.
ALTER TABLE users ADD COLUMN two_factor INTEGER NOT NULL DEFAULT 0;
ALTER TABLE organization ADD COLUMN require_two_factor INTEGER NOT NULL DEFAULT 0;

-- Códigos enviados por e-mail. O resumo do código depende do segredo que só o
-- navegador de quem pediu tem, então o banco sozinho não basta para descobri-lo.
CREATE TABLE login_codes (
    token_hash TEXT    PRIMARY KEY,
    user_id    INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    -- Para entrar ou para ligar a segunda etapa: um não serve no lugar do outro.
    purpose    TEXT    NOT NULL CHECK (purpose IN ('login', 'enable')),
    code_hash  TEXT    NOT NULL,
    expires_at INTEGER NOT NULL,
    created_at INTEGER NOT NULL
);

CREATE INDEX idx_login_codes_user ON login_codes (user_id, created_at);

-- +goose Down
DROP TABLE login_codes;
ALTER TABLE organization DROP COLUMN require_two_factor;
ALTER TABLE users DROP COLUMN two_factor;
