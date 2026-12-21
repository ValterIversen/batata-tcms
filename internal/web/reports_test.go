package web

import (
	"fmt"
	"strings"
	"testing"

	"github.com/valteriversen/batata-tcms/internal/domain"
)

func TestProjectReportFollowsFilters(t *testing.T) {
	svc, root, b := newSite(t)
	project, _ := demo(t, svc, root)
	b.enter(svc, root, project.ID, domain.RoleViewer)
	path := fmt.Sprintf("/projects/%d/reports", project.ID)

	_, page := b.get(path)
	for _, want := range []string{
		`<option value="12m" selected>`, "Registrados", "Corrigidos",
		`href="/projects/1/bugs?tag=login"`, `href="/projects/1/bugs?version=3.2.0"`,
		// Ninguém é responsável por bugs ainda: no lugar da tabela, a dica.
		"Defina o responsável de cada bug",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("o relatório deveria trazer %q", want)
		}
	}

	// O recorte da tela vale também para a planilha.
	_, page = b.get(path + "?period=1m&version=3.2.1&tag=login")
	link := "/reports/export.csv?period=1m&amp;tag=login&amp;version=3.2.1"
	if !strings.Contains(page, link) {
		t.Errorf("o link do CSV deveria levar os filtros: %s", link)
	}
	rows := func(query string) int {
		_, sheet := b.get(path + "/export.csv" + query)
		return strings.Count(strings.TrimSpace(sheet), "\n")
	}
	if got := rows("?version=3.2.0"); got != 1 {
		t.Errorf("execuções da 3.2.0 na planilha: %d", got)
	}
	// A 3.2.1 existe só como versão de correção: ninguém a executou.
	if got := rows("?version=3.2.1"); got != 0 {
		t.Errorf("execuções da 3.2.1 na planilha: %d", got)
	}
	if status, _ := b.get(path + "?period=xyz&version=nada&tag=%3Cb%3E"); status != 200 {
		t.Errorf("filtro inválido devolveu %d", status)
	}
}
