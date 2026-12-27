package store

import (
	"context"
	"database/sql"
	"strconv"
	"strings"
	"time"

	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/store/sqlcgen"
)

// --- Tipos de caso de teste ---

func (s *Store) ListCaseTypes(ctx context.Context, onlyActive bool) ([]domain.CaseType, error) {
	var rows []sqlcgen.CaseType
	var err error

	if onlyActive {
		rows, err = s.q.ListActiveCaseTypes(ctx)
	} else {
		rows, err = s.q.ListCaseTypes(ctx)
	}
	if err != nil {
		return nil, translate(err)
	}

	types := make([]domain.CaseType, 0, len(rows))
	for _, row := range rows {
		types = append(types, domain.CaseType{
			ID:     row.ID,
			Name:   row.Name,
			Active: intToBool(row.Active),
		})
	}
	return types, nil
}

func (s *Store) GetCaseType(ctx context.Context, id int64) (domain.CaseType, error) {
	row, err := s.q.GetCaseType(ctx, id)
	if err != nil {
		return domain.CaseType{}, translate(err)
	}
	return domain.CaseType{ID: row.ID, Name: row.Name, Active: intToBool(row.Active)}, nil
}

func (s *Store) CreateCaseType(ctx context.Context, name string, now time.Time) (domain.CaseType, error) {
	row, err := s.q.CreateCaseType(ctx, sqlcgen.CreateCaseTypeParams{
		Name:      name,
		CreatedAt: now.Unix(),
		UpdatedAt: now.Unix(),
	})
	if err != nil {
		return domain.CaseType{}, translate(err)
	}
	return domain.CaseType{ID: row.ID, Name: row.Name, Active: intToBool(row.Active)}, nil
}

func (s *Store) UpdateCaseType(ctx context.Context, id int64, name string, active bool, now time.Time) (domain.CaseType, error) {
	row, err := s.q.UpdateCaseType(ctx, sqlcgen.UpdateCaseTypeParams{
		ID:        id,
		Name:      name,
		Active:    boolToInt(active),
		UpdatedAt: now.Unix(),
	})
	if err != nil {
		return domain.CaseType{}, translate(err)
	}
	return domain.CaseType{ID: row.ID, Name: row.Name, Active: intToBool(row.Active)}, nil
}

// --- Casos de teste ---

func (s *Store) GetTestCase(ctx context.Context, id int64) (domain.TestCase, error) {
	row, err := s.q.GetTestCase(ctx, id)
	if err != nil {
		return domain.TestCase{}, translate(err)
	}
	return testCaseFromRow(row), nil
}

// CreateTestCase grava o caso e a sua primeira versão em rascunho, dentro de
// uma transação para o número do caso nunca ficar furado.
func (s *Store) CreateTestCase(ctx context.Context, projectID, suiteID int64, version domain.CaseVersion, now time.Time) (domain.TestCase, domain.CaseVersion, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.TestCase{}, domain.CaseVersion{}, err
	}
	defer tx.Rollback()

	q := s.q.WithTx(tx)

	seq, err := q.NextCaseSeq(ctx, projectID)
	if err != nil {
		return domain.TestCase{}, domain.CaseVersion{}, translate(err)
	}
	position, err := q.NextCasePosition(ctx, suiteID)
	if err != nil {
		return domain.TestCase{}, domain.CaseVersion{}, translate(err)
	}

	caseRow, err := q.CreateTestCase(ctx, sqlcgen.CreateTestCaseParams{
		ProjectID: projectID,
		SuiteID:   suiteID,
		Seq:       seq,
		Position:  position,
		CreatedAt: now.Unix(),
		UpdatedAt: now.Unix(),
	})
	if err != nil {
		return domain.TestCase{}, domain.CaseVersion{}, translate(err)
	}

	created, err := insertVersion(ctx, q, caseRow.ID, 1, version, now)
	if err != nil {
		return domain.TestCase{}, domain.CaseVersion{}, err
	}

	if err := tx.Commit(); err != nil {
		return domain.TestCase{}, domain.CaseVersion{}, err
	}

	return testCaseFromRow(caseRow), created, nil
}

// CreateCaseVersion grava uma versão nova do caso, usada tanto para o primeiro
// rascunho quanto para a cópia de uma versão pronta.
func (s *Store) CreateCaseVersion(ctx context.Context, caseID int64, version domain.CaseVersion, now time.Time) (domain.CaseVersion, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.CaseVersion{}, err
	}
	defer tx.Rollback()

	q := s.q.WithTx(tx)

	number, err := q.NextCaseVersionNumber(ctx, caseID)
	if err != nil {
		return domain.CaseVersion{}, translate(err)
	}

	created, err := insertVersion(ctx, q, caseID, number, version, now)
	if err != nil {
		return domain.CaseVersion{}, err
	}

	if err := q.TouchTestCase(ctx, sqlcgen.TouchTestCaseParams{ID: caseID, UpdatedAt: now.Unix()}); err != nil {
		return domain.CaseVersion{}, translate(err)
	}

	if err := tx.Commit(); err != nil {
		return domain.CaseVersion{}, err
	}
	return created, nil
}

// UpdateCaseVersion substitui o conteúdo de uma versão em rascunho, incluindo
// passos e tags.
func (s *Store) UpdateCaseVersion(ctx context.Context, versionID int64, version domain.CaseVersion, now time.Time) (domain.CaseVersion, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.CaseVersion{}, err
	}
	defer tx.Rollback()

	q := s.q.WithTx(tx)

	row, err := q.UpdateCaseVersion(ctx, sqlcgen.UpdateCaseVersionParams{
		ID:            versionID,
		Title:         version.Title,
		Description:   version.Description,
		Preconditions: version.Preconditions,
		TestData:      version.TestData,
		Priority:      string(version.Priority),
		TypeID:        nullInt(version.TypeID),
		Automated:     boolToInt(version.Automated),
		UpdatedAt:     now.Unix(),
	})
	if err != nil {
		return domain.CaseVersion{}, translate(err)
	}

	if err := replaceVersionContent(ctx, q, versionID, version); err != nil {
		return domain.CaseVersion{}, err
	}

	if err := q.TouchTestCase(ctx, sqlcgen.TouchTestCaseParams{ID: row.CaseID, UpdatedAt: now.Unix()}); err != nil {
		return domain.CaseVersion{}, translate(err)
	}

	if err := tx.Commit(); err != nil {
		return domain.CaseVersion{}, err
	}

	result := versionFromRow(row)
	result.Steps = version.Steps
	result.Tags = version.Tags
	result.Accounts = version.Accounts
	return result, nil
}

func insertVersion(ctx context.Context, q *sqlcgen.Queries, caseID, number int64, version domain.CaseVersion, now time.Time) (domain.CaseVersion, error) {
	row, err := q.CreateCaseVersion(ctx, sqlcgen.CreateCaseVersionParams{
		CaseID:        caseID,
		Version:       number,
		Status:        string(version.Status),
		Title:         version.Title,
		Description:   version.Description,
		Preconditions: version.Preconditions,
		TestData:      version.TestData,
		Priority:      string(version.Priority),
		TypeID:        nullInt(version.TypeID),
		Automated:     boolToInt(version.Automated),
		CreatedBy:     nullInt(version.CreatedBy),
		Via:           version.Via,
		CreatedAt:     now.Unix(),
		UpdatedAt:     now.Unix(),
	})
	if err != nil {
		return domain.CaseVersion{}, translate(err)
	}

	if err := replaceVersionContent(ctx, q, row.ID, version); err != nil {
		return domain.CaseVersion{}, err
	}

	created := versionFromRow(row)
	created.Steps = version.Steps
	created.Tags = version.Tags
	created.Accounts = version.Accounts
	return created, nil
}

func replaceVersionContent(ctx context.Context, q *sqlcgen.Queries, versionID int64, version domain.CaseVersion) error {
	if err := q.DeleteCaseSteps(ctx, versionID); err != nil {
		return translate(err)
	}
	for i, step := range version.Steps {
		if err := q.CreateCaseStep(ctx, sqlcgen.CreateCaseStepParams{
			VersionID: versionID,
			Position:  int64(i),
			Action:    step.Action,
			Expected:  step.Expected,
		}); err != nil {
			return translate(err)
		}
	}

	if err := q.DeleteCaseTags(ctx, versionID); err != nil {
		return translate(err)
	}
	for _, tag := range version.Tags {
		if err := q.CreateCaseTag(ctx, sqlcgen.CreateCaseTagParams{VersionID: versionID, Tag: tag}); err != nil {
			return translate(err)
		}
	}

	if err := q.DeleteCaseAccounts(ctx, versionID); err != nil {
		return translate(err)
	}
	for _, account := range version.Accounts {
		if err := q.AddCaseAccount(ctx, sqlcgen.AddCaseAccountParams{VersionID: versionID, AccountID: account.ID}); err != nil {
			return translate(err)
		}
	}

	return nil
}

func (s *Store) SetCaseVersionStatus(ctx context.Context, versionID int64, status domain.CaseStatus, now time.Time) error {
	return translate(s.q.SetCaseVersionStatus(ctx, sqlcgen.SetCaseVersionStatusParams{
		ID:        versionID,
		Status:    string(status),
		UpdatedAt: now.Unix(),
	}))
}

// GetCaseVersion traz a versão já com passos e tags carregados.
func (s *Store) GetCaseVersion(ctx context.Context, id int64) (domain.CaseVersion, error) {
	row, err := s.q.GetCaseVersion(ctx, id)
	if err != nil {
		return domain.CaseVersion{}, translate(err)
	}
	return s.hydrateVersion(ctx, versionFromRow(row))
}

func (s *Store) ListCaseVersions(ctx context.Context, caseID int64) ([]domain.CaseVersion, error) {
	rows, err := s.q.ListCaseVersions(ctx, caseID)
	if err != nil {
		return nil, translate(err)
	}
	versions := make([]domain.CaseVersion, 0, len(rows))
	for _, row := range rows {
		versions = append(versions, versionFromRow(row))
	}
	return versions, nil
}

// LatestCaseVersion é a versão de maior número, independentemente do status.
func (s *Store) LatestCaseVersion(ctx context.Context, caseID int64) (domain.CaseVersion, error) {
	row, err := s.q.LatestCaseVersion(ctx, caseID)
	if err != nil {
		return domain.CaseVersion{}, translate(err)
	}
	return s.hydrateVersion(ctx, versionFromRow(row))
}

// LatestReadyCaseVersion é a última versão pronta, que é a que entra em planos
// e runs.
func (s *Store) LatestReadyCaseVersion(ctx context.Context, caseID int64) (domain.CaseVersion, error) {
	row, err := s.q.LatestReadyCaseVersion(ctx, caseID)
	if err != nil {
		return domain.CaseVersion{}, translate(err)
	}
	return s.hydrateVersion(ctx, versionFromRow(row))
}

// DraftCaseVersion devolve o rascunho aberto do caso, se houver.
func (s *Store) DraftCaseVersion(ctx context.Context, caseID int64) (domain.CaseVersion, error) {
	row, err := s.q.DraftCaseVersion(ctx, caseID)
	if err != nil {
		return domain.CaseVersion{}, translate(err)
	}
	return s.hydrateVersion(ctx, versionFromRow(row))
}

func (s *Store) hydrateVersion(ctx context.Context, version domain.CaseVersion) (domain.CaseVersion, error) {
	steps, err := s.q.ListCaseSteps(ctx, version.ID)
	if err != nil {
		return version, translate(err)
	}
	version.Steps = make([]domain.Step, 0, len(steps))
	for _, step := range steps {
		version.Steps = append(version.Steps, domain.Step{
			Position: int(step.Position),
			Action:   step.Action,
			Expected: step.Expected,
		})
	}

	tags, err := s.q.ListCaseTags(ctx, version.ID)
	if err != nil {
		return version, translate(err)
	}
	version.Tags = tags

	accounts, err := s.q.ListCaseAccounts(ctx, version.ID)
	if err != nil {
		return version, translate(err)
	}
	version.Accounts = make([]domain.TestAccount, 0, len(accounts))
	for _, row := range accounts {
		version.Accounts = append(version.Accounts, accountFromRow(row))
	}

	if version.TypeID != nil {
		if caseType, err := s.GetCaseType(ctx, *version.TypeID); err == nil {
			version.TypeName = caseType.Name
		}
	}

	return version, nil
}

func (s *Store) MoveTestCase(ctx context.Context, id, suiteID, position int64, now time.Time) error {
	return translate(s.q.MoveTestCase(ctx, sqlcgen.MoveTestCaseParams{
		ID:        id,
		SuiteID:   suiteID,
		Position:  position,
		UpdatedAt: now.Unix(),
	}))
}

func (s *Store) SetTestCaseArchived(ctx context.Context, id int64, archivedAt *time.Time, now time.Time) error {
	var value sql.NullInt64
	if archivedAt != nil {
		value = sql.NullInt64{Int64: archivedAt.Unix(), Valid: true}
	}
	return translate(s.q.SetTestCaseArchived(ctx, sqlcgen.SetTestCaseArchivedParams{
		ID:         id,
		ArchivedAt: value,
		UpdatedAt:  now.Unix(),
	}))
}

func (s *Store) DeleteTestCase(ctx context.Context, id int64) error {
	return translate(s.q.DeleteTestCase(ctx, id))
}

func (s *Store) NextCasePosition(ctx context.Context, suiteID int64) (int64, error) {
	position, err := s.q.NextCasePosition(ctx, suiteID)
	return position, translate(err)
}

func (s *Store) ListProjectTags(ctx context.Context, projectID int64) ([]string, error) {
	tags, err := s.q.ListProjectTags(ctx, projectID)
	return tags, translate(err)
}

// CaseTags lista as tags de uma versão.
func (s *Store) CaseTags(ctx context.Context, versionID int64) ([]string, error) {
	tags, err := s.q.ListCaseTags(ctx, versionID)
	return tags, translate(err)
}

// ListProjectBugTags lista as tags usadas nos bugs do projeto.
func (s *Store) ListProjectBugTags(ctx context.Context, projectID int64) ([]string, error) {
	tags, err := s.q.ListProjectBugTags(ctx, projectID)
	return tags, translate(err)
}

// ListCases devolve cada caso com a sua versão mais recente. A consulta é
// escrita à mão porque os filtros são dinâmicos.
func (s *Store) ListCases(ctx context.Context, projectID int64, filter domain.CaseFilter) ([]domain.CaseSummary, error) {
	var sb strings.Builder

	sb.WriteString(`
		SELECT
			c.id, c.project_id, c.suite_id, c.seq, c.position, c.archived_at,
			c.created_at, c.updated_at,
			v.id, v.version, v.status, v.title, v.description, v.preconditions, v.test_data,
			v.priority, v.type_id, v.automated, v.created_at, v.updated_at,
			COALESCE(t.name, '')
		`)
	var args []any
	if filter.Limit > 0 && !filter.ByVersion() {
		// Sem filtro que olhe para a versão, a página é escolhida só no índice
		// dos casos, e a versão é buscada apenas para as linhas que aparecem.
		// Antes, pular até a última página lia a versão de todos os casos.
		sb.WriteString("FROM (SELECT c.id FROM test_cases c")
		args = caseWhereSQL(&sb, projectID, filter)
		sb.WriteString(" ORDER BY c.suite_id, c.position, c.seq LIMIT ? OFFSET ?) page")
		args = append(args, filter.Limit, filter.Offset)
		sb.WriteString(`
			JOIN test_cases c ON c.id = page.id
			JOIN case_versions v ON v.id = ` + latestVersion + `
			LEFT JOIN case_types t ON t.id = v.type_id
			ORDER BY c.suite_id, c.position, c.seq`)
	} else {
		args = caseFilterSQL(&sb, projectID, filter)
		sb.WriteString(" ORDER BY c.suite_id, c.position, c.seq")
		if filter.Limit > 0 {
			sb.WriteString(" LIMIT ? OFFSET ?")
			args = append(args, filter.Limit, filter.Offset)
		}
	}

	rows, err := s.db.QueryContext(ctx, sb.String(), args...)
	if err != nil {
		return nil, translate(err)
	}
	defer rows.Close()

	summaries := []domain.CaseSummary{}
	for rows.Next() {
		var (
			c          domain.TestCase
			v          domain.CaseVersion
			archivedAt sql.NullInt64
			typeID     sql.NullInt64
			automated  int64
			createdAt  int64
			updatedAt  int64
			vCreated   int64
			vUpdated   int64
			status     string
			priority   string
			typeName   string
		)

		if err := rows.Scan(
			&c.ID, &c.ProjectID, &c.SuiteID, &c.Seq, &c.Position, &archivedAt,
			&createdAt, &updatedAt,
			&v.ID, &v.Version, &status, &v.Title, &v.Description, &v.Preconditions, &v.TestData,
			&priority, &typeID, &automated, &vCreated, &vUpdated,
			&typeName,
		); err != nil {
			return nil, err
		}

		c.Archived = archivedAt.Valid
		c.ArchivedAt = nullTime(archivedAt)
		c.CreatedAt = toTime(createdAt)
		c.UpdatedAt = toTime(updatedAt)

		v.CaseID = c.ID
		v.Status = domain.CaseStatus(status)
		v.Priority = domain.Priority(priority)
		v.Automated = intToBool(automated)
		v.CreatedAt = toTime(vCreated)
		v.UpdatedAt = toTime(vUpdated)
		v.TypeName = typeName
		if typeID.Valid {
			id := typeID.Int64
			v.TypeID = &id
		}

		summaries = append(summaries, domain.CaseSummary{Case: c, Version: v})
	}

	return summaries, rows.Err()
}

// CountCases conta os casos do filtro, ignorando a paginação.
func (s *Store) CountCases(ctx context.Context, projectID int64, filter domain.CaseFilter) (int, error) {
	var sb strings.Builder
	sb.WriteString("SELECT COUNT(*) ")
	filter.Limit, filter.Offset = 0, 0

	// Sem filtro sobre o conteúdo da versão, contar dispensa a junção com ela,
	// que é a parte cara em projetos grandes. "Só prontos" vira uma consulta
	// ao índice das versões.
	content := filter
	content.OnlyReady = false
	var args []any
	if !content.ByVersion() {
		sb.WriteString("FROM test_cases c")
		args = caseWhereSQL(&sb, projectID, filter)
		if filter.OnlyReady {
			sb.WriteString(" AND EXISTS (SELECT 1 FROM case_versions WHERE case_id = c.id AND status = 'ready')")
		}
	} else {
		args = caseFilterSQL(&sb, projectID, filter)
	}

	var total int
	err := s.db.QueryRowContext(ctx, sb.String(), args...).Scan(&total)
	return total, translate(err)
}

// caseFilterSQL escreve o FROM e o WHERE comuns à listagem e à contagem.
func caseFilterSQL(sb *strings.Builder, projectID int64, filter domain.CaseFilter) []any {
	ready := ""
	if filter.OnlyReady {
		ready = " AND status = 'ready'"
	}
	sb.WriteString(`FROM test_cases c
		JOIN case_versions v ON v.id = (
			SELECT id FROM case_versions WHERE case_id = c.id` + ready + ` ORDER BY version DESC LIMIT 1
		)
		LEFT JOIN case_types t ON t.id = v.type_id`)
	return caseWhereSQL(sb, projectID, filter)
}

// caseWhereSQL escreve o WHERE do filtro. As condições sobre a versão usam o
// apelido v, então só valem junto com o FROM de caseFilterSQL.
func caseWhereSQL(sb *strings.Builder, projectID int64, filter domain.CaseFilter) []any {
	args := []any{projectID}
	sb.WriteString(" WHERE c.project_id = ?")

	if !filter.IncludeArchived {
		sb.WriteString(" AND c.archived_at IS NULL")
	}
	if filter.SuiteID != 0 {
		if filter.IncludeSubSuites {
			sb.WriteString(" AND c.suite_id IN (" + suiteTreeCTE + " SELECT id FROM tree)")
		} else {
			sb.WriteString(" AND c.suite_id = ?")
		}
		args = append(args, filter.SuiteID)
	}
	if filter.ExcludeRunID != 0 {
		sb.WriteString(" AND c.id NOT IN (SELECT case_id FROM run_cases WHERE run_id = ?)")
		args = append(args, filter.ExcludeRunID)
	}
	if filter.ExcludePlanID != 0 {
		sb.WriteString(" AND c.id NOT IN (SELECT case_id FROM test_plan_items WHERE plan_id = ?)")
		args = append(args, filter.ExcludePlanID)
	}
	if filter.Status != "" {
		sb.WriteString(" AND v.status = ?")
		args = append(args, string(filter.Status))
	}
	if filter.Priority != "" {
		sb.WriteString(" AND v.priority = ?")
		args = append(args, string(filter.Priority))
	}
	if filter.TypeID != 0 {
		sb.WriteString(" AND v.type_id = ?")
		args = append(args, filter.TypeID)
	}
	if filter.Tag != "" {
		sb.WriteString(" AND EXISTS (SELECT 1 FROM case_tags ct WHERE ct.version_id = v.id AND ct.tag = ?)")
		args = append(args, filter.Tag)
	}
	if query := strings.TrimSpace(filter.Query); query != "" {
		// Busca pelo título ou pelo número do caso (o usuário digita "123",
		// "#123" ou "APP-123"). O LIKE do SQLite já ignora maiúsculas, e o
		// número só entra na conta quando o texto tem cara de número.
		sb.WriteString(` AND (v.title LIKE '%' || ? || '%' ESCAPE '\'`)
		args = append(args, escapeLike(query))
		if prefix, seq, ok := caseRef(query); ok {
			sb.WriteString(" OR (c.seq = ? AND ? IN ('', (SELECT upper(key) FROM projects WHERE id = ?)))")
			args = append(args, seq, prefix, projectID)
		}
		sb.WriteString(")")
	}

	return args
}

// escapeLike faz o % e o _ digitados valerem como texto no LIKE.
func escapeLike(text string) string {
	return strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(text)
}

// caseRef lê o número de um caso digitado como "123", "#123" ou "APP-123",
// devolvendo a chave do projeto em maiúsculas (vazia quando não veio).
func caseRef(query string) (prefix string, seq int64, ok bool) {
	ref := strings.TrimPrefix(query, "#")
	if i := strings.LastIndex(ref, "-"); i >= 0 {
		prefix, ref = strings.ToUpper(ref[:i]), ref[i+1:]
		if prefix == "" {
			return "", 0, false
		}
	}
	seq, err := strconv.ParseInt(ref, 10, 64)
	if err != nil || seq <= 0 || strings.HasPrefix(ref, "+") {
		return "", 0, false
	}
	return prefix, seq, true
}

func testCaseFromRow(row sqlcgen.TestCase) domain.TestCase {
	return domain.TestCase{
		ID:         row.ID,
		ProjectID:  row.ProjectID,
		SuiteID:    row.SuiteID,
		Seq:        row.Seq,
		Position:   row.Position,
		Archived:   row.ArchivedAt.Valid,
		ArchivedAt: nullTime(row.ArchivedAt),
		CreatedAt:  toTime(row.CreatedAt),
		UpdatedAt:  toTime(row.UpdatedAt),
	}
}

func versionFromRow(row sqlcgen.CaseVersion) domain.CaseVersion {
	version := domain.CaseVersion{
		ID:            row.ID,
		CaseID:        row.CaseID,
		Version:       row.Version,
		Status:        domain.CaseStatus(row.Status),
		Title:         row.Title,
		Description:   row.Description,
		Preconditions: row.Preconditions,
		TestData:      row.TestData,
		Priority:      domain.Priority(row.Priority),
		Automated:     intToBool(row.Automated),
		Via:           row.Via,
		CreatedAt:     toTime(row.CreatedAt),
		UpdatedAt:     toTime(row.UpdatedAt),
	}
	if row.TypeID.Valid {
		id := row.TypeID.Int64
		version.TypeID = &id
	}
	if row.CreatedBy.Valid {
		id := row.CreatedBy.Int64
		version.CreatedBy = &id
	}
	version.DocsCheckedAt = nullTime(row.DocsCheckedAt)
	return version
}

// CheckCaseVersionDocs registra que a versão continua certa depois das mudanças
// no sistema registradas até agora.
func (s *Store) CheckCaseVersionDocs(ctx context.Context, versionID int64, now time.Time) error {
	return translate(s.q.CheckCaseVersionDocs(ctx, sqlcgen.CheckCaseVersionDocsParams{
		ID:            versionID,
		DocsCheckedAt: sql.NullInt64{Int64: now.Unix(), Valid: true},
	}))
}

// CaseHasResults diz se o caso já entrou em alguma execução.
func (s *Store) CaseHasResults(ctx context.Context, caseID int64) (bool, error) {
	count, err := s.q.CountCaseResults(ctx, caseID)
	return count > 0, translate(err)
}
