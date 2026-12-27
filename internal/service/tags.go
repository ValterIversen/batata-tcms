package service

import (
	"context"
	"strings"

	"github.com/valteriversen/batata-tcms/internal/domain"
)

// ListTags é o registro de tags do projeto, em ordem alfabética.
func (s *Services) ListTags(ctx context.Context, actor domain.User, projectID int64) ([]string, error) {
	if err := s.requireView(ctx, actor, projectID); err != nil {
		return nil, err
	}
	return s.store.ListTags(ctx, projectID)
}

// ruleHintLength é quanto do texto da regra acompanha a sugestão da tag dela.
const ruleHintLength = 120

// TagSuggestions são as tags oferecidas em casos e bugs: primeiro as do registro
// do projeto, para todos usarem o mesmo nome, e depois as das regras de negócio
// da documentação, que se acham pelo código ou pelo texto.
func (s *Services) TagSuggestions(ctx context.Context, actor domain.User, projectID int64) ([]domain.TagSuggestion, error) {
	registry, err := s.ListTags(ctx, actor, projectID)
	if err != nil {
		return nil, err
	}
	rules, err := s.projectRules(ctx, projectID)
	if err != nil {
		return nil, err
	}

	suggestions := domain.SuggestTags(domain.ModuleTags(registry))
	for _, rule := range rules {
		if tag := rule.Tag(); tag != "" {
			suggestions = append(suggestions, domain.TagSuggestion{Name: tag, Hint: shorten(rule.Statement(), ruleHintLength)})
		}
	}
	return suggestions, nil
}

// shorten corta um texto longo e marca o corte com reticências.
func shorten(text string, limit int) string {
	if runes := []rune(text); len(runes) > limit {
		return strings.TrimSpace(string(runes[:limit])) + "…"
	}
	return text
}

// TagUsage lista o registro de tags do projeto com o uso de cada uma.
func (s *Services) TagUsage(ctx context.Context, actor domain.User, projectID int64) ([]domain.TagUsage, error) {
	if err := s.requireView(ctx, actor, projectID); err != nil {
		return nil, err
	}
	return s.store.ListTagUsage(ctx, projectID)
}

// DeleteTag tira do registro uma tag que nada usa mais, como a que nasceu de um
// erro de digitação.
func (s *Services) DeleteTag(ctx context.Context, actor domain.User, projectID int64, name string) error {
	if err := s.require(ctx, actor, projectID, domain.ManageCases); err != nil {
		return err
	}
	return s.store.DeleteTag(ctx, projectID, name)
}
