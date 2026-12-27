package service

import (
	"context"
	"slices"

	"github.com/valteriversen/batata-tcms/internal/docs"
	"github.com/valteriversen/batata-tcms/internal/domain"
)

// pageRules lê as regras do texto publicado das páginas.
func pageRules(pages []domain.DocPage) []domain.PageRules {
	rules := make([]domain.PageRules, 0, len(pages))
	for _, page := range pages {
		if !page.Published() {
			continue
		}
		item := domain.PageRules{Page: page, Rules: docs.Rules(page.Body)}
		item.Page.Body = ""
		rules = append(rules, item)
	}
	return rules
}

// projectRules são as regras de toda a documentação, na ordem das páginas, com a
// tag que liga um caso a cada uma.
func (s *Services) projectRules(ctx context.Context, projectID int64) ([]domain.RuleCoverage, error) {
	pages, err := s.store.ListDocs(ctx, projectID, domain.DocFilter{WithBody: true})
	if err != nil {
		return nil, err
	}
	ordered := make([]domain.DocPage, 0, len(pages))
	for _, node := range domain.FlattenDocs(domain.BuildDocTree(pages)) {
		ordered = append(ordered, node.Page)
	}
	return domain.TagRules(pageRules(ordered)), nil
}

// RuleCoverage diz quais regras da documentação têm caso de teste. Devolve também
// as tags de regra que os casos usam e que não levam a regra nenhuma.
func (s *Services) RuleCoverage(ctx context.Context, actor domain.User, projectID int64) ([]domain.RuleCoverage, []domain.UnknownRule, error) {
	if err := s.requireView(ctx, actor, projectID); err != nil {
		return nil, nil, err
	}
	rules, err := s.projectRules(ctx, projectID)
	if err != nil {
		return nil, nil, err
	}
	registry, err := s.store.ListTags(ctx, projectID)
	if err != nil {
		return nil, nil, err
	}
	links, err := s.store.ListTagLinks(ctx, projectID, slices.DeleteFunc(registry, func(tag string) bool { return !domain.IsRuleTag(tag) }))
	if err != nil {
		return nil, nil, err
	}
	domain.LinkRules(rules, links)
	return rules, domain.UnknownRules(rules, links), nil
}

// DocRules são as regras de uma página com os casos que testam cada uma.
func (s *Services) DocRules(ctx context.Context, actor domain.User, page domain.DocPage) ([]domain.RuleCoverage, error) {
	if err := s.requireView(ctx, actor, page.ProjectID); err != nil {
		return nil, err
	}
	if len(docs.Rules(page.Body)) == 0 {
		return nil, nil
	}
	// As outras páginas entram na conta para achar a tag e os códigos repetidos.
	rules, err := s.projectRules(ctx, page.ProjectID)
	if err != nil {
		return nil, err
	}
	rules = slices.DeleteFunc(rules, func(rule domain.RuleCoverage) bool { return rule.Page.ID != page.ID })

	tags := []string{}
	for _, rule := range rules {
		tags = append(tags, rule.Tags...)
	}
	links, err := s.store.ListTagLinks(ctx, page.ProjectID, tags)
	if err != nil {
		return nil, err
	}
	domain.LinkRules(rules, links)
	return rules, nil
}

// DocsForTags acha o que a documentação diz sobre um caso ou um bug: as páginas
// do módulo dele e as regras que ele cita.
func (s *Services) DocsForTags(ctx context.Context, actor domain.User, projectID int64, tags []string) (domain.RelatedDocs, error) {
	if err := s.requireView(ctx, actor, projectID); err != nil {
		return domain.RelatedDocs{}, err
	}
	var related domain.RelatedDocs
	var err error
	if related.Pages, err = s.store.ListDocsByTags(ctx, projectID, tags); err != nil {
		return related, err
	}
	// Os textos só fazem falta para achar uma regra.
	if len(related.Pages) == 0 || !slices.ContainsFunc(tags, domain.IsRuleTag) {
		return related, nil
	}
	if related.Rules, err = s.projectRules(ctx, projectID); err != nil {
		return related, err
	}
	related.Rules = slices.DeleteFunc(related.Rules, func(rule domain.RuleCoverage) bool {
		return !slices.ContainsFunc(rule.Tags, func(tag string) bool { return slices.Contains(tags, tag) })
	})
	return related, nil
}
