package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"iter"

	"github.com/valteriversen/batata-tcms/internal/domain"
)

// ListTags lista o registro de tags do projeto, em ordem alfabética.
func (s *Store) ListTags(ctx context.Context, projectID int64) ([]string, error) {
	tags, err := s.q.ListTags(ctx, projectID)
	return tags, translate(err)
}

// ListTagUsage devolve o registro com o uso atual de cada tag. Os casos são
// lidos uma vez só e cruzados com as tags aqui: contar no banco, tag por tag,
// buscava de novo a última versão dos mesmos casos. O CROSS JOIN fixa a ordem
// da tag para o item, que o SQLite nem sempre escolhe.
func (s *Store) ListTagUsage(ctx context.Context, projectID int64) ([]domain.TagUsage, error) {
	usage := []domain.TagUsage{}
	index := map[string]int{}
	err := s.each(ctx, func(rows *sql.Rows) error {
		var item domain.TagUsage
		if err := rows.Scan(&item.Name, &item.Bugs, &item.Docs, &item.InUse); err != nil {
			return err
		}
		item.InUse = item.InUse || item.Bugs > 0
		index[item.Name] = len(usage)
		usage = append(usage, item)
		return nil
	}, `
		SELECT g.name,
			(SELECT COUNT(*) FROM bug_tags t CROSS JOIN bugs b ON b.id = t.bug_id
			 WHERE t.tag = g.name AND b.project_id = g.project_id),
			(SELECT COUNT(*) FROM doc_tags t CROSS JOIN doc_pages d ON d.id = t.page_id
			 WHERE t.tag = g.name AND d.project_id = g.project_id AND d.archived_at IS NULL),
			EXISTS (SELECT 1 FROM doc_tags t CROSS JOIN doc_pages d ON d.id = t.page_id
			 WHERE t.tag = g.name AND d.project_id = g.project_id)
		FROM tags g
		WHERE g.project_id = ?
		ORDER BY g.name`, projectID)
	if err != nil {
		return nil, err
	}

	// A última versão de cada caso, e se ele está arquivado.
	archived := map[int64]bool{}
	err = s.each(ctx, func(rows *sql.Rows) error {
		var versionID int64
		var old bool
		if err := rows.Scan(&versionID, &old); err != nil {
			return err
		}
		archived[versionID] = old
		return nil
	}, `
		SELECT COALESCE(`+latestVersion+`, 0), c.archived_at IS NOT NULL
		FROM test_cases c
		WHERE c.project_id = ?`, projectID)
	if err != nil {
		return nil, err
	}

	err = s.eachTagVersions(ctx, projectID, func(tag string, versionIDs iter.Seq[int64]) {
		i, ok := index[tag]
		if !ok {
			return
		}
		for id := range versionIDs {
			if old, latest := archived[id]; latest {
				usage[i].InUse = true
				if !old {
					usage[i].Cases++
				}
			}
		}
	})
	return usage, err
}

// eachTagVersions percorre as tags do projeto com as versões de caso que usam
// cada uma, inclusive as antigas.
func (s *Store) eachTagVersions(ctx context.Context, projectID int64, visit func(tag string, versionIDs iter.Seq[int64])) error {
	return s.eachList(ctx, visit, `
		SELECT g.name, group_concat(t.version_id)
		FROM tags g
		CROSS JOIN case_tags t ON t.tag = g.name
		WHERE g.project_id = ?
		GROUP BY g.name`, projectID)
}

// taggedCases parte da tag g para chegar aos casos cuja versão mais recente a
// usa. O CROSS JOIN fixa essa ordem: sem ele o SQLite pode percorrer todos os
// casos do projeto.
const taggedCases = `
	FROM case_tags t
	CROSS JOIN case_versions v ON v.id = t.version_id
	CROSS JOIN test_cases c ON c.id = v.case_id
	WHERE t.tag = g.name AND c.project_id = g.project_id AND v.id = ` + latestVersion

// ListTagLinks acha os casos ativos e os bugs em aberto de cada tag da lista. As
// tags vão em JSON porque um projeto grande tem mais regras do que cabem em
// parâmetros.
func (s *Store) ListTagLinks(ctx context.Context, projectID int64, tags []string) (map[string]domain.TagLinks, error) {
	links := map[string]domain.TagLinks{}
	if len(tags) == 0 {
		return links, nil
	}
	names, err := json.Marshal(tags)
	if err != nil {
		return nil, err
	}

	err = s.each(ctx, func(rows *sql.Rows) error {
		var tag string
		var ref domain.CaseRef
		if err := rows.Scan(&tag, &ref.ID, &ref.Seq, &ref.Title); err != nil {
			return err
		}
		link := links[tag]
		link.Cases = append(link.Cases, ref)
		links[tag] = link
		return nil
	}, `
		SELECT g.value, c.id, c.seq, v.title
		FROM json_each(?2) g
		CROSS JOIN case_tags t ON t.tag = g.value
		CROSS JOIN case_versions v ON v.id = t.version_id
		CROSS JOIN test_cases c ON c.id = v.case_id
		WHERE c.project_id = ?1 AND c.archived_at IS NULL AND v.id = `+latestVersion, projectID, string(names))
	if err != nil {
		return nil, err
	}

	err = s.each(ctx, func(rows *sql.Rows) error {
		var tag string
		var bugID int64
		if err := rows.Scan(&tag, &bugID); err != nil {
			return err
		}
		link := links[tag]
		link.Bugs = append(link.Bugs, bugID)
		links[tag] = link
		return nil
	}, `
		SELECT g.value, b.id
		FROM json_each(?2) g
		CROSS JOIN bug_tags t ON t.tag = g.value
		CROSS JOIN bugs b ON b.id = t.bug_id
		WHERE b.project_id = ?1 AND b.status IN ('open', 'in_progress')`, projectID, string(names))
	return links, err
}

// DeleteTag tira do registro uma tag que nada usa. Versões antigas de um caso
// guardam a tag que tinham, porque são histórico.
func (s *Store) DeleteTag(ctx context.Context, projectID int64, name string) error {
	var inUse bool
	err := s.db.QueryRowContext(ctx, `
		SELECT EXISTS (SELECT 1 `+taggedCases+`)
			OR EXISTS (SELECT 1 FROM bug_tags t JOIN bugs b ON b.id = t.bug_id WHERE t.tag = g.name AND b.project_id = g.project_id)
			OR EXISTS (SELECT 1 FROM doc_tags t JOIN doc_pages d ON d.id = t.page_id WHERE t.tag = g.name AND d.project_id = g.project_id)
		FROM tags g
		WHERE g.project_id = ? AND g.name = ?`, projectID, name).Scan(&inUse)
	if err != nil {
		return translate(err)
	}
	if inUse {
		return domain.ErrTagInUse
	}
	_, err = s.db.ExecContext(ctx, `DELETE FROM tags WHERE project_id = ? AND name = ?`, projectID, name)
	return translate(err)
}
