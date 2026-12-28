package domain

import (
	"slices"
	"testing"
)

func TestNormalizePermissions(t *testing.T) {
	got := NormalizePermissions([]string{"bugs.manage", " cases.manage ", "cases.manage", "inventada", ""})
	// Na ordem da tela, sem repetir nem inventar, e gerenciar traz criar.
	if want := []Permission{ManageCases, CreateBugs, ManageBugs}; !slices.Equal(got, want) {
		t.Errorf("obtido %v, esperado %v", got, want)
	}
	if again := DecodePermissions(EncodePermissions(got)); !slices.Equal(again, got) {
		t.Errorf("gravar e ler mudou a lista: %v", again)
	}
	if empty := DecodePermissions(""); len(empty) != 0 {
		t.Errorf("sem nada marcado, veio %v", empty)
	}
	for _, profile := range InitialProfiles("Gestor") {
		if normal := DecodePermissions(EncodePermissions(profile.Permissions)); !slices.Equal(normal, profile.Permissions) {
			t.Errorf("%s: a lista escrita à mão %v difere da normalizada %v", profile.Name, profile.Permissions, normal)
		}
	}
}

func TestAccess(t *testing.T) {
	const me, other = int64(1), int64(2)
	mine, theirs := me, other
	creator := MemberAccess(Profile{Permissions: []Permission{CreatePlans, CreateBugs}})
	manager := MemberAccess(Profile{Permissions: Permissions})
	reader := MemberAccess(Profile{})
	outsider := Access{}

	if !RootAccess().Can(ManageProject) || len(RootAccess().Permissions()) != len(Permissions) {
		t.Error("o Root pode tudo")
	}
	if !reader.CanView() || reader.Can(ManageCases) || outsider.CanView() {
		t.Error("quem participa vê, mesmo sem permissão nenhuma; quem não participa, não")
	}
	// Um perfil solto não vale nada para quem não participa.
	if (Access{Profile: Profile{Permissions: Permissions}}).Can(ManageCases) {
		t.Error("permissão sem participar do projeto")
	}

	for name, check := range map[string]struct{ got, want bool }{
		"plano próprio":             {creator.CanEditPlan(TestPlan{CreatedBy: &mine}, me), true},
		"plano de outra pessoa":     {creator.CanEditPlan(TestPlan{CreatedBy: &theirs}, me), false},
		"plano sem autor":           {creator.CanEditPlan(TestPlan{}, me), false},
		"plano, para quem gerencia": {manager.CanEditPlan(TestPlan{}, me), true},
		"plano próprio, sem criar":  {reader.CanEditPlan(TestPlan{CreatedBy: &mine}, me), false},
		"bug próprio":               {creator.CanEditBug(Bug{ReporterID: &mine}, me), true},
		"bug de outra pessoa":       {creator.CanEditBug(Bug{ReporterID: &theirs}, me), false},
		"bug, para quem gerencia":   {manager.CanEditBug(Bug{ReporterID: &theirs}, me), true},
		"bug só como responsável":   {reader.CanEditBug(Bug{AssigneeID: &mine}, me), false},
		"bug próprio, sem criar":    {reader.CanEditBug(Bug{ReporterID: &mine}, me), false},
	} {
		if check.got != check.want {
			t.Errorf("%s: obtido %v", name, check.got)
		}
	}
}

func TestBugMoves(t *testing.T) {
	me, other := int64(1), int64(2)
	manager := MemberAccess(Profile{Permissions: []Permission{ManageBugs}})
	member := MemberAccess(Profile{Permissions: []Permission{CreateBugs}})

	for _, tc := range []struct {
		name   string
		access Access
		bug    Bug
		want   []BugStatus
	}{
		{"quem gerencia tem todas", manager, Bug{Status: BugResolved}, []BugStatus{BugClosed, BugOpen}},
		{"responsável começa ou resolve", member, Bug{Status: BugOpen, AssigneeID: &me}, []BugStatus{BugInProgress, BugResolved}},
		{"responsável resolve", member, Bug{Status: BugInProgress, AssigneeID: &me}, []BugStatus{BugResolved}},
		{"responsável não retesta", member, Bug{Status: BugResolved, AssigneeID: &me}, nil},
		{"responsável não reabre", member, Bug{Status: BugClosed, AssigneeID: &me}, nil},
		{"registrar não basta", member, Bug{Status: BugOpen, ReporterID: &me, AssigneeID: &other}, nil},
		{"responsável que saiu do projeto", Access{}, Bug{Status: BugOpen, AssigneeID: &me}, nil},
	} {
		if got := tc.access.BugMoves(tc.bug, me); !slices.Equal(got, tc.want) {
			t.Errorf("%s: obtido %v, esperado %v", tc.name, got, tc.want)
		}
	}
}
