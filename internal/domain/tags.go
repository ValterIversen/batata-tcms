package domain

import "errors"

// ErrTagInUse impede tirar do registro uma tag que ainda marca alguma coisa.
var ErrTagInUse = errors.New("a tag ainda está em uso")

// TagSuggestion é uma tag oferecida enquanto a pessoa digita. Hint explica as
// que não se explicam sozinhas.
type TagSuggestion struct {
	Name string `json:"name"`
	Hint string `json:"hint,omitempty"`
}

// SuggestTags transforma tags em sugestões sem explicação.
func SuggestTags(tags []string) []TagSuggestion {
	suggestions := make([]TagSuggestion, 0, len(tags))
	for _, tag := range tags {
		suggestions = append(suggestions, TagSuggestion{Name: tag})
	}
	return suggestions
}

// TagUsage é uma tag do registro do projeto e onde ela aparece hoje. Cases e
// Docs contam só o que não está arquivado; InUse considera os arquivados
// também, que podem voltar.
type TagUsage struct {
	Name  string
	Cases int
	Bugs  int
	Docs  int
	InUse bool
}
