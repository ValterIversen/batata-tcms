package domain

// Role é o papel de um usuário DENTRO de um projeto. Não existe papel global
// além do Root, que é um atributo do próprio usuário.
type Role string

const (
	RoleAdmin  Role = "admin"
	RoleMember Role = "member"
	RoleViewer Role = "viewer"
)

// ValidRole diz se a string corresponde a um papel conhecido.
func ValidRole(s string) bool {
	switch Role(s) {
	case RoleAdmin, RoleMember, RoleViewer:
		return true
	}
	return false
}

// Access reúne o que o usuário atual pode fazer em um projeto. O Root recebe
// acesso total sem precisar ser membro.
type Access struct {
	IsRoot bool
	Role   Role
	Member bool
}

// RootAccess é o acesso de um usuário Root a qualquer projeto.
func RootAccess() Access {
	return Access{IsRoot: true, Role: RoleAdmin, Member: true}
}

// CanView permite abrir o projeto e seus relatórios.
func (a Access) CanView() bool { return a.IsRoot || a.Member }

// CanEdit permite criar e editar casos, planos, runs e bugs.
func (a Access) CanEdit() bool {
	return a.IsRoot || (a.Member && (a.Role == RoleAdmin || a.Role == RoleMember))
}

// CanDocument permite escrever na documentação. Vale também para o Leitor, que
// costuma ser o desenvolvedor: é ele quem conhece o módulo por dentro, e toda
// alteração fica no histórico. Arquivar e excluir continuam com quem edita.
func (a Access) CanDocument() bool { return a.CanView() }

// CanAdmin permite configurar o projeto, gerenciar membros e excluir
// definitivamente registros arquivados.
func (a Access) CanAdmin() bool {
	return a.IsRoot || (a.Member && a.Role == RoleAdmin)
}

// BugMoves lista as situações para as quais a pessoa pode levar o bug. Quem
// edita o projeto tem todas. O Leitor responsável pelo bug, que costuma ser o
// desenvolvedor, só avisa que corrigiu: retestar e fechar é do QA.
func (a Access) BugMoves(bug Bug, userID int64) []BugStatus {
	switch {
	case a.CanEdit():
		return bug.Status.Next()
	case a.CanView() && bug.Status.Pending() && bug.AssigneeID != nil && *bug.AssigneeID == userID:
		return []BugStatus{BugResolved}
	default:
		return nil
	}
}
