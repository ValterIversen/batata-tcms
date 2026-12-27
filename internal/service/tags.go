package service

import (
	"context"

	"github.com/valteriversen/batata-tcms/internal/domain"
)

// TagSuggestions são as tags oferecidas nos campos de tag: o registro do
// projeto, para casos, bugs e páginas usarem o mesmo nome.
func (s *Services) TagSuggestions(ctx context.Context, actor domain.User, projectID int64) ([]domain.TagSuggestion, error) {
	if err := s.requireView(ctx, actor, projectID); err != nil {
		return nil, err
	}
	tags, err := s.store.ListTags(ctx, projectID)
	if err != nil {
		return nil, err
	}
	suggestions := make([]domain.TagSuggestion, 0, len(tags))
	for _, tag := range tags {
		suggestions = append(suggestions, domain.TagSuggestion{Name: tag})
	}
	return suggestions, nil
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
	if err := s.requireEdit(ctx, actor, projectID); err != nil {
		return err
	}
	return s.store.DeleteTag(ctx, projectID, name)
}
