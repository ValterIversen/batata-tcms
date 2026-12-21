package view

import (
	"net/url"
	"slices"
	"strconv"

	"github.com/valteriversen/batata-tcms/internal/domain"
)

// Pager é a paginação de uma lista, preservando os filtros da URL.
type Pager struct {
	Page  int
	Size  int
	Total int
	Path  string
	Query url.Values
}

func (p Pager) Pages() int { return (p.Total + p.Size - 1) / max(p.Size, 1) }
func (p Pager) First() int { return (p.Page-1)*p.Size + 1 }
func (p Pager) Last() int  { return min(p.Page*p.Size, p.Total) }

// URL monta o endereço de uma página mantendo os demais parâmetros.
func (p Pager) URL(page int) string {
	query := url.Values{}
	for key, values := range p.Query {
		query[key] = values
	}
	query.Set("page", strconv.Itoa(page))
	return p.Path + "?" + query.Encode()
}

// suiteURL abre uma suíte mantendo à vista os arquivados, se estiverem.
func suiteURL(data CasesData, suiteID int64) string {
	target := casesURL(data.Project.ID, suiteID)
	if !data.Filter.IncludeArchived {
		return target
	}
	if suiteID == 0 {
		return target + "?archived=1"
	}
	return target + "&archived=1"
}

// withCurrent garante que o responsável atual apareça entre as opções, mesmo
// que tenha saído do projeto: sem isso, salvar o formulário o removeria.
func withCurrent(people []domain.Assignee, id *int64, name string) []domain.Assignee {
	if id == nil || slices.ContainsFunc(people, func(p domain.Assignee) bool { return p.ID == *id }) {
		return people
	}
	return append(slices.Clone(people), domain.Assignee{ID: *id, Name: name})
}

func bugPeople(data BugFormData) []domain.Assignee {
	if data.Bug == nil {
		return data.People
	}
	return withCurrent(data.People, data.Bug.AssigneeID, data.Bug.AssigneeName)
}
