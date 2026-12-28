package web

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// perfBudget é o tempo que a especificação promete para as telas principais.
const perfBudget = 300 * time.Millisecond

// TestPerformance semeia um projeto grande (50 mil casos, por padrão) e mede
// as telas principais pelo HTTP, como o navegador faria. BATATA_PERF_CASES troca
// o tamanho, e BATATA_PERF_ONLY mede só as telas com esse texto no nome.
//
// Medir é lento, por isso só acontece com BATATA_PERF=1: use make perf. Sem ela,
// o teste semeia poucos casos e só confere se cada tela abre, para uma mudança
// no banco não quebrar a medição sem ninguém ver.
func TestPerformance(t *testing.T) {
	total, rounds := 100, 0
	if os.Getenv("BATATA_PERF") != "" {
		total, rounds = 50000, 5
	}
	if n, err := strconv.Atoi(os.Getenv("BATATA_PERF_CASES")); err == nil && n > 0 {
		total = n
	}

	svc, root, b, db := newSiteDB(t)
	project, err := svc.CreateProject(context.Background(), root, "LOJA", "Loja virtual", "")
	if err != nil {
		t.Fatal(err)
	}

	started := time.Now()
	seed := seedLarge(t, db, project.ID, root.ID, total)
	t.Logf("semeado em %s: %s", time.Since(started).Round(time.Millisecond), seed.counts)
	// BATATA_PERF_DB guarda uma cópia do banco semeado, para investigar uma
	// consulta lenta no sqlite3.
	if path := os.Getenv("BATATA_PERF_DB"); path != "" {
		os.Remove(path)
		if _, err := db.Exec("VACUUM INTO ?", path); err != nil {
			t.Fatal(err)
		}
	}

	b.login("root@batata.test", testPassword)

	p := "/projects/" + strconv.FormatInt(project.ID, 10)
	run := p + "/runs/" + id(seed.run)
	execution := run + "/executions/" + id(seed.execution)
	pages := []struct{ name, path string }{
		{"Início", "/"},
		{"Projetos", "/projects"},
		{"Projeto", p},
		{"Casos", p + "/cases"},
		{"Casos, última página", p + "/cases?page=100000"},
		{"Casos de uma suíte", p + "/cases?suite=" + id(seed.leafSuite)},
		{"Casos, busca por título", p + "/cases?q=cupom"},
		{"Casos, busca sem resultado", p + "/cases?q=nao-existe-nada"},
		{"Casos por tag", p + "/cases?tag=" + seed.tag},
		{"Casos por prioridade e status", p + "/cases?priority=high&status=ready"},
		{"Casos com arquivados", p + "/cases?archived=1"},
		{"Caso", p + "/cases/" + id(seed.caseID)},
		{"Caso, edição", p + "/cases/" + id(seed.draftCase) + "/versions/" + id(seed.draftVersion) + "/edit"},
		{"Caso novo", p + "/cases/new"},
		{"Importar casos", p + "/cases/import"},
		{"Planos", p + "/plans"},
		{"Plano", p + "/plans/" + id(seed.plan)},
		{"Plano novo", p + "/plans/new"},
		{"Runs", p + "/runs"},
		{"Run", run},
		{"Run nova", p + "/runs/new"},
		{"Execução", execution},
		{"Execução, resumo", execution + "/summary"},
		{"Bugs", p + "/bugs"},
		{"Bugs, última página", p + "/bugs?page=1000"},
		{"Bugs abertos", p + "/bugs?status=open"},
		{"Bugs, busca", p + "/bugs?q=cupom"},
		{"Bug", p + "/bugs/" + id(seed.bug)},
		{"Bug novo", p + "/bugs/new"},
		{"Relatórios", p + "/reports"},
		{"Relatórios, tudo", p + "/reports?period=all"},
		{"Documentação", p + "/docs"},
		{"Página da documentação", p + "/docs/" + id(seed.doc)},
		{"Histórico da página", p + "/docs/" + id(seed.doc) + "/history"},
		{"Mudanças no sistema", p + "/docs/changes"},
		{"Cobertura das regras", p + "/docs/rules"},
		{"Contas de teste", p + "/accounts"},
		{"Tags", p + "/tags"},
	}

	var report strings.Builder
	fmt.Fprintf(&report, "\n%-32s %9s %9s %8s\n", "tela", "mediana", "pior", "KB")
	for _, page := range pages {
		if !strings.Contains(page.name, os.Getenv("BATATA_PERF_ONLY")) {
			continue
		}
		median, worst, size := measure(t, b, page.path, rounds)
		mark := ""
		if median > perfBudget {
			mark = "  <- acima de " + perfBudget.String()
			t.Errorf("%s (%s) levou %s, acima de %s", page.name, page.path, median, perfBudget)
		}
		fmt.Fprintf(&report, "%-32s %9s %9s %8d%s\n", page.name, ms(median), ms(worst), size/1024, mark)
	}
	if rounds > 0 {
		t.Log(report.String())
	}
}

// measure abre a tela uma vez para aquecer e depois o número de vezes pedido,
// devolvendo a mediana, o pior tempo e o tamanho da resposta. Com zero, só
// confere se a tela abre.
func measure(t *testing.T, b *browser, path string, rounds int) (median, worst time.Duration, size int) {
	t.Helper()
	times := make([]time.Duration, 0, rounds)
	for i := range rounds + 1 {
		started := time.Now()
		res, err := b.http.Get(b.base + path)
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		body, _ := io.ReadAll(res.Body)
		res.Body.Close()
		elapsed := time.Since(started)
		if res.StatusCode != 200 {
			t.Fatalf("GET %s: status %d", path, res.StatusCode)
		}
		size = len(body)
		if i > 0 {
			times = append(times, elapsed)
		}
	}
	if len(times) == 0 {
		return 0, 0, size
	}
	slices.Sort(times)
	return times[len(times)/2], times[len(times)-1], size
}

func ms(d time.Duration) string { return fmt.Sprintf("%.1f ms", float64(d.Microseconds())/1000) }

func id(v int64) string { return strconv.FormatInt(v, 10) }

// largeSeed guarda o que as medições precisam encontrar no banco semeado.
type largeSeed struct {
	counts                  string
	leafSuite               int64
	caseID                  int64
	draftCase, draftVersion int64
	plan, run, execution    int64
	bug, doc                int64
	tag                     string
}

// seedLarge enche o projeto direto pelo SQL, numa transação só, porque passar
// pelo serviço levaria minutos. Os números imitam uma equipe que usa a
// ferramenta há um ano: suítes em três níveis, casos com passos e tags,
// planos, runs com três execuções cada, bugs e documentação.
func seedLarge(t *testing.T, db *sql.DB, projectID, rootID int64, total int) largeSeed {
	t.Helper()
	ctx := context.Background()
	rnd := rand.New(rand.NewPCG(42, 2026))
	now := time.Now().Unix()
	ago := func() int64 { return now - rnd.Int64N(365*24*3600) }
	pick := func(values ...string) string { return values[rnd.IntN(len(values))] }

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()

	exec := func(query string, args ...any) int64 {
		t.Helper()
		res, err := tx.ExecContext(ctx, query, args...)
		if err != nil {
			t.Fatalf("%s: %v", strings.Fields(query)[0:3], err)
		}
		id, _ := res.LastInsertId()
		return id
	}
	prepare := func(query string) func(args ...any) int64 {
		t.Helper()
		stmt, err := tx.PrepareContext(ctx, query)
		if err != nil {
			t.Fatalf("preparar %q: %v", query, err)
		}
		t.Cleanup(func() { stmt.Close() })
		return func(args ...any) int64 {
			t.Helper()
			res, err := stmt.ExecContext(ctx, args...)
			if err != nil {
				t.Fatalf("%q: %v", query, err)
			}
			id, _ := res.LastInsertId()
			return id
		}
	}

	var seed largeSeed

	// Pessoas da equipe, todas com o perfil de QA no projeto.
	users := []int64{rootID}
	for i := range 10 {
		user := exec(`INSERT INTO users (email, name, password_hash, created_at, updated_at) VALUES (?, ?, 'x', ?, ?)`,
			fmt.Sprintf("pessoa%d@loja.test", i), fmt.Sprintf("Pessoa %d", i), now, now)
		exec(`INSERT INTO project_members (project_id, user_id, profile_id, created_at)
			VALUES (?, ?, (SELECT id FROM profiles WHERE name = 'QA'), ?)`, projectID, user, now)
		users = append(users, user)
	}
	someone := func() int64 { return users[rnd.IntN(len(users))] }

	var types []int64
	for _, name := range []string{"Funcional", "Regressão", "Smoke", "End-to-end"} {
		var typeID int64
		if err := tx.QueryRowContext(ctx, `SELECT id FROM case_types WHERE lower(name) = lower(?)`, name).Scan(&typeID); err != nil {
			typeID = exec(`INSERT INTO case_types (name, created_at, updated_at) VALUES (?, ?, ?)`, name, now, now)
		}
		types = append(types, typeID)
	}

	// Suítes: 20 áreas, 10 módulos em cada e 5 fluxos em cada módulo. Com poucos
	// casos, bastam um módulo e um fluxo.
	modules, flows := 10, 5
	if total < 1000 {
		modules, flows = 1, 1
	}
	areas := []string{"Checkout", "Carrinho", "Catálogo", "Conta", "Pagamentos", "Frete", "Cupons", "Busca",
		"Pedidos", "Devoluções", "Estoque", "Avaliações", "Favoritos", "Notificações", "Login", "Cadastro",
		"Administração", "Relatórios", "Integrações", "Aplicativo"}
	suite := prepare(`INSERT INTO suites (project_id, parent_id, name, position, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`)
	var leaves []int64
	for a, area := range areas {
		top := suite(projectID, nil, area, a, now, now)
		for m := range modules {
			module := suite(projectID, top, fmt.Sprintf("%s · módulo %d", area, m+1), m, now, now)
			for f := range flows {
				leaves = append(leaves, suite(projectID, module, fmt.Sprintf("Fluxo %d", f+1), f, now, now))
			}
		}
	}
	seed.leafSuite = leaves[0]

	words := []string{"checkout", "pix", "boleto", "cartao", "cupom", "frete", "estoque", "login", "cadastro",
		"carrinho", "busca", "pedido", "devolucao", "mobile", "api", "regressao", "smoke", "admin", "email", "nota"}
	tags := make([]string, 0, 120)
	for i := range 120 {
		tags = append(tags, fmt.Sprintf("%s-%d", words[i%len(words)], i/len(words)))
	}
	seed.tag = tags[3]

	insertCase := prepare(`INSERT INTO test_cases (project_id, suite_id, seq, position, archived_at, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)`)
	insertVersion := prepare(`INSERT INTO case_versions (case_id, version, status, title, description, preconditions, test_data,
		priority, type_id, automated, created_by, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`)
	insertStep := prepare(`INSERT INTO case_steps (version_id, position, action, expected) VALUES (?, ?, ?, ?)`)
	insertTag := prepare(`INSERT OR IGNORE INTO case_tags (version_id, tag) VALUES (?, ?)`)

	type pinned struct{ caseID, versionID int64 }
	ready := make([]pinned, 0, total)
	versions := 0
	newVersion := func(caseID, number int64, status string, created int64) int64 {
		title := fmt.Sprintf("%s: %s %s com %s", pick(areas...), pick("Comprar", "Pagar", "Cancelar", "Editar", "Consultar"),
			pick("pedido", "produto", "assinatura", "endereço"), pick("cupom", "Pix", "boleto", "cartão", "frete grátis"))
		versionID := insertVersion(caseID, number, status, title,
			"Confere o comportamento descrito na documentação da área.",
			"Pessoa logada com um endereço cadastrado.", "Produto em estoque, CEP 01001-000.",
			pick("low", "medium", "medium", "high", "critical"), types[rnd.IntN(len(types))], rnd.IntN(10) < 3,
			someone(), created, created)
		for step := range 4 {
			insertStep(versionID, step, fmt.Sprintf("Passo %d: abrir a tela e preencher os campos.", step+1),
				"A tela mostra a mensagem de sucesso.")
		}
		insertTag(versionID, tags[rnd.IntN(len(tags))])
		insertTag(versionID, tags[rnd.IntN(len(tags))])
		// Um caso em cada cinco testa uma das regras da documentação.
		if rnd.IntN(5) == 0 {
			module := fmt.Sprintf("area-%d", rnd.IntN(20*9))
			insertTag(versionID, module)
			insertTag(versionID, fmt.Sprintf("%s:rn-%02d", module, rnd.IntN(6)+1))
		}
		versions++
		return versionID
	}
	for i := range total {
		created := ago()
		var archived any
		if rnd.IntN(50) == 0 {
			archived = now
		}
		caseID := insertCase(projectID, leaves[i%len(leaves)], i+1, i/len(leaves), archived, created, created)
		status := "ready"
		if rnd.IntN(20) == 0 {
			status = "draft"
		}
		versionID := newVersion(caseID, 1, status, created)
		if status == "ready" {
			ready = append(ready, pinned{caseID, versionID})
			if rnd.IntN(10) == 0 {
				draft := newVersion(caseID, 2, "draft", created+3600)
				if seed.draftCase == 0 {
					seed.draftCase, seed.draftVersion = caseID, draft
				}
			}
		}
	}
	seed.caseID = ready[len(ready)/2].caseID

	// Contas de teste usadas por alguns casos.
	var accounts []int64
	for i := range 10 {
		accounts = append(accounts, exec(`INSERT INTO test_accounts (project_id, name, login, password, created_at, updated_at) VALUES (?, ?, ?, 'senha', ?, ?)`,
			projectID, fmt.Sprintf("Cliente %d", i+1), fmt.Sprintf("cliente%d@loja.test", i+1), now, now))
	}
	caseAccount := prepare(`INSERT OR IGNORE INTO case_accounts (version_id, account_id) VALUES (?, ?)`)
	for i := 0; i < len(ready); i += 20 {
		caseAccount(ready[i].versionID, accounts[rnd.IntN(len(accounts))])
	}

	// Planos de 500 casos cada.
	planItem := prepare(`INSERT OR IGNORE INTO test_plan_items (plan_id, case_id, version_id, position) VALUES (?, ?, ?, ?)`)
	for i := range 20 {
		plan := exec(`INSERT INTO test_plans (project_id, name, description, created_at, updated_at) VALUES (?, ?, '', ?, ?)`,
			projectID, fmt.Sprintf("Plano %d: %s", i+1, areas[i%len(areas)]), now, now)
		for pos := range min(500, len(ready)) {
			item := ready[rnd.IntN(len(ready))]
			planItem(plan, item.caseID, item.versionID, pos)
		}
		seed.plan = plan
	}

	// Runs de até mil casos, cada uma com duas execuções fechadas e uma aberta.
	runCase := prepare(`INSERT INTO run_cases (run_id, case_id, version_id, position) VALUES (?, ?, ?, ?)`)
	execution := prepare(`INSERT INTO executions (run_id, number, status, build, created_by, closed_at, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`)
	result := prepare(`INSERT INTO execution_results (execution_id, case_id, version_id, position, status, comment, assignee_id, executed_by, executed_at, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, '', ?, ?, ?, ?, ?)`)
	results := 0
	var closedExecutions []int64
	executionCases := map[int64][]pinned{}
	runs := min(30, total/20)
	for r := range runs {
		created := now - int64(runs-r)*7*24*3600
		run := exec(`INSERT INTO runs (project_id, name, environment, build, created_by, created_at, updated_at) VALUES (?, ?, 'homologação', ?, ?, ?, ?)`,
			projectID, fmt.Sprintf("Regressão semana %d", r+1), fmt.Sprintf("1.%d.0", r), rootID, created, created)
		size := min(1000, len(ready))
		first := (r * size) % len(ready)
		chosen := make([]pinned, 0, size)
		for pos := range size {
			item := ready[(first+pos)%len(ready)]
			runCase(run, item.caseID, item.versionID, pos)
			chosen = append(chosen, item)
		}
		for number := 1; number <= 3; number++ {
			status, closed := "closed", any(created+int64(number)*24*3600)
			if number == 3 {
				status, closed = "open", nil
			}
			executionID := execution(run, number, status, fmt.Sprintf("1.%d.%d", r, number), rootID, closed, created, created)
			for pos, item := range chosen {
				state := pick("passed", "passed", "passed", "passed", "passed", "passed", "passed", "failed", "blocked", "skipped", "not_run")
				if number == 3 && rnd.IntN(10) < 4 {
					state = "not_run"
				}
				var executedBy, executedAt any
				if state != "not_run" {
					executedBy, executedAt = someone(), created+3600
				}
				result(executionID, item.caseID, item.versionID, pos, state, someone(), executedBy, executedAt, created, created)
				results++
			}
			if status == "closed" {
				closedExecutions = append(closedExecutions, executionID)
				executionCases[executionID] = chosen
			}
			seed.run, seed.execution = run, executionID
		}
	}

	// Bugs: parte nasce de uma execução, parte é aberta à mão.
	insertBug := prepare(`INSERT INTO bugs (project_id, seq, title, description, steps, actual, expected, severity, status,
		environment, case_id, execution_id, reporter_id, assignee_id, found_version, fixed_version, created_at, updated_at)
		VALUES (?, ?, ?, 'Aconteceu durante a regressão.', '1. Abrir o carrinho', 'Erro 500', 'Pedido criado', ?, ?, 'homologação', ?, ?, ?, ?, ?, ?, ?, ?)`)
	bugTag := prepare(`INSERT OR IGNORE INTO bug_tags (bug_id, tag) VALUES (?, ?)`)
	bugEvent := prepare(`INSERT INTO bug_events (bug_id, user_id, from_status, to_status, created_at) VALUES (?, ?, ?, ?, ?)`)
	bugs := min(3000, total)
	for i := range bugs {
		created := ago()
		status := pick("open", "open", "in_progress", "resolved", "closed", "closed", "not_a_bug")
		var caseID, executionID any
		found := ""
		if rnd.IntN(10) < 4 && len(closedExecutions) > 0 {
			executionRef := closedExecutions[rnd.IntN(len(closedExecutions))]
			chosen := executionCases[executionRef]
			caseID, executionID = chosen[rnd.IntN(len(chosen))].caseID, executionRef
			found = "1.0.1"
		}
		fixed := ""
		if status == "resolved" || status == "closed" {
			fixed = "1.0.2"
		}
		bug := insertBug(projectID, i+1, fmt.Sprintf("Erro ao pagar com %s no %s", pick("cupom", "Pix", "boleto", "cartão"), pick(areas...)),
			pick("low", "medium", "high", "critical"), status, caseID, executionID, someone(), someone(), found, fixed, created, created)
		bugTag(bug, tags[rnd.IntN(len(tags))])
		bugEvent(bug, someone(), "", "open", created)
		if status != "open" {
			bugEvent(bug, someone(), "open", status, created+3600)
		}
		seed.bug = bug
	}

	// Documentação: 20 áreas com 9 páginas cada, três versões por página.
	page := prepare(`INSERT INTO doc_pages (project_id, parent_id, title, body, position, version, created_at, updated_at) VALUES (?, ?, ?, ?, ?, 3, ?, ?)`)
	docVersion := prepare(`INSERT INTO doc_versions (page_id, number, base, title, body, tags, note, author_id, behavior, system_version, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`)
	docTag := prepare(`INSERT OR IGNORE INTO doc_tags (page_id, tag) VALUES (?, ?)`)
	pages := 0
	for a, area := range areas {
		parent := page(projectID, nil, area, docBody(area, 0), a, now, now)
		pages++
		for c := range 9 {
			title := fmt.Sprintf("%s · regra %d", area, c+1)
			tag := tags[rnd.IntN(len(tags))]
			body := docBody(title, 2)
			pageID := page(projectID, parent, title, body, c, now, now)
			docTag(pageID, tag)
			docTag(pageID, fmt.Sprintf("area-%d", a*9+c))
			for number := 1; number <= 3; number++ {
				behavior, version := number == 3, ""
				if behavior {
					version = fmt.Sprintf("1.%d.0", a)
				}
				docVersion(pageID, number, number-1, title, docBody(title, number-1), tag, "Ajuste do texto", someone(),
					behavior, version, ago())
			}
			seed.doc = pageID
			pages++
		}
	}

	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	seed.counts = fmt.Sprintf("%d casos, %d versões, %d suítes, %d resultados, %d bugs, %d páginas",
		total, versions, len(areas)*(1+modules)+len(leaves), results, bugs, pages)
	return seed
}

// docBody escreve uma página parecida com as de verdade: texto, uma lista de
// regras e uma tabela.
func docBody(title string, revision int) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "# %s\n\nComo esta parte da loja funciona hoje.\n\n## Regras\n\n", title)
	for rule := 1; rule <= 6; rule++ {
		fmt.Fprintf(&sb, "- **RN-%02d** O cliente só segue quando a condição %d é atendida (revisão %d).\n", rule, rule, revision)
	}
	sb.WriteString("\n## Valores\n\n| Faixa | Desconto |\n| --- | --- |\n| até R$ 100 | 5% |\n| acima de R$ 100 | 10% |\n")
	for paragraph := range 8 {
		fmt.Fprintf(&sb, "\nParágrafo %d com detalhes do fluxo, mensagens de erro e casos de borda.\n", paragraph+1)
	}
	return sb.String()
}
