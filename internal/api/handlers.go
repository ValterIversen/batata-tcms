package api

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/service"
)

// handleMe confirma qual usuário o token representa, útil para o pipeline
// validar a configuração.
func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	user := userFrom(r.Context())

	writeJSON(w, http.StatusOK, map[string]any{
		"id":    user.ID,
		"name":  user.Name,
		"email": user.Email,
		"root":  user.IsRoot,
	})
}

// handleProjects lista os projetos que o token enxerga.
func (s *Server) handleProjects(w http.ResponseWriter, r *http.Request) {
	user := userFrom(r.Context())

	memberships, err := s.svc.ListProjects(r.Context(), user, false)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	projects := make([]map[string]any, 0, len(memberships))
	for _, membership := range memberships {
		projects = append(projects, map[string]any{
			"key":         membership.Project.Key,
			"name":        membership.Project.Name,
			"description": membership.Project.Description,
			"profile":     profileName(membership.Access),
			"permissions": membership.Access.Permissions(),
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{"projects": projects})
}

// profileName é o perfil de quem pediu. O Root não tem um: ele pode tudo.
func profileName(access domain.Access) string {
	if access.IsRoot {
		return "Root"
	}
	return access.Profile.Name
}

// resultsRequest é o corpo do envio de resultados.
type resultsRequest struct {
	Run          string `json:"run"`
	Plan         string `json:"plan,omitempty"`
	Environment  string `json:"environment,omitempty"`
	Build        string `json:"build,omitempty"`
	NewExecution bool   `json:"new_execution,omitempty"`
	Close        bool   `json:"close,omitempty"`
	Results      []struct {
		Case    string                `json:"case"`
		Status  string                `json:"status"`
		Comment string                `json:"comment,omitempty"`
		Steps   []domain.ResultStatus `json:"steps,omitempty"`
	} `json:"results"`
}

// handleResults recebe os resultados de uma rodada automatizada.
func (s *Server) handleResults(w http.ResponseWriter, r *http.Request) {
	user := userFrom(r.Context())

	var body resultsRequest
	if !readBody(w, r, &body) {
		return
	}

	in := service.SubmitResultsInput{
		Run:          body.Run,
		Plan:         body.Plan,
		Environment:  body.Environment,
		Build:        body.Build,
		NewExecution: body.NewExecution,
		Close:        body.Close,
	}
	for _, result := range body.Results {
		in.Results = append(in.Results, service.SubmitResult{
			Case:    result.Case,
			Status:  domain.ResultStatus(result.Status),
			Comment: result.Comment,
			Steps:   result.Steps,
		})
	}

	out, err := s.svc.SubmitResults(r.Context(), user, chi.URLParam(r, "projectKey"), in)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"project":   out.Project.Key,
		"run":       map[string]any{"id": out.Run.ID, "name": out.Run.Name},
		"execution": executionPayload(out.Execution),
		"applied":   out.Applied,
		"ignored":   out.Ignored,
	})
}

// handleProject devolve de uma vez o que quem chega de fora precisa para se
// situar: suítes, tags, tipos, versões, pessoas e planos.
func (s *Server) handleProject(w http.ResponseWriter, r *http.Request) {
	ctx, user := r.Context(), userFrom(r.Context())

	project, err := s.svc.ProjectByKey(ctx, user, chi.URLParam(r, "projectKey"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	access, err := s.svc.AccessFor(ctx, user, project.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	tree, err := s.svc.ListSuitesFlat(ctx, user, project.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	flat := make([]domain.Suite, 0, len(tree))
	for _, node := range tree {
		flat = append(flat, node.Suite)
	}
	paths := domain.SuitePaths(flat)
	suites := make([]map[string]any, 0, len(tree))
	for _, node := range tree {
		suites = append(suites, map[string]any{"path": paths[node.Suite.ID], "cases": node.CaseCount})
	}

	// O registro inteiro, e não só as tags dos casos: o agente deve reaproveitar
	// os nomes que os bugs e a documentação já usam.
	tags, err := s.svc.ListTags(ctx, user, project.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	versions, err := s.svc.ListVersions(ctx, user, project.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	types, err := s.svc.ListCaseTypes(ctx, true)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	typeNames := make([]string, 0, len(types))
	for _, caseType := range types {
		typeNames = append(typeNames, caseType.Name)
	}
	assignees, err := s.svc.BugAssignees(ctx, user, project.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	people := make([]string, 0, len(assignees))
	for _, person := range assignees {
		people = append(people, person.Name)
	}
	testPlans, err := s.svc.ListTestPlans(ctx, user, project.ID, true)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	plans := make([]map[string]any, 0, len(testPlans))
	for _, plan := range testPlans {
		plans = append(plans, map[string]any{"name": plan.Name, "description": plan.Description, "cases": plan.ItemCount})
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"key":         project.Key,
		"name":        project.Name,
		"description": project.Description,
		"url":         s.link(r, "/projects/%d", project.ID),
		"profile":     profileName(access),
		"permissions": access.Permissions(),
		"suites":      suites,
		"tags":        tags,
		"case_types":  typeNames,
		"versions":    versions,
		"people":      people,
		"plans":       plans,
	})
}

// handleAccounts devolve as contas de teste com as senhas, para o agente entrar
// no sistema testado.
func (s *Server) handleAccounts(w http.ResponseWriter, r *http.Request) {
	user := userFrom(r.Context())

	project, err := s.svc.ProjectByKey(r.Context(), user, chi.URLParam(r, "projectKey"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	accounts, err := s.svc.ListTestAccounts(r.Context(), user, project.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"accounts": accountsPayload(accounts)})
}

func accountsPayload(accounts []domain.TestAccount) []map[string]any {
	items := make([]map[string]any, 0, len(accounts))
	for _, account := range accounts {
		items = append(items, map[string]any{
			"name":        account.Name,
			"login":       account.Login,
			"password":    account.Password,
			"environment": account.Environment,
			"notes":       account.Notes,
		})
	}
	return items
}
