package web

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"testing"

	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/service"
)

// Toda tag salva entra no registro, vira sugestão em qualquer formulário do
// projeto e só sai dele quando nada mais a usa.
func TestTagRegistry(t *testing.T) {
	ctx := context.Background()
	svc, root, b := newSite(t)
	project, _ := demo(t, svc, root)
	other, err := svc.CreateProject(ctx, root, "OUT", "Outro", "")
	if err != nil {
		t.Fatal(err)
	}
	b.login(root.Email, testPassword)
	p := fmt.Sprintf("/projects/%d", project.ID)

	// "fumaça" veio do caso e "login", do bug: as duas valem em todo lugar.
	for _, path := range []string{p + "/cases/new", p + "/bugs/new", p + "/docs/new"} {
		_, body := b.get(path)
		contains(t, path, body, `{&#34;name&#34;:&#34;fumaça&#34;}`, `{&#34;name&#34;:&#34;login&#34;}`)
	}
	if _, body := b.get(fmt.Sprintf("/projects/%d/bugs/new", other.ID)); strings.Contains(body, "fumaça") {
		t.Error("a sugestão de um projeto apareceu no outro")
	}

	bug, err := svc.CreateBug(ctx, root, project.ID, service.BugInput{
		Title: "Total errado", Severity: domain.SeverityLow, Status: domain.BugOpen, Tags: "cupon",
	})
	if err != nil {
		t.Fatal(err)
	}
	remove := func(name string) string {
		_, body := b.submit(p+"/tags", p+"/tags/delete", url.Values{"name": {name}})
		return body
	}
	contains(t, "tag em uso", remove("cupon"), "Esta tag ainda está em uso", ">cupon<")

	// Corrigido o erro de digitação, a tag errada pode sair.
	if _, err := svc.UpdateBug(ctx, root, bug.ID, service.BugInput{
		Title: "Total errado", Severity: domain.SeverityLow, Status: domain.BugOpen, Tags: "cupom",
	}); err != nil {
		t.Fatal(err)
	}
	body := remove("cupon")
	contains(t, "tag sem uso", body, "Tag removida do registro", ">cupom<")
	if strings.Contains(body, "cupon<") {
		t.Error("a tag removida continua no registro")
	}
}

// Quem só lê vê o registro, mas não mexe nele.
func TestViewerCannotRemoveTags(t *testing.T) {
	svc, root, b := newSite(t)
	project, _ := demo(t, svc, root)
	b.enter(svc, root, project.ID, domain.RoleViewer)
	p := fmt.Sprintf("/projects/%d/tags", project.ID)

	if status, body := b.get(p); status != 200 || strings.Contains(body, "/tags/delete") {
		t.Errorf("registro para o leitor: status %d", status)
	}
	if status, _ := b.submit(p, p+"/delete", url.Values{"name": {"login"}}); status != 403 {
		t.Errorf("remover como leitor: esperado 403, obtido %d", status)
	}
}
