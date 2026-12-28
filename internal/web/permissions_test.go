package web

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"fmt"
	"io"
	"maps"
	"mime/multipart"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/service"
)

var (
	// ownRoutes não pedem permissão: entrar no sistema e cuidar da própria conta.
	ownRoutes = regexp.MustCompile(`^/(setup|login|logout|forgot-password|reset-password|account|static)(/|$)`)
	// openRoutes são as leituras que não mostram nada de um projeto alheio.
	openRoutes = regexp.MustCompile(`^(/|/logo|/healthz|/projects/|/api/docs|/api/v1/(me|projects|openapi\.json))$`)
	// gatedReads são as que pedem permissão até de quem participa do projeto: os
	// formulários, os relatórios e o que só o Root ou quem gerencia o projeto vê.
	gatedReads = regexp.MustCompile(`/(new|edit|import|webhooks|reports|reports/export\.csv)$|^/(users|profiles|organization|case-types)(/|$)`)
)

// Toda rota confere a permissão, inclusive as que ainda vão nascer. Quem está no
// projeto sem permissão nenhuma é recusado em tudo que muda alguma coisa, e quem não
// participa dele, também no que só mostra. Vale para as telas e para a API, e o banco
// fica como estava.
func TestEveryRouteChecksPermission(t *testing.T) {
	ctx := context.Background()
	svc, root, b, db := newSiteDB(t)
	project, _ := demo(t, svc, root)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	_, err := svc.AttachToBug(ctx, root, 1, strings.NewReader("imagem"), "tela.png", "")
	must(err)
	_, err = svc.AttachToResult(ctx, root, 1, 1, strings.NewReader("imagem"), "tela.png", "")
	must(err)
	_, err = svc.AttachToDocs(ctx, root, project.ID, strings.NewReader("imagem"), "tela.png", "image/png")
	must(err)
	_, err = svc.CreateWebhook(ctx, root, project.ID, "https://exemplo.test/aviso", "", domain.WebhookEvents)
	must(err)
	_, err = svc.CreateCaseType(ctx, root, "Carga")
	must(err)
	_, err = svc.Store().CreateProfile(ctx, "Visita", nil, time.Now())
	must(err)

	routes := realRoutes(t, b.routes, map[string]string{
		"projectID": fmt.Sprint(project.ID), "suiteID": firstID(t, db, "suites"), "caseID": firstID(t, db, "test_cases"),
		"versionID": firstID(t, db, "case_versions"), "planID": firstID(t, db, "test_plans"), "runID": firstID(t, db, "runs"),
		"executionID": firstID(t, db, "executions"), "bugID": firstID(t, db, "bugs"), "docID": firstID(t, db, "doc_pages"), "number": "1",
		"accountID": firstID(t, db, "test_accounts"), "webhookID": firstID(t, db, "webhooks"), "attachmentID": firstID(t, db, "attachments"),
		"userID": fmt.Sprint(root.ID), "profileID": firstID(t, db, "profiles"), "typeID": firstID(t, db, "case_types"), "tokenID": "1",
		"projectKey": "APP", "caseKey": "APP-1", "bugKey": "APP-B1",
	})
	routes = append(routes, "POST /attachments/2/delete", "POST /attachments/3/delete")

	outsider, temp, err := svc.CreateUser(ctx, root, service.CreateUserInput{Name: "De fora", Email: "fora@batata.test"})
	must(err)
	must(svc.ChangePassword(ctx, outsider.ID, temp, testPassword))
	visitor := b.enter(svc, root, project.ID, "Visita")

	for _, person := range []domain.User{visitor, outsider} {
		b.login(person.Email, testPassword)
		_, token, err := svc.CreateAPIToken(ctx, person, "Agente")
		must(err)
		before := snapshot(t, db)

		for _, route := range routes {
			method, path, _ := strings.Cut(route, " ")
			apiPath, isAPI := strings.CutPrefix(path, "/api/v1")
			reads, insider := method == http.MethodGet, person.ID == visitor.ID
			if ownRoutes.MatchString(path) || (reads && insider && !gatedReads.MatchString(path)) || (reads && openRoutes.MatchString(path)) {
				continue
			}
			var status int
			switch {
			case isAPI:
				status = b.callAPI(token, method, apiPath)
			case reads:
				status, _ = b.get(path)
			default:
				status, _ = b.upload("/account", path, anyForm(project.ID, root.ID), "file", map[string][]byte{"casos.csv": []byte("titulo,passos\nCaso,Abrir")})
			}
			// Para quem está no projeto, um 404 seria o teste que errou o endereço.
			if status != http.StatusForbidden && (insider || status != http.StatusNotFound) {
				t.Errorf("%s em %s: esperada uma recusa, veio %d", person.Name, route, status)
			}
		}

		after := snapshot(t, db)
		for _, table := range slices.Sorted(maps.Keys(after)) {
			if after[table] != before[table] {
				t.Errorf("%s mudou a tabela %s", person.Name, table)
			}
		}
	}
}

// anyForm tem todos os campos que as telas enviam, com valores aceitos: sem eles, a
// rota reclamaria do formulário antes de chegar à permissão.
func anyForm(projectID, userID int64) url.Values {
	return url.Values{
		"name": {"login"}, "title": {"Título"}, "description": {"Texto"}, "body": {"Texto"}, "note": {"Motivo"}, "comment": {"Texto"},
		"key": {"NOVA"}, "email": {"nova@batata.test"}, "login": {"nova"}, "url": {"https://exemplo.test/outro"}, "tag": {"login"}, "tags": {"login"},
		"suite_id": {"1"}, "case_id": {"1"}, "case_ids": {"1"}, "plan_id": {"1"}, "type_id": {"1"}, "version_id": {"1"}, "profile_id": {"1"},
		"user_id": {fmt.Sprint(userID)}, "assignee_id": {fmt.Sprint(userID)}, "project_id": {fmt.Sprint(projectID)},
		"action": {"archive"}, "direction": {"up"}, "status": {"closed"}, "severity": {"high"}, "priority": {"high"}, "active": {"1"}, "require": {"1"},
		"step_action": {"Abrir"}, "step_expected": {"Abre"}, "permissions": {"cases.manage"}, "events": {"bug.created"}, "base": {"2"}, "proposal": {"1"},
		"content": {"titulo,passos\nCaso,Abrir"},
	}
}

// callAPI chama um endpoint com um corpo vazio, ou com um arquivo quando é de anexo.
func (b *browser) callAPI(token, method, path string) int {
	b.t.Helper()
	var body bytes.Buffer
	contentType := "application/json"
	if strings.HasSuffix(path, "/attachments") {
		writer := multipart.NewWriter(&body)
		part, _ := writer.CreateFormFile("file", "tela.png")
		_, _ = part.Write([]byte("imagem"))
		writer.Close()
		contentType = writer.FormDataContentType()
	} else {
		body.WriteString("{}")
	}
	req, _ := http.NewRequest(method, b.base+"/api/v1"+path, &body)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", contentType)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		b.t.Fatal(err)
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, res.Body)
	return res.StatusCode
}

// realRoutes lista as rotas do servidor com um endereço de verdade no lugar de cada
// parâmetro, como "POST /projects/1/bugs/1/delete".
func realRoutes(t *testing.T, routes chi.Routes, values map[string]string) []string {
	t.Helper()
	var out []string
	param := regexp.MustCompile(`\{(\w+)\}`)
	err := chi.Walk(routes, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		out = append(out, method+" "+param.ReplaceAllStringFunc(route, func(name string) string {
			value := values[strings.Trim(name, "{}")]
			if value == "" {
				t.Errorf("%s: falta um valor para %s", route, name)
			}
			return value
		}))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func firstID(t *testing.T, db *sql.DB, table string) string {
	t.Helper()
	var id int64
	if err := db.QueryRow("SELECT min(id) FROM " + table).Scan(&id); err != nil {
		t.Fatalf("%s: %v", table, err)
	}
	return fmt.Sprint(id)
}

// snapshot resume o conteúdo de cada tabela, menos as que mudam só de alguém entrar
// ou usar um token.
func snapshot(t *testing.T, db *sql.DB) map[string]string {
	t.Helper()
	read := func(query string) (rows [][]any) {
		result, err := db.Query(query)
		if err != nil {
			t.Fatal(err)
		}
		defer result.Close()
		columns, _ := result.Columns()
		for result.Next() {
			row := make([]any, len(columns))
			for i := range row {
				row[i] = new(any)
			}
			if err := result.Scan(row...); err != nil {
				t.Fatal(err)
			}
			for i := range row {
				row[i] = *row[i].(*any)
			}
			rows = append(rows, row)
		}
		return rows
	}

	out := map[string]string{}
	for _, table := range read("SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%' AND name NOT IN ('sessions', 'login_attempts', 'api_tokens')") {
		name := fmt.Sprint(table[0])
		out[name] = fmt.Sprintf("%x", sha256.Sum256(fmt.Append(nil, read("SELECT * FROM "+name))))
	}
	return out
}
