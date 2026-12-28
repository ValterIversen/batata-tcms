package view

import "github.com/valteriversen/batata-tcms/internal/domain"

// bugAction é o texto do botão que leva o bug à próxima situação. Depois de
// resolvido, as opções falam do reteste.
func bugAction(p Page, from, to domain.BugStatus) string {
	switch {
	case from == domain.BugResolved && to == domain.BugClosed:
		return p.T.T("bugs.retest_passed")
	case from == domain.BugResolved && to == domain.BugOpen:
		return p.T.T("bugs.retest_failed")
	case !from.Pending() && to == domain.BugOpen:
		return p.T.T("bugs.reopen")
	default:
		return p.T.T("bugstatus." + string(to))
	}
}

func bugActionClass(from, to domain.BugStatus) string {
	switch {
	case to == domain.BugResolved || (from == domain.BugResolved && to == domain.BugClosed):
		return "btn-primary"
	case from == domain.BugResolved && to == domain.BugOpen:
		return "btn-danger"
	default:
		return "btn-secondary"
	}
}

// bugEventLabel descreve a mudança no histórico.
func bugEventLabel(p Page, event domain.BugEvent) string {
	switch {
	case event.Created():
		return p.T.T("bugs.event_created")
	case event.Reopened():
		return p.T.T("bugs.event_reopened")
	default:
		return p.T.T("bugstatus." + string(event.To))
	}
}

// bugExecutionURL abre a execução já no caso em que o bug apareceu.
func bugExecutionURL(data BugDetailData) string {
	if data.Bug.CaseID != nil {
		return executionCaseURL(data.Project.ID, data.Run.ID, data.Execution.ID, *data.Bug.CaseID)
	}
	return executionURL(data.Project.ID, data.Run.ID, data.Execution.ID)
}

// bugFormState guarda a situação escolhida, que decide se o campo de versão da
// correção aparece.
func bugFormState(data BugFormData) string {
	return "{ status: " + quoteJS(data.Form.Value("status")) + " }"
}
