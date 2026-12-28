package service_test

import (
	"context"
	"testing"

	"github.com/valteriversen/batata-tcms/internal/domain"
)

// Excluir a suíte leva os casos dela em cascata, e com eles os resultados já
// registrados. Um caso arquivado continua contando como conteúdo.
func TestDeleteSuiteKeepsArchivedCases(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, suite := projectWithSuite(t, svc, root)
	testCase, _ := readyCase(t, svc, root, project.ID, suite.ID, "Login")

	if err := svc.SetCaseArchived(ctx, root, testCase.ID, true); err != nil {
		t.Fatalf("SetCaseArchived: %v", err)
	}
	if err := svc.DeleteSuite(ctx, root, suite.ID); err == nil {
		t.Error("excluir uma suíte com casos arquivados deveria ser recusado")
	}
	if _, err := svc.Store().GetTestCase(ctx, testCase.ID); err != nil {
		t.Errorf("o caso arquivado sumiu: %v", err)
	}
}

func TestSearchAcceptsCaseKey(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, suite := projectWithSuite(t, svc, root)
	testCase, _ := readyCase(t, svc, root, project.ID, suite.ID, "Login")

	for _, query := range []string{"1", "#1", project.Key + "-1", "app-1"} {
		cases, err := svc.ListCases(ctx, root, project.ID, domain.CaseFilter{Query: query})
		if err != nil {
			t.Fatalf("ListCases(%q): %v", query, err)
		}
		if len(cases) != 1 || cases[0].Case.ID != testCase.ID {
			t.Errorf("busca por %q devolveu %d caso(s)", query, len(cases))
		}
	}
}

// Uma versão pronta continua valendo para runs enquanto a próxima é rascunho.
func TestReadyCaseWithNewerDraftIsAvailable(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, root := setupWithRoot(t)
	project, run, _ := runWithCases(t, svc, root)
	suites, err := svc.ListSuitesFlat(ctx, root, project.ID)
	if err != nil {
		t.Fatalf("ListSuitesFlat: %v", err)
	}
	testCase, version := readyCase(t, svc, root, project.ID, suites[0].Suite.ID, "Com rascunho novo")
	if _, err := svc.NewDraftFrom(ctx, root, testCase.ID, version.ID); err != nil {
		t.Fatalf("NewDraftFrom: %v", err)
	}

	available, err := svc.ReadyCasesForRun(ctx, root, run.ID)
	if err != nil {
		t.Fatalf("ReadyCasesForRun: %v", err)
	}
	for _, summary := range available.Cases {
		if summary.Case.ID == testCase.ID && summary.Version.ID == version.ID {
			return
		}
	}
	t.Error("o caso com versão pronta deveria estar disponível, na versão pronta")
}
