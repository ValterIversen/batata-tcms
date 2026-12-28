package web

import (
	"errors"
	"net/http"

	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/service"
	"github.com/valteriversen/batata-tcms/internal/web/view"
)

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	data, err := s.svc.Dashboard(r.Context(), *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	s.render(w, r, view.DashboardPage(p, view.DashboardData{
		Projects:   data.Projects,
		Executions: data.Executions,
		Bugs:       data.Bugs,
	}))
}

func (s *Server) handleProjectList(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)
	includeArchived := r.URL.Query().Get("archived") == "1"

	projects, err := s.svc.ListProjects(r.Context(), *p.User, includeArchived)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	s.render(w, r, view.ProjectsPage(p, projects, includeArchived))
}

func (s *Server) handleProjectNew(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)
	if !p.CanCreateProjects {
		s.renderStatus(w, r, http.StatusForbidden)
		return
	}
	s.render(w, r, view.ProjectFormPage(p, view.NewForm(), nil))
}

func (s *Server) handleProjectCreate(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)
	form := view.FormFrom(formValues(r, "key", "name", "description"))

	project, err := s.svc.CreateProject(r.Context(), *p.User, form.Value("key"), form.Value("name"), form.Value("description"))
	if err != nil {
		var verr *domain.ValidationError
		if errors.As(err, &verr) {
			s.render(w, r, view.ProjectFormPage(p, form.WithValidation(err), nil))
			return
		}
		s.fail(w, r, err)
		return
	}

	s.setFlash(w, "success", "projects.created")
	http.Redirect(w, r, projectPath(project.ID), http.StatusSeeOther)
}

func (s *Server) handleProjectDetail(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	id, err := idParam(r, "projectID")
	if err != nil {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}

	project, access, err := s.svc.GetProject(r.Context(), *p.User, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	s.renderProject(w, r, p, project, access, view.NewForm())
}

// renderProject mostra o projeto com quem participa dele. O formulário é o de
// cadastrar uma pessoa, que volta preenchido quando algo está errado.
func (s *Server) renderProject(w http.ResponseWriter, r *http.Request, p view.Page, project domain.Project, access domain.Access, person view.Form) {
	members, err := s.svc.ListProjectMembers(r.Context(), *p.User, project.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	profiles, err := s.svc.ListProfiles(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}

	// A lista de quem pode ser adicionado só é montada para quem gerencia o
	// projeto.
	var candidates []domain.User
	if access.Can(domain.ManageProject) {
		candidates, err = s.candidateMembers(r, *p.User, project.ID, members)
		if err != nil {
			s.fail(w, r, err)
			return
		}
	}

	label, secret := s.oneshot.take(r.URL.Query().Get("tp"))

	s.render(w, r, view.ProjectDetailPage(p, view.ProjectDetailData{
		Project:      project,
		Access:       access,
		Members:      members,
		Profiles:     profiles,
		Candidates:   candidates,
		Person:       person,
		TempUser:     label,
		TempPassword: secret,
	}))
}

// candidateMembers lista quem ainda não participa do projeto.
func (s *Server) candidateMembers(r *http.Request, actor domain.User, projectID int64, members []domain.Member) ([]domain.User, error) {
	users, err := s.svc.ListAssignableUsers(r.Context(), actor, projectID)
	if err != nil {
		return nil, err
	}

	inProject := make(map[int64]bool, len(members))
	for _, m := range members {
		inProject[m.UserID] = true
	}

	candidates := make([]domain.User, 0, len(users))
	for _, u := range users {
		if !inProject[u.ID] && u.Active {
			candidates = append(candidates, u)
		}
	}
	return candidates, nil
}

func (s *Server) handleProjectEdit(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	id, err := idParam(r, "projectID")
	if err != nil {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}

	project, access, err := s.svc.GetProject(r.Context(), *p.User, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if !access.Can(domain.ManageProject) {
		s.renderStatus(w, r, http.StatusForbidden)
		return
	}

	form := view.FormFrom(map[string]string{
		"key":         project.Key,
		"name":        project.Name,
		"description": project.Description,
	})

	s.render(w, r, view.ProjectFormPage(p, form, &project))
}

func (s *Server) handleProjectUpdate(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	id, err := idParam(r, "projectID")
	if err != nil {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}

	form := view.FormFrom(formValues(r, "key", "name", "description"))

	project, err := s.svc.UpdateProject(r.Context(), *p.User, id, form.Value("key"), form.Value("name"), form.Value("description"))
	if err != nil {
		var verr *domain.ValidationError
		if errors.As(err, &verr) {
			current, _, getErr := s.svc.GetProject(r.Context(), *p.User, id)
			if getErr != nil {
				s.fail(w, r, getErr)
				return
			}
			s.render(w, r, view.ProjectFormPage(p, form.WithValidation(err), &current))
			return
		}
		s.fail(w, r, err)
		return
	}

	s.setFlash(w, "success", "projects.updated")
	http.Redirect(w, r, projectPath(project.ID), http.StatusSeeOther)
}

func (s *Server) handleProjectArchive(w http.ResponseWriter, r *http.Request) {
	s.setProjectArchived(w, r, true, "projects.archived_ok")
}

func (s *Server) handleProjectRestore(w http.ResponseWriter, r *http.Request) {
	s.setProjectArchived(w, r, false, "projects.restored_ok")
}

func (s *Server) setProjectArchived(w http.ResponseWriter, r *http.Request, archived bool, messageKey string) {
	p := s.page(w, r)

	id, err := idParam(r, "projectID")
	if err != nil {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}

	if err := s.svc.SetProjectArchived(r.Context(), *p.User, id, archived); err != nil {
		s.fail(w, r, err)
		return
	}

	s.setFlash(w, "success", messageKey)
	http.Redirect(w, r, projectPath(id), http.StatusSeeOther)
}

func (s *Server) handleProjectDelete(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	id, err := idParam(r, "projectID")
	if err != nil {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}

	if err := s.svc.DeleteProject(r.Context(), *p.User, id); err != nil {
		var verr *domain.ValidationError
		if errors.As(err, &verr) {
			s.setFlash(w, "error", "err.archive_first")
			http.Redirect(w, r, projectPath(id), http.StatusSeeOther)
			return
		}
		s.fail(w, r, err)
		return
	}

	s.setFlash(w, "success", "projects.deleted")
	http.Redirect(w, r, "/projects", http.StatusSeeOther)
}

func (s *Server) handleProjectMemberSet(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	projectID, err := idParam(r, "projectID")
	if err != nil {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}

	userID, err := formID(r, "user_id")
	if err != nil {
		s.setFlash(w, "error", "err.generic")
		http.Redirect(w, r, projectPath(projectID), http.StatusSeeOther)
		return
	}

	// Um perfil inválido é recusado pelo serviço, com a mensagem certa.
	profileID, _ := formID(r, "profile_id")

	if err := s.svc.SetProjectMember(r.Context(), *p.User, projectID, userID, profileID); err != nil {
		var verr *domain.ValidationError
		if errors.As(err, &verr) {
			s.setFlash(w, "error", firstErrorKey(verr))
			http.Redirect(w, r, projectPath(projectID), http.StatusSeeOther)
			return
		}
		s.fail(w, r, err)
		return
	}

	s.setFlash(w, "success", "projects.member_saved")
	http.Redirect(w, r, projectPath(projectID), http.StatusSeeOther)
}

// handleProjectPersonCreate cadastra alguém e já põe no projeto, com a senha
// temporária mostrada uma única vez.
func (s *Server) handleProjectPersonCreate(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	projectID, err := idParam(r, "projectID")
	if err != nil {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}

	project, access, err := s.svc.GetProject(r.Context(), *p.User, projectID)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	form := view.FormFrom(formValues(r, "name", "email", "profile_id"))

	user, temp, err := s.svc.CreateUser(r.Context(), *p.User, service.CreateUserInput{
		Name:      form.Value("name"),
		Email:     form.Value("email"),
		Locale:    p.Org.DefaultLocale,
		ProjectID: project.ID,
		ProfileID: form.ID("profile_id"),
	})
	if err != nil {
		var verr *domain.ValidationError
		if errors.As(err, &verr) {
			s.renderProject(w, r, p, project, access, form.WithValidation(err))
			return
		}
		s.fail(w, r, err)
		return
	}

	s.redirectWithSecret(w, r, projectPath(project.ID), user.Name, temp, "users.created")
}

func (s *Server) handleProjectMemberRemove(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	projectID, err := idParam(r, "projectID")
	if err != nil {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}

	userID, err := formID(r, "user_id")
	if err != nil {
		s.setFlash(w, "error", "err.generic")
		http.Redirect(w, r, projectPath(projectID), http.StatusSeeOther)
		return
	}

	if err := s.svc.RemoveProjectMember(r.Context(), *p.User, projectID, userID); err != nil {
		var verr *domain.ValidationError
		if errors.As(err, &verr) {
			s.setFlash(w, "error", firstErrorKey(verr))
			http.Redirect(w, r, projectPath(projectID), http.StatusSeeOther)
			return
		}
		s.fail(w, r, err)
		return
	}

	http.Redirect(w, r, projectPath(projectID), http.StatusSeeOther)
}

// firstErrorKey pega uma chave de erro para exibir como mensagem passageira.
func firstErrorKey(verr *domain.ValidationError) string {
	for _, key := range verr.Fields {
		return key
	}
	return "err.generic"
}
