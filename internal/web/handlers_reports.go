package web

import (
	"encoding/csv"
	"net/http"
	"strconv"

	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/web/view"
)

// reportFilter lê o recorte do relatório da URL.
func reportFilter(r *http.Request) domain.ReportFilter {
	query := r.URL.Query()
	return domain.ReportFilter{
		Period:  domain.ParseReportPeriod(query.Get("period")),
		Version: query.Get("version"),
		Tag:     query.Get("tag"),
	}
}

func (s *Server) handleProjectReport(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, access, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	report, err := s.svc.ProjectReport(r.Context(), *p.User, project.ID, reportFilter(r))
	if err != nil {
		s.fail(w, r, err)
		return
	}

	s.render(w, r, view.ProjectReportPage(p, view.ProjectReportData{
		Report:      report,
		Access:      access,
		GeneratedAt: s.now().Format("02/01/2006 15:04"),
	}))
}

// handleProjectReportCSV exporta uma linha por execução do recorte, para quem
// quer cruzar os números em planilha.
func (s *Server) handleProjectReportCSV(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, _, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	report, err := s.svc.ProjectReport(r.Context(), *p.User, project.ID, reportFilter(r))
	if err != nil {
		s.fail(w, r, err)
		return
	}

	writer := s.startCSV(w, project.Key+"-relatorio.csv")

	_ = writer.Write([]string{
		"run", "execucao", "data", "total", "passou", "falhou",
		"bloqueado", "pulado", "nao_executado", "taxa_aprovacao", "versao",
	})

	for _, point := range report.Executions {
		_ = writer.Write([]string{
			point.RunName,
			strconv.FormatInt(point.Number, 10),
			point.Date.Local().Format("2006-01-02"),
			strconv.Itoa(point.Progress.Total),
			strconv.Itoa(point.Progress.Passed),
			strconv.Itoa(point.Progress.Failed),
			strconv.Itoa(point.Progress.Blocked),
			strconv.Itoa(point.Progress.Skipped),
			strconv.Itoa(point.Progress.NotRun),
			strconv.Itoa(point.Progress.PassRate()),
			point.Build,
		})
	}

	writer.Flush()
}

func (s *Server) handleExecutionSummary(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, _, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	executionID, err := idParam(r, "executionID")
	if err != nil {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}

	report, err := s.svc.ExecutionReport(r.Context(), *p.User, executionID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if report.Project.ID != project.ID {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}

	s.render(w, r, view.ExecutionReportPage(p, view.ExecutionReportData{
		Report:      report,
		GeneratedAt: s.now().Format("02/01/2006 15:04"),
	}))
}

// handleExecutionSummaryCSV exporta uma linha por caso executado.
func (s *Server) handleExecutionSummaryCSV(w http.ResponseWriter, r *http.Request) {
	p := s.page(w, r)

	project, _, err := s.projectFromRoute(r, *p.User)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	executionID, err := idParam(r, "executionID")
	if err != nil {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}

	report, err := s.svc.ExecutionReport(r.Context(), *p.User, executionID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if report.Project.ID != project.ID {
		s.renderStatus(w, r, http.StatusNotFound)
		return
	}

	// Cada falha pode ter vários bugs; a coluna lista os identificadores.
	bugsByCase := map[int64][]string{}
	for _, bug := range report.Bugs {
		if bug.CaseID != nil {
			key := domain.BugKey(report.Project.Key, bug.Seq)
			bugsByCase[*bug.CaseID] = append(bugsByCase[*bug.CaseID], key)
		}
	}

	filename := report.Project.Key + "-execucao-" + strconv.FormatInt(report.Execution.Number, 10) + ".csv"
	writer := s.startCSV(w, filename)

	_ = writer.Write([]string{
		"caso", "titulo", "versao", "status", "executado_por", "comentario", "bugs",
	})

	for _, result := range report.Results {
		_ = writer.Write([]string{
			domain.CaseKey(report.Project.Key, result.Seq),
			result.Title,
			strconv.FormatInt(result.Version, 10),
			string(result.Status),
			result.ExecutedByName,
			result.Comment,
			joinKeys(bugsByCase[result.CaseID]),
		})
	}

	writer.Flush()
}

// startCSV prepara a resposta para download de planilha. O BOM faz o Excel
// abrir os acentos corretamente.
func (s *Server) startCSV(w http.ResponseWriter, filename string) *csv.Writer {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", "attachment; filename=\""+filename+"\"")
	_, _ = w.Write([]byte("\xef\xbb\xbf"))

	writer := csv.NewWriter(w)
	// Ponto e vírgula é o separador que o Excel em português espera.
	writer.Comma = ';'
	return writer
}

func joinKeys(keys []string) string {
	result := ""
	for i, key := range keys {
		if i > 0 {
			result += " "
		}
		result += key
	}
	return result
}
