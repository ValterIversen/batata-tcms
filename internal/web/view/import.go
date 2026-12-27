package view

import "strings"

func importURL(projectID int64) string { return projectURL(projectID, "cases", "import") }

// sheetFieldLabel é o nome da coluna da planilha, como no modelo.
func sheetFieldLabel(p Page, field string) string {
	return p.T.T("sheet." + field)
}

// SheetColumns são as colunas do modelo de planilha, na ordem.
var SheetColumns = []string{
	"suite", "title", "description", "preconditions", "test_data", "accounts",
	"priority", "type", "automated", "tags", "steps", "expected",
}

// leftOutNames diz por extenso o que o arquivo do TestLink tem e não vem.
func leftOutNames(p Page, kinds []string) string {
	names := make([]string, 0, len(kinds))
	for _, kind := range kinds {
		names = append(names, p.T.T("import.out_"+kind))
	}
	return strings.Join(names, ", ")
}

func joinLimited(values []string, limit int) string {
	if len(values) > limit {
		values = append(append([]string{}, values[:limit]...), "…")
	}
	return strings.Join(values, ", ")
}
