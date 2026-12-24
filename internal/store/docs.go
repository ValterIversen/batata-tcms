package store

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/store/sqlcgen"
)

// DocContent é o texto de uma página e quem o escreveu.
type DocContent struct {
	Title string
	Body  string
	Tags  []string
	Note  string
	// Behavior e SystemVersion registram uma mudança no sistema testado.
	Behavior      bool
	SystemVersion string
	AuthorID      *int64
	Via           string
}

// docSelect traz a página com as tags, quem escreveu a versão publicada, quem
// revisou por último, a última mudança no sistema e se há uma proposta esperando.
// O primeiro parâmetro diz se o texto vem junto.
const docSelect = `
	SELECT p.id, p.project_id, p.parent_id, p.title, CASE WHEN ? = 1 THEN p.body ELSE '' END, p.body <> '',
		p.position, p.version, p.reviewed_at, COALESCE(r.name, ''), COALESCE(a.name, ''), COALESCE(v.via, ''),
		p.archived_at IS NOT NULL, p.created_at, p.updated_at,
		EXISTS (SELECT 1 FROM doc_versions WHERE page_id = p.id AND number IS NULL),
		COALESCE((SELECT group_concat(tag, char(31)) FROM (
			SELECT tag FROM doc_tags WHERE page_id = p.id ORDER BY tag
		)), ''),
		COALESCE(c.number, 0), COALESCE(c.system_version, ''), COALESCE(c.created_at, 0)
	FROM doc_pages p
	LEFT JOIN doc_versions v ON v.page_id = p.id AND v.number = p.version
	LEFT JOIN doc_versions c ON c.id = (
		SELECT id FROM doc_versions WHERE page_id = p.id AND behavior = 1 AND number IS NOT NULL ORDER BY number DESC LIMIT 1
	)
	LEFT JOIN users a ON a.id = v.author_id
	LEFT JOIN users r ON r.id = p.reviewed_by`

func scanDoc(rows *sql.Rows) (domain.DocPage, error) {
	var (
		page       domain.DocPage
		parentID   sql.NullInt64
		reviewedAt sql.NullInt64
		createdAt  int64
		updatedAt  int64
		tags       string
		changedAt  int64
	)
	if err := rows.Scan(&page.ID, &page.ProjectID, &parentID, &page.Title, &page.Body, &page.HasText,
		&page.Position, &page.Version, &reviewedAt, &page.ReviewedBy, &page.AuthorName, &page.Via,
		&page.Archived, &createdAt, &updatedAt, &page.Pending, &tags,
		&page.LastChange.Number, &page.LastChange.SystemVersion, &changedAt); err != nil {
		return domain.DocPage{}, err
	}
	if page.LastChange.Number > 0 {
		page.LastChange.At = toTime(changedAt)
	}
	if parentID.Valid {
		page.ParentID = &parentID.Int64
	}
	page.ReviewedAt = nullTime(reviewedAt)
	page.CreatedAt = toTime(createdAt)
	page.UpdatedAt = toTime(updatedAt)
	page.Tags = splitTags(tags)
	return page, nil
}

func splitTags(joined string) []string {
	if joined == "" {
		return []string{}
	}
	return strings.Split(joined, "\x1f")
}

// ListDocs devolve as páginas do projeto na ordem em que aparecem dentro de cada
// pai.
func (s *Store) ListDocs(ctx context.Context, projectID int64, filter domain.DocFilter) ([]domain.DocPage, error) {
	return s.listDocs(ctx, docSelect+`
		WHERE p.project_id = ? AND (p.archived_at IS NOT NULL) = ?
		ORDER BY p.position, p.title COLLATE NOCASE`,
		boolToInt(filter.WithBody), projectID, boolToInt(filter.Archived))
}

// ListDocsByTags devolve, sem os textos, as páginas publicadas que têm alguma das
// tags. É o que liga um caso ou um bug à documentação do módulo.
func (s *Store) ListDocsByTags(ctx context.Context, projectID int64, tags []string) ([]domain.DocPage, error) {
	if len(tags) == 0 {
		return nil, nil
	}
	args := []any{0, projectID}
	for _, tag := range tags {
		args = append(args, tag)
	}
	return s.listDocs(ctx, docSelect+`
		WHERE p.project_id = ? AND p.archived_at IS NULL AND p.version > 0
			AND EXISTS (SELECT 1 FROM doc_tags WHERE page_id = p.id AND tag IN (`+placeholders(len(tags))+`))
		ORDER BY p.title COLLATE NOCASE`, args...)
}

func (s *Store) listDocs(ctx context.Context, query string, args ...any) ([]domain.DocPage, error) {
	pages := []domain.DocPage{}
	err := s.each(ctx, func(rows *sql.Rows) error {
		page, err := scanDoc(rows)
		if err != nil {
			return err
		}
		pages = append(pages, page)
		return nil
	}, query, args...)
	return pages, err
}

func placeholders(n int) string { return strings.TrimSuffix(strings.Repeat("?,", n), ",") }

func (s *Store) GetDoc(ctx context.Context, id int64) (domain.DocPage, error) {
	pages, err := s.listDocs(ctx, docSelect+" WHERE p.id = ?", 1, id)
	if err != nil {
		return domain.DocPage{}, err
	}
	if len(pages) == 0 {
		return domain.DocPage{}, domain.ErrNotFound
	}
	return pages[0], nil
}

// CreateDoc cria a página já publicada, na versão 1.
func (s *Store) CreateDoc(ctx context.Context, projectID int64, parentID *int64, content DocContent, now time.Time) (int64, error) {
	var id int64
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		q := s.q.WithTx(tx)
		var err error
		if id, err = createDocPage(ctx, q, projectID, parentID, content.Title, now); err != nil {
			return err
		}
		return publishDoc(ctx, q, id, 1, content, now)
	})
	return id, err
}

// CreateDocDraft cria a página sem texto publicado, para receber uma proposta.
func (s *Store) CreateDocDraft(ctx context.Context, projectID int64, parentID *int64, title string, now time.Time) (int64, error) {
	id, err := createDocPage(ctx, s.q, projectID, parentID, title, now)
	return id, translate(err)
}

func createDocPage(ctx context.Context, q *sqlcgen.Queries, projectID int64, parentID *int64, title string, now time.Time) (int64, error) {
	position, err := q.NextDocPosition(ctx, sqlcgen.NextDocPositionParams{ProjectID: projectID, ParentID: nullInt(parentID)})
	if err != nil {
		return 0, err
	}
	return q.CreateDocPage(ctx, sqlcgen.CreateDocPageParams{
		ProjectID: projectID,
		ParentID:  nullInt(parentID),
		Title:     title,
		Position:  position,
		CreatedAt: now.Unix(),
		UpdatedAt: now.Unix(),
	})
}

// PublishDoc guarda o texto como a próxima versão. Se ele nasceu de uma proposta
// editada antes de aprovar, a proposta sai de cena junto.
func (s *Store) PublishDoc(ctx context.Context, page domain.DocPage, content DocContent, dropProposal bool, now time.Time) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		q := s.q.WithTx(tx)
		if dropProposal {
			if err := q.DeleteDocProposal(ctx, page.ID); err != nil {
				return err
			}
		}
		return publishDoc(ctx, q, page.ID, page.Version+1, content, now)
	})
}

// publishDoc grava a versão e a deixa no ar. Publicar conta como revisão.
func publishDoc(ctx context.Context, q *sqlcgen.Queries, id, version int64, content DocContent, now time.Time) error {
	if err := createDocVersion(ctx, q, id, sql.NullInt64{Int64: version, Valid: true}, version-1, content, now); err != nil {
		return err
	}
	return showDoc(ctx, q, id, version, content, content.AuthorID, now)
}

func createDocVersion(ctx context.Context, q *sqlcgen.Queries, id int64, number sql.NullInt64, base int64, content DocContent, now time.Time) error {
	// A versão do sistema só tem sentido em uma mudança no sistema.
	if !content.Behavior {
		content.SystemVersion = ""
	}
	return q.CreateDocVersion(ctx, sqlcgen.CreateDocVersionParams{
		PageID:        id,
		Number:        number,
		Base:          base,
		Title:         content.Title,
		Body:          content.Body,
		Tags:          strings.Join(content.Tags, "\x1f"),
		Note:          content.Note,
		Behavior:      boolToInt(content.Behavior),
		SystemVersion: content.SystemVersion,
		AuthorID:      nullInt(content.AuthorID),
		Via:           content.Via,
		CreatedAt:     now.Unix(),
	})
}

// showDoc põe o texto na página.
func showDoc(ctx context.Context, q *sqlcgen.Queries, id, version int64, content DocContent, reviewerID *int64, now time.Time) error {
	if err := q.PublishDocPage(ctx, sqlcgen.PublishDocPageParams{
		ID:         id,
		Title:      content.Title,
		Body:       content.Body,
		Version:    version,
		ReviewedAt: sql.NullInt64{Int64: now.Unix(), Valid: true},
		ReviewedBy: nullInt(reviewerID),
		UpdatedAt:  now.Unix(),
	}); err != nil {
		return err
	}
	if err := q.DeleteDocTags(ctx, id); err != nil {
		return err
	}
	for _, tag := range content.Tags {
		if err := q.CreateDocTag(ctx, sqlcgen.CreateDocTagParams{PageID: id, Tag: tag}); err != nil {
			return err
		}
	}
	return nil
}

// ProposeDoc guarda um texto à espera de aprovação, no lugar do que estivesse
// esperando.
func (s *Store) ProposeDoc(ctx context.Context, page domain.DocPage, content DocContent, now time.Time) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		q := s.q.WithTx(tx)
		if err := q.DeleteDocProposal(ctx, page.ID); err != nil {
			return err
		}
		return createDocVersion(ctx, q, page.ID, sql.NullInt64{}, page.Version, content, now)
	})
}

// ApproveDoc publica a proposta. A autoria continua de quem escreveu, e a página
// passa a constar como revisada por quem aprovou.
func (s *Store) ApproveDoc(ctx context.Context, page domain.DocPage, proposal domain.DocVersion, approverID int64, now time.Time) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		q := s.q.WithTx(tx)
		version := page.Version + 1
		if err := q.ApproveDocVersion(ctx, sqlcgen.ApproveDocVersionParams{
			ID:         proposal.ID,
			Number:     sql.NullInt64{Int64: version, Valid: true},
			ApprovedBy: nullInt(&approverID),
			CreatedAt:  now.Unix(),
		}); err != nil {
			return err
		}
		return showDoc(ctx, q, page.ID, version, DocContent{
			Title: proposal.Title, Body: proposal.Body, Tags: proposal.Tags,
		}, &approverID, now)
	})
}

func (s *Store) DeleteDocProposal(ctx context.Context, pageID int64) error {
	return translate(s.q.DeleteDocProposal(ctx, pageID))
}

const docVersionSelect = `
	SELECT v.id, v.page_id, COALESCE(v.number, 0), v.base, v.title, v.body, v.tags, v.note, v.behavior, v.system_version,
		v.author_id, COALESCE(a.name, ''), v.via, COALESCE(p.name, ''), v.created_at
	FROM doc_versions v
	LEFT JOIN users a ON a.id = v.author_id
	LEFT JOIN users p ON p.id = v.approved_by`

// scanDocVersion lê as colunas de docVersionSelect e, depois delas, as que a
// consulta acrescentar.
func scanDocVersion(rows *sql.Rows, extra ...any) (domain.DocVersion, error) {
	var version domain.DocVersion
	var authorID sql.NullInt64
	var tags string
	var createdAt int64
	dest := []any{&version.ID, &version.PageID, &version.Number, &version.Base, &version.Title, &version.Body, &tags,
		&version.Note, &version.Behavior, &version.SystemVersion, &authorID, &version.AuthorName, &version.Via, &version.ApprovedBy, &createdAt}
	if err := rows.Scan(append(dest, extra...)...); err != nil {
		return domain.DocVersion{}, err
	}
	if authorID.Valid {
		version.AuthorID = &authorID.Int64
	}
	version.Tags = splitTags(tags)
	version.CreatedAt = toTime(createdAt)
	return version, nil
}

func (s *Store) listDocVersions(ctx context.Context, query string, args ...any) ([]domain.DocVersion, error) {
	versions := []domain.DocVersion{}
	err := s.each(ctx, func(rows *sql.Rows) error {
		version, err := scanDocVersion(rows)
		if err != nil {
			return err
		}
		versions = append(versions, version)
		return nil
	}, query, args...)
	return versions, err
}

// DocChangeRow é uma versão que registrou mudança no sistema, com o texto da
// versão anterior, para ver o que ela mudou.
type DocChangeRow struct {
	Version  domain.DocVersion
	Previous string
}

// ListDocChanges devolve as mudanças no sistema registradas nas páginas do
// projeto que não estão arquivadas, da mais nova para a mais antiga.
func (s *Store) ListDocChanges(ctx context.Context, projectID int64) ([]DocChangeRow, error) {
	changes := []DocChangeRow{}
	err := s.each(ctx, func(rows *sql.Rows) error {
		var row DocChangeRow
		var err error
		if row.Version, err = scanDocVersion(rows, &row.Previous); err != nil {
			return err
		}
		changes = append(changes, row)
		return nil
	}, `
		SELECT v.id, v.page_id, COALESCE(v.number, 0), v.base, v.title, v.body, v.tags, v.note, v.behavior, v.system_version,
			v.author_id, COALESCE(a.name, ''), v.via, COALESCE(p.name, ''), v.created_at, COALESCE(b.body, '')
		FROM doc_versions v
		JOIN doc_pages d ON d.id = v.page_id
		LEFT JOIN doc_versions b ON b.page_id = v.page_id AND b.number = v.number - 1
		LEFT JOIN users a ON a.id = v.author_id
		LEFT JOIN users p ON p.id = v.approved_by
		WHERE d.project_id = ? AND d.archived_at IS NULL AND v.behavior = 1 AND v.number IS NOT NULL
		ORDER BY v.created_at DESC, v.id DESC`, projectID)
	return changes, err
}

// ListDocVersions devolve as versões publicadas, da mais nova para a mais antiga.
func (s *Store) ListDocVersions(ctx context.Context, pageID int64) ([]domain.DocVersion, error) {
	return s.listDocVersions(ctx, docVersionSelect+" WHERE v.page_id = ? AND v.number IS NOT NULL ORDER BY v.number DESC", pageID)
}

// GetDocProposal devolve a proposta que espera aprovação.
func (s *Store) GetDocProposal(ctx context.Context, pageID int64) (domain.DocVersion, error) {
	versions, err := s.listDocVersions(ctx, docVersionSelect+" WHERE v.page_id = ? AND v.number IS NULL", pageID)
	if err != nil {
		return domain.DocVersion{}, err
	}
	if len(versions) == 0 {
		return domain.DocVersion{}, domain.ErrNotFound
	}
	return versions[0], nil
}

// ListDocProposals devolve as propostas do projeto, da mais antiga para a mais
// nova: a ordem em que esperam.
func (s *Store) ListDocProposals(ctx context.Context, projectID int64) ([]domain.DocVersion, error) {
	return s.listDocVersions(ctx, docVersionSelect+`
		JOIN doc_pages d ON d.id = v.page_id
		WHERE d.project_id = ? AND d.archived_at IS NULL AND v.number IS NULL
		ORDER BY v.created_at, v.id`, projectID)
}

// ReviewDoc registra que alguém conferiu o texto e ele continua certo.
func (s *Store) ReviewDoc(ctx context.Context, id, userID int64, now time.Time) error {
	return translate(s.q.ReviewDocPage(ctx, sqlcgen.ReviewDocPageParams{
		ID:         id,
		ReviewedAt: sql.NullInt64{Int64: now.Unix(), Valid: true},
		ReviewedBy: nullInt(&userID),
	}))
}

// MoveDoc leva a página para dentro de outra, no fim da lista.
func (s *Store) MoveDoc(ctx context.Context, projectID, id int64, parentID *int64) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		q := s.q.WithTx(tx)
		position, err := q.NextDocPosition(ctx, sqlcgen.NextDocPositionParams{ProjectID: projectID, ParentID: nullInt(parentID)})
		if err != nil {
			return err
		}
		return q.PlaceDocPage(ctx, sqlcgen.PlaceDocPageParams{ID: id, ParentID: nullInt(parentID), Position: position})
	})
}

// OrderDocs grava a ordem das páginas que estão dentro do mesmo pai.
func (s *Store) OrderDocs(ctx context.Context, parentID *int64, ids []int64) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		q := s.q.WithTx(tx)
		for position, id := range ids {
			if err := q.PlaceDocPage(ctx, sqlcgen.PlaceDocPageParams{ID: id, ParentID: nullInt(parentID), Position: int64(position)}); err != nil {
				return err
			}
		}
		return nil
	})
}

// docTreeCTE lista a página informada e todas as que estão dentro dela.
const docTreeCTE = `WITH RECURSIVE tree(id) AS (
	SELECT ?
	UNION
	SELECT p.id FROM doc_pages p JOIN tree t ON p.parent_id = t.id
)`

// ArchiveDoc arquiva a página com as que estão dentro dela. O que já estava
// arquivado mantém o horário antigo, e por isso não volta em RestoreDoc.
func (s *Store) ArchiveDoc(ctx context.Context, id int64, now time.Time) error {
	_, err := s.db.ExecContext(ctx, docTreeCTE+`
		UPDATE doc_pages SET archived_at = ?
		WHERE id IN (SELECT id FROM tree) AND archived_at IS NULL`, id, now.Unix())
	return translate(err)
}

// RestoreDoc desfaz o ArchiveDoc: volta só o que foi arquivado junto.
func (s *Store) RestoreDoc(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, docTreeCTE+`
		UPDATE doc_pages SET archived_at = NULL
		WHERE id IN (SELECT id FROM tree) AND archived_at = (SELECT archived_at FROM doc_pages WHERE id = ?)`, id, id)
	return translate(err)
}

// DeleteDoc exclui a página, o histórico e as páginas de dentro.
func (s *Store) DeleteDoc(ctx context.Context, id int64) error {
	return translate(s.q.DeleteDocPage(ctx, id))
}

// DocTagUsage conta, para cada tag, os casos de teste e os bugs em aberto.
func (s *Store) DocTagUsage(ctx context.Context, projectID int64, tags []string) ([]domain.DocTagUsage, error) {
	usage := make([]domain.DocTagUsage, 0, len(tags))
	for _, tag := range tags {
		item := domain.DocTagUsage{Tag: tag}
		err := s.db.QueryRowContext(ctx, `
			SELECT
				(SELECT COUNT(*) FROM test_cases c WHERE c.project_id = ?1 AND c.archived_at IS NULL AND EXISTS (
					SELECT 1 FROM case_tags t WHERE t.version_id = `+latestVersion+` AND t.tag = ?2
				)),
				(SELECT COUNT(*) FROM bugs b JOIN bug_tags t ON t.bug_id = b.id
				 WHERE b.project_id = ?1 AND t.tag = ?2 AND b.status IN ('open', 'in_progress'))`,
			projectID, tag).Scan(&item.Cases, &item.OpenBugs)
		if err != nil {
			return nil, translate(err)
		}
		usage = append(usage, item)
	}
	return usage, nil
}
