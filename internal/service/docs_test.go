package service_test

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/files"
	"github.com/valteriversen/batata-tcms/internal/service"
)

func docInput(title, body string) service.DocInput {
	return service.DocInput{Title: title, Body: body, Tags: "cupom, checkout"}
}

// docPaths lista os caminhos da árvore, na ordem da tela.
func docPaths(t *testing.T, svc *service.Services, actor domain.User, projectID int64, archived bool) []string {
	t.Helper()
	pages, err := svc.ListDocs(context.Background(), actor, projectID, domain.DocFilter{Archived: archived})
	must(t, err)
	paths := domain.DocPaths(pages)
	out := []string{}
	for _, node := range domain.FlattenDocs(domain.BuildDocTree(pages)) {
		out = append(out, paths[node.Page.ID])
	}
	return out
}

func TestDocIsVersionedAndLocked(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, _ := projectWithSuite(t, svc, root)
	// O desenvolvedor entra como Leitor e também escreve.
	viewer := newViewer(t, svc, root, project.ID)
	outsider := newMember(t, svc, root, "Fora", "fora@batata.test")

	if _, err := svc.CreateDoc(ctx, outsider, project.ID, docInput("Cupom", "x")); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("quem está fora do projeto não escreve, veio %v", err)
	}
	_, err := svc.CreateDoc(ctx, root, project.ID, service.DocInput{Title: " ", Body: strings.Repeat("á", domain.MaxDocBody+1)})
	wantField(t, err, "title", "err.required")
	wantField(t, err, "body", "err.doc_too_long")

	id, err := svc.CreateDoc(ctx, viewer, project.ID, docInput("Cupom", "# Cupom\r\n\r\nRN-01 Até 30%\r\n"))
	must(t, err)
	page, err := svc.GetDoc(ctx, root, project.ID, id)
	must(t, err)
	if page.Version != 1 || page.Body != "RN-01 Até 30%" || page.AuthorName != "Dev Leitor" || !slices.Equal(page.Tags, []string{"checkout", "cupom"}) {
		t.Errorf("página publicada: %+v", page)
	}
	_, err = svc.CreateDoc(ctx, root, project.ID, docInput("cupôm", "outra"))
	wantField(t, err, "title", "err.doc_title_taken")

	in := docInput("Cupom", "RN-01 Até 40%")
	in.Base, in.Note = 1, "Novo teto"
	must(t, svc.UpdateDoc(ctx, root, project.ID, id, in))
	// Quem abriu a versão 1 e salva depois é avisado, em vez de apagar a 2.
	in.Body = "RN-01 Até 50%"
	wantField(t, svc.UpdateDoc(ctx, viewer, project.ID, id, in), "base", "err.doc_changed")
	// Salvar sem mudar nada não cria versão.
	in.Body, in.Base = "RN-01 Até 40%", 2
	must(t, svc.UpdateDoc(ctx, viewer, project.ID, id, in))

	must(t, svc.RestoreDocVersion(ctx, root, project.ID, id, 1, "Versão 1 de volta"))
	page, history, err := svc.DocHistory(ctx, viewer, project.ID, id)
	must(t, err)
	if page.Body != "RN-01 Até 30%" || len(history) != 3 || history[0].Note != "Versão 1 de volta" || history[1].Note != "Novo teto" {
		t.Errorf("histórico: %+v", history)
	}
	if err := svc.RestoreDocVersion(ctx, root, project.ID, id, 9, ""); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("versão inexistente: %v", err)
	}

	// Página de outro projeto não abre por este.
	other, err := svc.CreateProject(ctx, root, "WEB", "Site", "")
	must(t, err)
	if _, err := svc.GetDoc(ctx, root, other.ID, id); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("página de outro projeto: %v", err)
	}
}

func TestDocTreeMovesOrdersAndArchives(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, _ := projectWithSuite(t, svc, root)
	viewer := newViewer(t, svc, root, project.ID)

	create := func(title string, parent *int64) int64 {
		in := docInput(title, "Texto de "+title)
		in.ParentID = parent
		id, err := svc.CreateDoc(ctx, root, project.ID, in)
		must(t, err)
		return id
	}
	want := func(paths ...string) {
		t.Helper()
		if got := docPaths(t, svc, root, project.ID, false); !slices.Equal(got, paths) {
			t.Errorf("árvore = %q, esperado %q", got, paths)
		}
	}

	checkout := create("Checkout", nil)
	coupon := create("Cupom", &checkout)
	freight := create("Frete", &checkout)
	expired := create("Vencido", &coupon)
	login := create("Login", nil)
	want("Checkout", "Checkout / Cupom", "Checkout / Cupom / Vencido", "Checkout / Frete", "Login")

	wantField(t, svc.MoveDoc(ctx, root, project.ID, checkout, &expired), "parent_id", "err.doc_cycle")
	missing := int64(999)
	wantField(t, svc.MoveDoc(ctx, root, project.ID, login, &missing), "parent_id", "err.not_found")

	must(t, svc.ShiftDoc(ctx, viewer, project.ID, login, false))
	must(t, svc.ShiftDoc(ctx, viewer, project.ID, login, false)) // já é a primeira
	must(t, svc.ShiftDoc(ctx, viewer, project.ID, coupon, true))
	must(t, svc.MoveDoc(ctx, viewer, project.ID, expired, nil))
	want("Login", "Checkout", "Checkout / Frete", "Checkout / Cupom", "Vencido")

	// Quem só acompanha, sem escrever na documentação, não arrasta nem arquiva.
	watcher := newMember(t, svc, root, "Só acompanha", "acompanha@batata.test")
	readOnly, err := svc.SaveProfile(ctx, root, 0, "Só acompanha", nil)
	must(t, err)
	must(t, svc.SetProjectMember(ctx, root, project.ID, watcher.ID, readOnly.ID))
	for action, err := range map[string]error{
		"arquivar": svc.SetDocArchived(ctx, watcher, project.ID, checkout, true),
		"mover":    svc.MoveDoc(ctx, watcher, project.ID, login, &checkout),
	} {
		if !errors.Is(err, domain.ErrForbidden) {
			t.Errorf("%s sem permissão, veio %v", action, err)
		}
	}

	// Arquivar leva as de dentro; a que já estava arquivada não volta junto.
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	svc.WithClock(func() time.Time { return now })
	must(t, svc.SetDocArchived(ctx, root, project.ID, freight, true))
	now = now.Add(time.Minute)
	must(t, svc.SetDocArchived(ctx, root, project.ID, checkout, true))
	want("Login", "Vencido")
	wantField(t, svc.SetDocArchived(ctx, root, project.ID, coupon, false), "doc", "err.doc_parent_archived")
	wantField(t, svc.UpdateDoc(ctx, root, project.ID, coupon, docInput("Cupom", "x")), "doc", "err.doc_archived")

	// Enquanto isso, alguém criou outra com o mesmo nome.
	replacement := create("checkout", nil)
	wantField(t, svc.SetDocArchived(ctx, root, project.ID, checkout, false), "title", "err.doc_title_taken")
	must(t, svc.SetDocArchived(ctx, root, project.ID, replacement, true))
	must(t, svc.SetDocArchived(ctx, root, project.ID, checkout, false))
	want("Login", "Checkout", "Checkout / Cupom", "Vencido")

	wantField(t, svc.DeleteDoc(ctx, root, project.ID, login), "doc", "err.archive_first")
	must(t, svc.SetDocArchived(ctx, root, project.ID, checkout, true))
	if err := svc.DeleteDoc(ctx, viewer, project.ID, checkout); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("excluir de vez é de quem gerencia o projeto, veio %v", err)
	}
	must(t, svc.DeleteDoc(ctx, root, project.ID, checkout))
	if got := docPaths(t, svc, root, project.ID, true); !slices.Equal(got, []string{"checkout"}) {
		t.Errorf("arquivadas depois de excluir = %q", got)
	}
}

func TestDocProposalNeedsAPerson(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, _ := projectWithSuite(t, svc, root)
	viewer := newViewer(t, svc, root, project.ID)
	agent := viewer
	agent.Via = "Agente"

	_, err := svc.ProposeDocs(ctx, agent, project.ID, []service.DocDraft{{Path: "Login", Body: "certo"}, {Path: " / ", Body: " "}})
	wantField(t, err, "docs[1].path", "err.required")
	wantField(t, err, "docs[1].body", "err.required")
	if got := docPaths(t, svc, root, project.ID, false); len(got) != 0 {
		t.Errorf("páginas criadas apesar do erro: %q", got)
	}

	tags := []string{"Cupom"}
	results, err := svc.ProposeDocs(ctx, agent, project.ID, []service.DocDraft{
		{Path: "Loja/Checkout / Cupom", Body: "RN-01 Até 30%", Tags: &tags, Note: "Li a tela"},
	})
	must(t, err)
	coupon := results[0].Page
	if results[0].Path != "Loja / Checkout / Cupom" || results[0].Unchanged || coupon.Title != "Cupom" {
		t.Errorf("resultado: %+v", results[0])
	}
	// Antes da aprovação, nada disso vale como documentação.
	for name, count := range map[string]func() int{
		"busca": func() int { found, _ := svc.SearchDocs(ctx, root, project.ID, "30%", ""); return len(found) },
		"tags": func() int {
			found, _ := svc.DocsForTags(ctx, root, project.ID, []string{"cupom"})
			return len(found.Pages)
		},
		"histórico": func() int { _, versions, _ := svc.DocHistory(ctx, root, project.ID, coupon.ID); return len(versions) },
	} {
		if n := count(); n != 0 {
			t.Errorf("%s já mostra a proposta", name)
		}
	}

	// Mandar de novo troca a proposta, e a aprovação da antiga é recusada.
	_, first, err := svc.DocProposal(ctx, root, project.ID, coupon.ID)
	must(t, err)
	_, err = svc.ProposeDocs(ctx, agent, project.ID, []service.DocDraft{{Path: "loja / checkout / CUPOM", Body: "RN-01 Até 40%", Tags: &tags}})
	must(t, err)
	wantField(t, svc.ApproveDoc(ctx, root, project.ID, coupon.ID, first.ID), "proposal", "err.doc_proposal_changed")
	// A de outra pessoa não é atropelada.
	other := root
	other.Via = "Pipeline"
	_, err = svc.ProposeDocs(ctx, other, project.ID, []service.DocDraft{{Path: "Loja / Checkout / Cupom", Body: "Outro texto"}})
	wantField(t, err, "path", "err.doc_pending")

	waiting, err := svc.DocProposals(ctx, root, project.ID)
	must(t, err)
	if len(waiting) != 1 || waiting[0].Body != "RN-01 Até 40%" || waiting[0].Via != "Agente" {
		t.Fatalf("fila de aprovação: %+v", waiting)
	}
	must(t, svc.ApproveDoc(ctx, root, project.ID, coupon.ID, waiting[0].ID))
	page, versions, err := svc.DocHistory(ctx, root, project.ID, coupon.ID)
	must(t, err)
	if page.Version != 1 || page.Pending || page.AuthorName != viewer.Name || page.Via != "Agente" || page.ReviewedBy != root.Name || versions[0].ApprovedBy != root.Name {
		t.Errorf("página aprovada: %+v %+v", page, versions)
	}
	// As pastas do caminho foram publicadas junto.
	pages, err := svc.ListDocs(ctx, root, project.ID, domain.DocFilter{})
	must(t, err)
	for _, page := range pages {
		if !page.Published() {
			t.Errorf("%s ficou sem publicar", page.Title)
		}
	}

	// Texto igual ao publicado não vira proposta, com ou sem as tags.
	results, err = svc.ProposeDocs(ctx, agent, project.ID, []service.DocDraft{{Path: "Loja / Checkout / Cupom", Body: "# Cupom\n\nRN-01 Até 40%\n"}})
	must(t, err)
	if !results[0].Unchanged {
		t.Error("o texto igual virou proposta")
	}
}

func TestDocProposalCanBeEditedOrDiscarded(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, _ := projectWithSuite(t, svc, root)
	agent := root
	agent.Via = "Agente"

	propose := func(path, body string) (domain.DocPage, domain.DocVersion) {
		t.Helper()
		results, err := svc.ProposeDocs(ctx, agent, project.ID, []service.DocDraft{{Path: path, Body: body}})
		must(t, err)
		page, proposal, err := svc.DocProposal(ctx, root, project.ID, results[0].Page.ID)
		must(t, err)
		return page, proposal
	}

	// Descartar leva embora as páginas que só existiam pela proposta.
	page, proposal := propose("Loja / Checkout / Cupom", "Errado")
	must(t, svc.DiscardDoc(ctx, root, project.ID, page.ID, proposal.ID))
	if got := docPaths(t, svc, root, project.ID, false); len(got) != 0 {
		t.Errorf("sobraram páginas vazias: %q", got)
	}

	// A pessoa corrige antes de publicar: vale o texto dela.
	page, proposal = propose("Loja / Cupom", "Quase certo")
	in := service.DocInput{ParentID: page.ParentID, Title: "Cupom", Body: "Certo", ProposalID: proposal.ID}
	must(t, svc.UpdateDoc(ctx, root, project.ID, page.ID, in))
	page, versions, err := svc.DocHistory(ctx, root, project.ID, page.ID)
	must(t, err)
	if page.Body != "Certo" || page.Via != "" || page.Pending || len(versions) != 1 {
		t.Errorf("depois de editar: %+v", page)
	}

	// Descartar uma proposta sobre uma página que já existe deixa a página.
	page, proposal = propose("Loja / Cupom", "Outra coisa")
	must(t, svc.DiscardDoc(ctx, root, project.ID, page.ID, proposal.ID))
	if got := docPaths(t, svc, root, project.ID, false); !slices.Equal(got, []string{"Loja", "Loja / Cupom"}) {
		t.Errorf("árvore = %q", got)
	}
	in.ProposalID = proposal.ID
	wantField(t, svc.UpdateDoc(ctx, root, project.ID, page.ID, in), "proposal", "err.doc_proposal_changed")
}

func TestDocSearchUsageAndReview(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	now := time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC)
	svc.WithClock(func() time.Time { return now })
	project, suite := projectWithSuite(t, svc, root)

	body := strings.Repeat("Introdução comprida. ", 20) + "O **crédito** da negociação expira em 7 dias, veja o [prazo](/projects/1/docs/9). " + strings.Repeat("Fim comprido. ", 20)
	coupon, err := svc.CreateDoc(ctx, root, project.ID, docInput("Cupom", body))
	must(t, err)
	_, err = svc.CreateDoc(ctx, root, project.ID, service.DocInput{Title: "Negociação", Body: "Regras de crédito"})
	must(t, err)

	matches, err := svc.SearchDocs(ctx, root, project.ID, "negociacao CREDITO", "")
	must(t, err)
	if len(matches) != 2 || matches[1].Page.Title != "Cupom" {
		t.Fatalf("busca: %+v", matches)
	}
	if text := matches[1].Snippet; !strings.Contains(text, "O crédito da negociação expira em 7 dias, veja o prazo.") || !strings.HasPrefix(text, "…comprida. ") || !strings.HasSuffix(text, "…") {
		t.Errorf("trecho: %q", text)
	}
	if matches, _ = svc.SearchDocs(ctx, root, project.ID, "", "cupom"); len(matches) != 1 {
		t.Errorf("filtro por tag: %d", len(matches))
	}
	if matches, _ = svc.SearchDocs(ctx, root, project.ID, "inexistente", ""); len(matches) != 0 {
		t.Errorf("busca sem resultado: %d", len(matches))
	}

	_, _, err = svc.CreateCase(ctx, root, project.ID, suite.ID, caseInput("Aplicar cupom"))
	must(t, err)
	bug := bugInput("Cupom vencido")
	bug.Tags = "cupom"
	_, err = svc.CreateBug(ctx, root, project.ID, bug)
	must(t, err)
	usage, err := svc.DocTagUsage(ctx, root, project.ID, []string{"checkout", "cupom"})
	must(t, err)
	if want := []domain.DocTagUsage{{Tag: "checkout"}, {Tag: "cupom", Cases: 1, OpenBugs: 1}}; !slices.Equal(usage, want) {
		t.Errorf("uso das tags: %+v", usage)
	}

	now = now.Add(domain.DocReviewAfter + time.Hour)
	page, _ := svc.GetDoc(ctx, root, project.ID, coupon)
	if !page.Stale(now) {
		t.Error("a página deveria pedir revisão")
	}
	must(t, svc.ReviewDoc(ctx, root, project.ID, coupon))
	if page, _ = svc.GetDoc(ctx, root, project.ID, coupon); page.Stale(now) || page.Version != 1 {
		t.Errorf("revisar não muda o texto: %+v", page)
	}
}

func TestDocExportTakesImagesAndProjectDeletionCleansThem(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	storage, err := files.New(t.TempDir())
	must(t, err)
	svc.WithFiles(storage)
	project, _ := projectWithSuite(t, svc, root)
	outsider := newMember(t, svc, root, "Fora", "fora@batata.test")

	if _, err := svc.AttachToDocs(ctx, outsider, project.ID, strings.NewReader("x"), "tela.png", ""); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("quem está fora não envia imagem, veio %v", err)
	}
	image, err := svc.AttachToDocs(ctx, root, project.ID, strings.NewReader("imagem"), "tela.png", "")
	must(t, err)
	if _, _, err := svc.OpenAttachment(ctx, outsider, image.ID); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("a imagem é do projeto, veio %v", err)
	}
	_, err = svc.CreateDoc(ctx, root, project.ID, docInput("Cupom", "![Tela](/attachments/1)"))
	must(t, err)
	_, err = svc.ProposeDocs(ctx, root, project.ID, []service.DocDraft{{Path: "Rascunho", Body: "x"}})
	must(t, err)

	export, err := svc.DocExport(ctx, root, project.ID, "Documentação")
	must(t, err)
	var out bytes.Buffer
	must(t, export.Write(&out))
	archive, err := zip.NewReader(bytes.NewReader(out.Bytes()), int64(out.Len()))
	must(t, err)
	names := []string{}
	for _, file := range archive.File {
		names = append(names, file.Name)
	}
	if !slices.Equal(names, []string{"cupom.md", "anexos/1-tela.png", "README.md"}) {
		t.Errorf("arquivos = %q", names)
	}

	must(t, svc.SetProjectArchived(ctx, root, project.ID, true))
	must(t, svc.DeleteProject(ctx, root, project.ID))
	if _, _, err := svc.OpenAttachment(ctx, root, image.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("a imagem deveria sair com o projeto, veio %v", err)
	}
}

// A documentação separa a mudança no sistema da correção de texto, e a linha do
// tempo junta as mudanças do projeto com as regras que cada uma alterou.
func TestDocChangesTimeline(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	now := time.Date(2026, 3, 1, 10, 0, 0, 0, time.Local)
	svc = svc.WithClock(func() time.Time { return now })
	project, _ := projectWithSuite(t, svc, root)
	agent := newViewer(t, svc, root, project.ID)
	agent.Via = "Agente"

	coupon, err := svc.CreateDoc(ctx, root, project.ID, service.DocInput{
		Title: "Cupom", Tags: "cupom", Body: "- **RN-01** Até 30%.\n- **RN-02** Um cupom por cliente.",
	})
	must(t, err)

	// Correção de texto: a versão do sistema não tem sentido sem mudança.
	now = now.Add(24 * time.Hour)
	must(t, svc.UpdateDoc(ctx, root, project.ID, coupon, service.DocInput{
		Title: "Cupom", Tags: "cupom", Base: 1, SystemVersion: "3.1.0",
		Body: "- **RN-01** Até 30% do total.\n- **RN-02** Um cupom por cliente.",
	}))
	in := service.DocInput{
		Title: "Cupom", Tags: "cupom", Base: 2, Behavior: true, SystemVersion: strings.Repeat("9", domain.MaxSystemVersion+1),
		Body: "- **RN-01** Até 30% do total.\n- **RN-02** Um cupom por pedido.",
	}
	err = svc.UpdateDoc(ctx, root, project.ID, coupon, in)
	wantField(t, err, "note", "err.doc_change_note")
	wantField(t, err, "system_version", "err.doc_system_version_long")

	now = now.Add(24 * time.Hour)
	changedAt := now
	in.Note, in.SystemVersion = "O cupom passou a valer por pedido", " 3.2.0 "
	must(t, svc.UpdateDoc(ctx, root, project.ID, coupon, in))

	page, versions, err := svc.DocHistory(ctx, root, project.ID, coupon)
	must(t, err)
	if versions[1].Behavior || versions[1].SystemVersion != "" || !versions[0].Behavior || versions[0].SystemVersion != "3.2.0" {
		t.Errorf("versões: %+v", versions)
	}
	if page.LastChange.Number != 3 || page.LastChange.SystemVersion != "3.2.0" || !page.LastChange.At.Equal(changedAt) {
		t.Errorf("última mudança: %+v", page.LastChange)
	}
	// O caso escrito antes da mudança pode ter ficado para trás; o de depois, não.
	if !page.LastChange.After(changedAt.Add(-time.Hour)) || page.LastChange.After(changedAt.Add(time.Hour)) || page.LastChange.After(time.Time{}) {
		t.Error("a comparação com a edição do caso falhou")
	}
	linked, err := svc.DocsForTags(ctx, root, project.ID, []string{"cupom"})
	must(t, err)
	if len(linked.Pages) != 1 || linked.Pages[0].LastChange.Number != 3 {
		t.Errorf("página ligada ao caso: %+v", linked)
	}

	// Quem esqueceu de marcar publica o mesmo texto de novo, agora como mudança.
	shipping, err := svc.CreateDoc(ctx, root, project.ID, service.DocInput{Title: "Frete", Tags: "frete", Body: "RN-01 Grátis acima de 200."})
	must(t, err)
	now = now.Add(24 * time.Hour)
	must(t, svc.UpdateDoc(ctx, root, project.ID, shipping, service.DocInput{
		Title: "Frete", Tags: "frete", Base: 1, Behavior: true, Note: "Frete grátis chegou na 3.3.0", SystemVersion: "3.3.0",
		Body: "RN-01 Grátis acima de 200.",
	}))
	// Página arquivada sai da linha do tempo.
	old, err := svc.CreateDoc(ctx, root, project.ID, service.DocInput{Title: "Antigo", Behavior: true, Note: "Módulo novo", Body: "RN-01 x"})
	must(t, err)
	must(t, svc.SetDocArchived(ctx, root, project.ID, old, true))

	// A proposta da IA também pode registrar uma mudança, e ela vale ao aprovar.
	_, err = svc.ProposeDocs(ctx, agent, project.ID, []service.DocDraft{{Path: "Frete", Body: "RN-01 Grátis acima de 150.", Behavior: true}})
	wantField(t, err, "note", "err.doc_change_note")
	now = now.Add(24 * time.Hour)
	_, err = svc.ProposeDocs(ctx, agent, project.ID, []service.DocDraft{{
		Path: "Frete", Body: "RN-01 Grátis acima de 150.", Behavior: true, SystemVersion: "3.4.0", Note: "Limite do frete grátis caiu",
	}})
	must(t, err)
	_, proposal, err := svc.DocProposal(ctx, root, project.ID, shipping)
	must(t, err)
	if !proposal.Behavior || proposal.SystemVersion != "3.4.0" {
		t.Errorf("proposta: %+v", proposal)
	}
	must(t, svc.ApproveDoc(ctx, root, project.ID, shipping, proposal.ID))

	changes, err := svc.DocChanges(ctx, root, project.ID, domain.DocChangeFilter{})
	must(t, err)
	got := []string{}
	for _, change := range changes {
		rules := []string{}
		for _, rule := range change.Rules {
			rules = append(rules, rule.Code+" "+string(rule.Kind))
		}
		got = append(got, change.Version.SystemVersion+": "+change.Version.Note+" ["+strings.Join(rules, ", ")+"]")
	}
	want := []string{
		"3.4.0: Limite do frete grátis caiu [RN-01 changed]",
		"3.3.0: Frete grátis chegou na 3.3.0 []",
		"3.2.0: O cupom passou a valer por pedido [RN-02 changed]",
	}
	if !slices.Equal(got, want) {
		t.Errorf("linha do tempo:\n%s", strings.Join(got, "\n"))
	}

	for name, filter := range map[string]domain.DocChangeFilter{
		"3.2.0": {SystemVersion: "3.2.0"},
		"cupom": {Tag: "cupom"},
		"março": {From: changedAt, To: changedAt},
	} {
		found, err := svc.DocChanges(ctx, root, project.ID, filter)
		must(t, err)
		if len(found) != 1 || found[0].Version.PageID != coupon {
			t.Errorf("filtro %s: %+v", name, found)
		}
	}

	suggested, err := svc.ListVersions(ctx, root, project.ID)
	must(t, err)
	if !slices.Contains(suggested, "3.2.0") || slices.Contains(suggested, "3.1.0") {
		t.Errorf("versões sugeridas: %v", suggested)
	}
}
