package web

import (
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/valteriversen/batata-tcms/internal/agentkit"
	"github.com/valteriversen/batata-tcms/internal/api"
	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/service"
	"github.com/valteriversen/batata-tcms/internal/web/view"
)

func (s *Server) handleImportForm(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, access, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if !access.Can(domain.ManageCases) {
		s.renderStatus(w, r, http.StatusForbidden)
		return
	}
	s.renderImport(w, r, p, view.ImportData{Project: project, Form: view.NewForm()})
}

// handleImport recebe a planilha ou o XML do TestLink e mostra a prévia. Na
// confirmação, o conteúdo volta no próprio formulário, então não há nada guardado
// entre as duas etapas.
func (s *Server) handleImport(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, _, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	defaultSuite := p.T.T("import.default_suite")

	if content := r.FormValue("content"); content != "" {
		created, err := s.svc.ImportCaseSheet(r.Context(), *p.User, project.ID, []byte(content), defaultSuite)
		if err != nil {
			s.flashValidationOrFail(w, r, err, projectPath(project.ID)+"/cases/import")
			return
		}
		s.setFlashArgs(w, "success", "import.done", created)
		http.Redirect(w, r, projectPath(project.ID)+"/cases?status=draft", http.StatusSeeOther)
		return
	}

	data := view.ImportData{Project: project, Form: view.NewForm(), From: r.FormValue("from")}
	content, err := readSheet(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	sheet, err := s.svc.PreviewCaseSheet(r.Context(), *p.User, project.ID, content, defaultSuite)
	if err != nil {
		var verr *domain.ValidationError
		if !errors.As(err, &verr) {
			s.fail(w, r, err)
			return
		}
		data.Form = data.Form.WithValidation(err)
		s.renderImport(w, r, p, data)
		return
	}
	data.Sheet, data.Content = &sheet, service.DecodeSheet(content)
	s.renderImport(w, r, p, data)
}

// readSheet lê o arquivo enviado até um pouco além do limite, que é conferido
// depois junto com o resto da planilha.
func readSheet(r *http.Request) ([]byte, error) {
	file, _, err := r.FormFile("file")
	if errors.Is(err, http.ErrMissingFile) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return io.ReadAll(io.LimitReader(file, service.MaxSheetBytes+1))
}

func (s *Server) renderImport(w http.ResponseWriter, r *http.Request, p view.Page, data view.ImportData) {
	data.Prompt = agentkit.CSVPrompt(p.T.Locale())
	s.render(w, r, view.ImportPage(p, data))
}

// handleImportTemplate entrega a planilha modelo, com um caso de exemplo.
func (s *Server) handleImportTemplate(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	if _, _, err := s.projectFromRoute(r, *p.User); err != nil {
		s.fail(w, r, err)
		return
	}

	header := make([]string, 0, len(view.SheetColumns))
	example := make([]string, 0, len(view.SheetColumns))
	for _, column := range view.SheetColumns {
		header = append(header, p.T.T("sheet."+column))
		value := ""
		// A conta do exemplo não existe no projeto: a coluna vai vazia.
		if column != "accounts" && column != "type" {
			value = p.T.T("sheet.example_" + column)
		}
		example = append(example, value)
	}

	writer := s.startCSV(w, p.T.T("import.template_name")+".csv")
	_ = writer.Write(header)
	_ = writer.Write(example)
	writer.Flush()
}

func (s *Server) handleAgent(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, access, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, view.AgentPage(p, view.AgentData{
		Project: project, Access: access, Skill: agentkit.Project{Key: project.Key}.Slug(),
	}))
}

// handleAgentSkill entrega a skill com o endereço e o projeto preenchidos. O
// token fica de fora: ela costuma ir para o repositório da equipe.
func (s *Server) handleAgentSkill(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, _, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	kit := agentkit.Project{BaseURL: api.BaseURL(s.cfg.BaseURL, r), ID: project.ID, Key: project.Key, Name: project.Name}
	content, err := agentkit.SkillZip(p.T.Locale(), kit, s.now())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="`+kit.Slug()+`.zip"`)
	w.Header().Set("Content-Length", strconv.Itoa(len(content)))
	_, _ = w.Write(content)
}
