-- +goose Up

-- Perfis: um nome e o que ele deixa fazer num projeto, numa lista separada por
-- vírgulas (domain.Permission). O Root monta os que quiser, e cada pessoa recebe
-- um perfil por projeto.
CREATE TABLE profiles (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    name        TEXT    NOT NULL,
    permissions TEXT    NOT NULL DEFAULT '',
    created_at  INTEGER NOT NULL,
    updated_at  INTEGER NOT NULL
);

CREATE UNIQUE INDEX idx_profiles_name ON profiles (lower(name));

-- Quem já usa o sistema recebe os perfis iniciais aqui. Uma instalação nova os
-- recebe na configuração inicial.
INSERT INTO profiles (id, name, permissions, created_at, updated_at)
SELECT seed.id, seed.name, seed.permissions, CAST(strftime('%s', 'now') AS INTEGER), CAST(strftime('%s', 'now') AS INTEGER)
FROM (
    SELECT 1 AS id, 'Dev' AS name, 'cases.manage,plans.create,runs.execute,bugs.create,docs.write' AS permissions
    UNION ALL
    SELECT 2, 'PO', 'cases.manage,plans.create,plans.manage,bugs.create,docs.write'
    UNION ALL
    SELECT 3, 'QA', 'cases.manage,plans.create,plans.manage,runs.execute,bugs.create,bugs.manage,docs.write'
    UNION ALL
    SELECT 4, COALESCE((SELECT 'Manager' FROM organization WHERE default_locale = 'en'), 'Gestor'),
        'cases.manage,plans.create,plans.manage,runs.execute,bugs.create,bugs.manage,docs.write,reports.view,project.manage'
) AS seed
WHERE EXISTS (SELECT 1 FROM organization) OR EXISTS (SELECT 1 FROM project_members);

-- O Leitor só acompanhava o projeto e escrevia na documentação. Nenhum perfil
-- inicial é assim, então ele continua existindo onde alguém o usa.
INSERT INTO profiles (id, name, permissions, created_at, updated_at)
SELECT 5, COALESCE((SELECT 'Viewer' FROM organization WHERE default_locale = 'en'), 'Leitor'), 'docs.write,reports.view',
    CAST(strftime('%s', 'now') AS INTEGER), CAST(strftime('%s', 'now') AS INTEGER)
WHERE EXISTS (SELECT 1 FROM project_members WHERE role = 'viewer');

-- O papel fixo dá lugar ao perfil: Admin vira Gestor, e Membro, QA.
CREATE TABLE project_members_new (
    project_id INTEGER NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    user_id    INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    profile_id INTEGER NOT NULL REFERENCES profiles (id),
    created_at INTEGER NOT NULL,
    PRIMARY KEY (project_id, user_id)
);

INSERT INTO project_members_new (project_id, user_id, profile_id, created_at)
SELECT project_id, user_id, CASE role WHEN 'admin' THEN 4 WHEN 'member' THEN 3 ELSE 5 END, created_at
FROM project_members;

DROP TABLE project_members;
ALTER TABLE project_members_new RENAME TO project_members;

CREATE INDEX idx_project_members_user ON project_members (user_id);
CREATE INDEX idx_project_members_profile ON project_members (profile_id);

-- Quem só pode criar planos cuida dos que criou. Os planos que já existiam ficam
-- sem autor, com quem gerencia todos.
ALTER TABLE test_plans ADD COLUMN created_by INTEGER REFERENCES users (id) ON DELETE SET NULL;

-- +goose Down
ALTER TABLE test_plans DROP COLUMN created_by;

CREATE TABLE project_members_old (
    project_id INTEGER NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    user_id    INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    role       TEXT    NOT NULL CHECK (role IN ('admin', 'member', 'viewer')),
    created_at INTEGER NOT NULL,
    PRIMARY KEY (project_id, user_id)
);

INSERT INTO project_members_old (project_id, user_id, role, created_at)
SELECT m.project_id, m.user_id, CASE
        WHEN p.permissions LIKE '%project.manage%' THEN 'admin'
        WHEN p.permissions LIKE '%cases.manage%' OR p.permissions LIKE '%runs.execute%' THEN 'member'
        ELSE 'viewer'
    END, m.created_at
FROM project_members m
JOIN profiles p ON p.id = m.profile_id;

DROP TABLE project_members;
ALTER TABLE project_members_old RENAME TO project_members;
CREATE INDEX idx_project_members_user ON project_members (user_id);

DROP TABLE profiles;
