package service_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/service"
)

func TestImportCaseSheet(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, _ := projectWithSuite(t, svc, root)
	viewer := newViewer(t, svc, root, project.ID)
	_, err := svc.CreateTestAccount(ctx, root, project.ID, service.AccountInput{Name: "Assinante", Login: "a"})
	must(t, err)

	// Como o Excel em português salva: ponto e vírgula, acentos do Windows e
	// quebras de linha dentro da célula.
	content := strings.Join([]string{
		"Su\xedte;T\xedtulo *;Passos;Resultado esperado;Prioridade;M\xf3dulo;Contas de teste;Automatizado;Respons\xe1vel",
		"Produto / Cupom;Cupom vencido;\"1. Abrir o carrinho\r\n2. Aplicar o cupom\r\ndo ano passado\";\"2. Mostra o aviso\";Cr\xedtica;\"cupom, checkout\";assinante;sim;Ana",
		"Produto / Cupom;Cupom v\xe1lido;\"Abrir\r\nAplicar\";Desconto;;;;;",
		"Produto / Cupom;Um passo por linha;Abrir;Abriu;;;;;",
		";;Fechar;Fechou;;;;;",
		";;;;;;;;",
		";Sem su\xedte;Abrir;Abriu;baixa;;;;",
	}, "\r\n")

	if _, err := svc.PreviewCaseSheet(ctx, viewer, project.ID, []byte(content), "Importados"); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("Leitor não importa, veio %v", err)
	}
	sheet, err := svc.PreviewCaseSheet(ctx, root, project.ID, []byte(content), "Importados")
	must(t, err)
	if len(sheet.Problems) > 0 || sheet.NewCases() != 4 {
		t.Fatalf("prévia inesperada: %d casos, problemas %+v", sheet.NewCases(), sheet.Problems)
	}
	if !slices.Equal(sheet.NewSuites, []string{"Produto / Cupom", "Importados"}) || !slices.Equal(sheet.Ignored, []string{"Responsável"}) {
		t.Errorf("suítes novas %v, colunas ignoradas %v", sheet.NewSuites, sheet.Ignored)
	}
	if total, _ := svc.CountCases(ctx, root, project.ID, domain.CaseFilter{}); total != 0 {
		t.Errorf("a prévia gravou %d casos", total)
	}

	created, err := svc.ImportCaseSheet(ctx, root, project.ID, []byte(content), "Importados")
	must(t, err)
	if created != 4 {
		t.Fatalf("esperados 4 casos, criados %d", created)
	}
	_, _, first, err := svc.CaseByKey(ctx, root, "APP", "APP-1")
	must(t, err)
	want := []domain.Step{{Position: 0, Action: "Abrir o carrinho"}, {Position: 1, Action: "Aplicar o cupom\ndo ano passado", Expected: "Mostra o aviso"}}
	if !slices.Equal(first.Steps, want) {
		t.Errorf("passos numerados: %+v", first.Steps)
	}
	if first.Status != domain.StatusDraft || first.Priority != domain.PriorityCritical || !first.Automated || len(first.Accounts) != 1 || !slices.Equal(first.Tags, []string{"checkout", "cupom"}) {
		t.Errorf("caso importado: %+v", first)
	}
	if _, _, second, _ := svc.CaseByKey(ctx, root, "APP", "APP-2"); len(second.Steps) != 2 || second.Steps[1].Expected != "Desconto" {
		t.Errorf("um resultado só vale para o último passo: %+v", second.Steps)
	}
	if _, _, third, _ := svc.CaseByKey(ctx, root, "APP", "APP-3"); len(third.Steps) != 2 || third.Steps[1] != (domain.Step{Position: 1, Action: "Fechar", Expected: "Fechou"}) {
		t.Errorf("passo em linha própria: %+v", third.Steps)
	}

	again, err := svc.ImportCaseSheet(ctx, root, project.ID, []byte(content), "Importados")
	must(t, err)
	if again != 0 {
		t.Errorf("importar de novo duplicou %d casos", again)
	}
}

func TestImportCaseSheetPointsToTheLine(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, _ := projectWithSuite(t, svc, root)

	content := "title,suite,steps,expected,priority,type\n" +
		"Certo,Login,Abrir,Abriu,high,\n" +
		"Duas linhas,Login,\"1. Abrir\n2. Fechar\",Abriu,,\n" +
		"Sem passos,Login,,,urgente,\n" +
		"\"Com quebra\",Login,\"1. Um\n2. Dois\",\"1. A\n2. B\n3. C\",low,Inexistente\n"
	sheet, err := svc.PreviewCaseSheet(ctx, root, project.ID, []byte(content), "Importados")
	must(t, err)
	want := []service.SheetProblem{
		{Line: 4, Field: "priority", Key: "err.sheet_option"},
		{Line: 4, Field: "steps", Key: "err.steps_required"},
		{Line: 5, Field: "expected", Key: "err.sheet_steps"},
		{Line: 5, Field: "type", Key: "err.not_found"},
	}
	if !slices.Equal(sheet.Problems, want) {
		t.Errorf("problemas: %+v", sheet.Problems)
	}
	_, err = svc.ImportCaseSheet(ctx, root, project.ID, []byte(content), "Importados")
	wantField(t, err, "file", "err.sheet_problems")
	if total, _ := svc.CountCases(ctx, root, project.ID, domain.CaseFilter{}); total != 0 {
		t.Errorf("%d casos entraram apesar dos problemas", total)
	}

	for name, test := range map[string]struct{ content, key string }{
		"vazio":      {"", "err.sheet_unreadable"},
		"sem casos":  {"titulo;passos\n", "err.sheet_empty"},
		"sem título": {"nome do cliente;idade\nAna;30\n", "err.sheet_no_title"},
		"imagem":     {"\x89PNG\r\n\x1a\n\x00\x00", "err.sheet_no_title"},
		"grande":     {strings.Repeat("x", service.MaxSheetBytes+1), "err.sheet_too_large"},
		"longo":      {"titulo;passos\n" + strings.Repeat("a;b\nc;d\n", 2501), "err.sheet_too_many"},
	} {
		_, err := svc.PreviewCaseSheet(ctx, root, project.ID, []byte(test.content), "Importados")
		var verr *domain.ValidationError
		if !errors.As(err, &verr) || verr.Fields["file"] != test.key {
			t.Errorf("%s: esperado %s, veio %v", name, test.key, err)
		}
	}
}

// Importar milhares de casos precisa caber em uma requisição.
func TestImportLargeSheet(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, _ := projectWithSuite(t, svc, root)

	var content strings.Builder
	content.WriteString("titulo\tsuite\tpassos\n")
	for i := range 1500 {
		fmt.Fprintf(&content, "Caso %d\tMódulo %d\tAbrir\n", i, i%20)
	}
	created, err := svc.ImportCaseSheet(ctx, root, project.ID, []byte(content.String()), "Importados")
	if err != nil || created != 1500 {
		t.Errorf("criados %d (%v)", created, err)
	}
}
