package web

import (
	"errors"
	"net/http"

	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/web/view"
)

func (s *Server) handleTagList(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, access, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	tags, err := s.svc.TagUsage(r.Context(), *p.User, project.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, view.TagsPage(p, view.TagsData{Project: project, Access: access, Tags: tags}))
}

func (s *Server) handleTagDelete(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, _, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	switch err := s.svc.DeleteTag(r.Context(), *p.User, project.ID, r.FormValue("name")); {
	case errors.Is(err, domain.ErrTagInUse):
		s.setFlash(w, "error", "err.tag_in_use")
	case err != nil:
		s.fail(w, r, err)
		return
	default:
		s.setFlash(w, "success", "tags.deleted")
	}
	http.Redirect(w, r, projectPath(project.ID)+"/tags", http.StatusSeeOther)
}
