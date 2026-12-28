package domain

import (
	"slices"
	"strings"
)

// Permission é algo que um perfil deixa fazer num projeto. Ver casos, planos,
// runs, bugs, documentação e contas de teste não precisa de nenhuma: basta
// participar.
type Permission string

const (
	// ManageCases cria, edita, move e arquiva casos, suítes e contas de teste.
	ManageCases Permission = "cases.manage"
	// CreatePlans monta planos de teste e edita os que a própria pessoa criou.
	CreatePlans Permission = "plans.create"
	// ManagePlans edita e inativa qualquer plano.
	ManagePlans Permission = "plans.manage"
	// RunTests monta runs, registra resultados e encerra execuções.
	RunTests Permission = "runs.execute"
	// CreateBugs registra bugs e edita os que a própria pessoa registrou.
	CreateBugs Permission = "bugs.create"
	// ManageBugs edita qualquer bug e muda a situação: retestar, fechar, reabrir.
	ManageBugs Permission = "bugs.manage"
	// WriteDocs escreve na documentação, aprova propostas e arquiva páginas.
	WriteDocs Permission = "docs.write"
	// ViewReports abre os relatórios do projeto.
	ViewReports Permission = "reports.view"
	// ManageProject cria projetos e cuida dos que participa: configurações,
	// pessoas, webhooks e exclusão definitiva.
	ManageProject Permission = "project.manage"
)

// Permissions são todas, na ordem em que a tela mostra.
var Permissions = []Permission{
	ManageCases, CreatePlans, ManagePlans, RunTests, CreateBugs, ManageBugs, WriteDocs, ViewReports, ManageProject,
}

// Implies devolve a permissão que vem junto, se houver: quem gerencia também cria.
func (p Permission) Implies() Permission {
	switch p {
	case ManagePlans:
		return CreatePlans
	case ManageBugs:
		return CreateBugs
	default:
		return ""
	}
}

// NormalizePermissions descarta o que não existe, completa o que vem junto e
// devolve na ordem da tela, sem repetir.
func NormalizePermissions(values []string) []Permission {
	chosen := map[Permission]bool{}
	for _, value := range values {
		permission := Permission(strings.TrimSpace(value))
		chosen[permission] = true
		chosen[permission.Implies()] = true
	}
	return slices.DeleteFunc(slices.Clone(Permissions), func(permission Permission) bool { return !chosen[permission] })
}

// EncodePermissions grava a lista como texto, separada por vírgulas.
func EncodePermissions(permissions []Permission) string {
	values := make([]string, 0, len(permissions))
	for _, permission := range permissions {
		values = append(values, string(permission))
	}
	return strings.Join(values, ",")
}

// DecodePermissions lê a lista gravada.
func DecodePermissions(value string) []Permission {
	return NormalizePermissions(strings.Split(value, ","))
}

// Profile é um conjunto de permissões com nome. O Root monta os perfis, e cada
// pessoa recebe um por projeto.
type Profile struct {
	ID          int64
	Name        string
	Permissions []Permission
	// People conta quem tem o perfil em algum projeto.
	People int
}

// Can diz se o perfil deixa fazer.
func (p Profile) Can(permission Permission) bool { return slices.Contains(p.Permissions, permission) }

// InitialProfiles são os perfis de uma instalação nova. O nome do último muda
// com o idioma; os outros são iguais em qualquer time.
func InitialProfiles(manager string) []Profile {
	return []Profile{
		{Name: "Dev", Permissions: []Permission{ManageCases, CreatePlans, RunTests, CreateBugs, WriteDocs}},
		{Name: "PO", Permissions: []Permission{ManageCases, CreatePlans, ManagePlans, CreateBugs, WriteDocs}},
		{Name: "QA", Permissions: []Permission{ManageCases, CreatePlans, ManagePlans, RunTests, CreateBugs, ManageBugs, WriteDocs}},
		{Name: manager, Permissions: Permissions},
	}
}

// Access reúne o que o usuário atual pode fazer em um projeto. O Root pode tudo,
// sem precisar participar.
type Access struct {
	IsRoot  bool
	Member  bool
	Profile Profile
}

// RootAccess é o acesso de um usuário Root a qualquer projeto.
func RootAccess() Access { return Access{IsRoot: true, Member: true} }

// MemberAccess é o acesso de quem participa do projeto com um perfil.
func MemberAccess(profile Profile) Access { return Access{Member: true, Profile: profile} }

// CanView permite abrir o projeto.
func (a Access) CanView() bool { return a.IsRoot || a.Member }

// Can diz se a pessoa pode fazer isso no projeto.
func (a Access) Can(permission Permission) bool {
	return a.IsRoot || (a.Member && a.Profile.Can(permission))
}

// Permissions lista tudo que a pessoa pode fazer no projeto.
func (a Access) Permissions() []Permission {
	return slices.DeleteFunc(slices.Clone(Permissions), func(permission Permission) bool { return !a.Can(permission) })
}

// CanEditPlan: quem gerencia planos edita qualquer um; quem só cria, os próprios.
func (a Access) CanEditPlan(plan TestPlan, userID int64) bool {
	return a.Can(ManagePlans) || (a.Can(CreatePlans) && isPerson(plan.CreatedBy, userID))
}

// CanEditBug: quem gerencia bugs edita qualquer um; quem só registra, os
// próprios. A situação do bug é com BugMoves.
func (a Access) CanEditBug(bug Bug, userID int64) bool {
	return a.Can(ManageBugs) || (a.Can(CreateBugs) && isPerson(bug.ReporterID, userID))
}

// BugMoves lista as situações para as quais a pessoa pode levar o bug. Quem
// gerencia bugs tem todas. Quem só é responsável por ele, que costuma ser quem
// desenvolve, avisa que começou e que corrigiu: retestar, fechar e dizer que não é
// bug fica com quem gerencia.
func (a Access) BugMoves(bug Bug, userID int64) []BugStatus {
	switch {
	case a.Can(ManageBugs):
		return bug.Status.Next()
	case a.CanView() && isPerson(bug.AssigneeID, userID):
		return slices.DeleteFunc(bug.Status.Next(), func(to BugStatus) bool { return to != BugInProgress && to != BugResolved })
	default:
		return nil
	}
}

func isPerson(id *int64, userID int64) bool { return id != nil && *id == userID }
