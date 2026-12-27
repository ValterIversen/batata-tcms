package service

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/valteriversen/batata-tcms/internal/domain"
)

const (
	// MaxSheetBytes é o tamanho máximo do arquivo importado.
	MaxSheetBytes = 5 << 20
	// maxSheetCases mantém a prévia e a importação dentro de um tempo razoável.
	maxSheetCases = 5000
)

// sheetColumns traduz o cabeçalho da planilha, já sem acento e em minúsculas,
// para o campo do caso.
var sheetColumns = map[string]string{
	"titulo": "title", "title": "title", "nome": "title", "name": "title", "caso de teste": "title", "test case": "title",
	"suite": "suite", "pasta": "suite", "folder": "suite", "section": "suite",
	"descricao": "description", "description": "description", "objetivo": "description", "summary": "description",
	"pre-condicoes": "preconditions", "precondicoes": "preconditions", "pre-requisitos": "preconditions", "preconditions": "preconditions",
	"dados de teste": "test_data", "dados": "test_data", "test data": "test_data",
	"prioridade": "priority", "importancia": "priority", "priority": "priority", "importance": "priority",
	"tipo": "type", "type": "type",
	"automatizado": "automated", "automated": "automated",
	"tags": "tags", "modulo": "tags", "module": "tags",
	"contas de teste": "accounts", "contas": "accounts", "test accounts": "accounts", "accounts": "accounts",
	"passos": "steps", "passo": "steps", "acao": "steps", "steps": "steps", "step": "steps", "action": "steps",
	"resultado esperado": "expected", "resultados esperados": "expected", "esperado": "expected",
	"expected result": "expected", "expected results": "expected", "expected": "expected",
}

var sheetPriorities = map[string]domain.Priority{
	"": domain.PriorityMedium, "baixa": domain.PriorityLow, "media": domain.PriorityMedium, "alta": domain.PriorityHigh, "critica": domain.PriorityCritical,
	"low": domain.PriorityLow, "medium": domain.PriorityMedium, "high": domain.PriorityHigh, "critical": domain.PriorityCritical,
}

var sheetBooleans = map[string]bool{
	"": false, "nao": false, "n": false, "no": false, "false": false, "falso": false, "0": false, "manual": false,
	"sim": true, "s": true, "yes": true, "y": true, "true": true, "verdadeiro": true, "1": true, "x": true, "automatizado": true, "automated": true,
}

// SheetCase é um caso lido da planilha.
type SheetCase struct {
	// Line é a linha da planilha em que o caso começa, como no Excel: uma quebra
	// dentro da célula não conta.
	Line int
	CaseDraft
	// Existing marca o título que já está na suíte, que não será criado de novo.
	Existing bool
}

// SheetProblem é algo que impede a importação, com a linha para corrigir.
type SheetProblem struct {
	Line  int
	Field string
	Key   string
}

// CaseSheet é a prévia da importação.
type CaseSheet struct {
	Cases []SheetCase
	// NewSuites são as suítes que a importação vai criar.
	NewSuites []string
	// Ignored são as colunas que não dizem respeito a nenhum campo.
	Ignored  []string
	Problems []SheetProblem
	// TestLink só vem quando o arquivo é dele.
	TestLink *TestLinkNotes
}

// NewCases é quantos casos a importação vai criar.
func (sheet CaseSheet) NewCases() int {
	total := 0
	for _, row := range sheet.Cases {
		if !row.Existing {
			total++
		}
	}
	return total
}

// PreviewCaseSheet lê a planilha e diz o que a importação faria, sem gravar
// nada. Casos sem suíte vão para defaultSuite.
func (s *Services) PreviewCaseSheet(ctx context.Context, actor domain.User, projectID int64, content []byte, defaultSuite string) (CaseSheet, error) {
	if err := s.require(ctx, actor, projectID, domain.ManageCases); err != nil {
		return CaseSheet{}, err
	}
	sheet, err := readCaseSheet(content)
	if err != nil {
		return CaseSheet{}, err
	}

	lookup, err := s.newCaseLookup(ctx, projectID)
	if err != nil {
		return CaseSheet{}, err
	}

	seen := map[string]bool{}
	created := map[string]bool{}
	for i := range sheet.Cases {
		row := &sheet.Cases[i]
		if len(row.Suite) == 0 {
			row.Suite = []string{defaultSuite}
		}

		if _, err := lookup.resolve(row.CaseDraft); err != nil {
			var verr *domain.ValidationError
			if !errors.As(err, &verr) {
				return CaseSheet{}, err
			}
			for field, key := range verr.Fields {
				sheet.Problems = append(sheet.Problems, SheetProblem{Line: row.Line, Field: field, Key: key})
			}
		}

		path := strings.Join(row.Suite, " / ")
		suite, title := strings.ToLower(path), strings.ToLower(strings.TrimSpace(row.Title))
		if suiteID, ok := lookup.suites[suite]; ok {
			titles, err := s.suiteTitles(ctx, projectID, lookup, suiteID)
			if err != nil {
				return CaseSheet{}, err
			}
			_, row.Existing = titles[title]
		} else if !created[suite] {
			created[suite] = true
			sheet.NewSuites = append(sheet.NewSuites, path)
		}
		// Repetido dentro do próprio arquivo também conta como existente.
		row.Existing = row.Existing || seen[suite+"\n"+title]
		seen[suite+"\n"+title] = true
	}

	slices.SortFunc(sheet.Problems, func(a, b SheetProblem) int {
		if a.Line != b.Line {
			return a.Line - b.Line
		}
		return strings.Compare(a.Field, b.Field)
	})
	return sheet, nil
}

// ImportCaseSheet cria os casos da planilha em rascunho e devolve quantos
// entraram. Com algum problema na planilha, nada entra.
func (s *Services) ImportCaseSheet(ctx context.Context, actor domain.User, projectID int64, content []byte, defaultSuite string) (int, error) {
	sheet, err := s.PreviewCaseSheet(ctx, actor, projectID, content, defaultSuite)
	if err != nil {
		return 0, err
	}
	if len(sheet.Problems) > 0 {
		return 0, sheetError("err.sheet_problems")
	}

	drafts := make([]CaseDraft, 0, len(sheet.Cases))
	for _, row := range sheet.Cases {
		drafts = append(drafts, row.CaseDraft)
	}
	results, err := s.CreateCases(ctx, actor, projectID, drafts)
	if err != nil {
		return 0, err
	}
	created := 0
	for _, result := range results {
		if !result.Existing {
			created++
		}
	}
	return created, nil
}

func sheetError(key string) error {
	v := &domain.ValidationError{}
	v.Add("file", key)
	return v
}

// readCaseSheet entende o arquivo sem consultar o banco. Uma planilha nunca
// começa com "<": aí é o XML do TestLink.
func readCaseSheet(content []byte) (CaseSheet, error) {
	if len(content) > MaxSheetBytes {
		return CaseSheet{}, sheetError("err.sheet_too_large")
	}
	text := DecodeSheet(content)
	if strings.HasPrefix(strings.TrimSpace(text), "<") {
		return readTestLink(text)
	}
	return readCSV(text)
}

func readCSV(text string) (CaseSheet, error) {
	reader := csv.NewReader(strings.NewReader(text))
	reader.Comma = sheetSeparator(text)
	reader.FieldsPerRecord = -1
	reader.LazyQuotes = true

	header, err := reader.Read()
	if err != nil {
		return CaseSheet{}, sheetError("err.sheet_unreadable")
	}
	sheet := CaseSheet{}
	fields := make([]string, len(header))
	for i, name := range header {
		fields[i] = sheetColumns[foldHeader(name)]
		if fields[i] == "" && strings.TrimSpace(name) != "" {
			sheet.Ignored = append(sheet.Ignored, strings.TrimSpace(name))
		}
	}
	if !slices.Contains(fields, "title") {
		return CaseSheet{}, sheetError("err.sheet_no_title")
	}

	for line := 2; ; line++ {
		record, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return CaseSheet{}, sheetError("err.sheet_unreadable")
		}

		cells := map[string]string{}
		for i, value := range record {
			if i < len(fields) && fields[i] != "" && strings.TrimSpace(value) != "" {
				cells[fields[i]] = strings.TrimSpace(value)
			}
		}
		if len(cells) == 0 {
			continue
		}

		if len(sheet.Cases) > 0 {
			if last := &sheet.Cases[len(sheet.Cases)-1]; last.continues(cells) {
				last.addSteps(&sheet, line, cells)
				continue
			}
		}
		if len(sheet.Cases) == maxSheetCases {
			return CaseSheet{}, sheetError("err.sheet_too_many")
		}
		sheet.Cases = append(sheet.Cases, sheet.newCase(line, cells))
		sheet.Cases[len(sheet.Cases)-1].addSteps(&sheet, line, cells)
	}

	if len(sheet.Cases) == 0 {
		return CaseSheet{}, sheetError("err.sheet_empty")
	}
	return sheet, nil
}

func (sheet *CaseSheet) newCase(line int, cells map[string]string) SheetCase {
	priority, ok := sheetPriorities[fold(cells["priority"])]
	if !ok {
		sheet.Problems = append(sheet.Problems, SheetProblem{Line: line, Field: "priority", Key: "err.sheet_option"})
		priority = domain.PriorityMedium
	}
	automated, ok := sheetBooleans[fold(cells["automated"])]
	if !ok {
		sheet.Problems = append(sheet.Problems, SheetProblem{Line: line, Field: "automated", Key: "err.sheet_option"})
	}

	row := SheetCase{Line: line, CaseDraft: CaseDraft{
		CaseInput: CaseInput{
			Title:         cells["title"],
			Description:   cells["description"],
			Preconditions: cells["preconditions"],
			TestData:      cells["test_data"],
			Priority:      priority,
			Automated:     automated,
			Tags:          strings.NewReplacer(";", ",", "\n", ",").Replace(cells["tags"]),
		},
		Suite: domain.SuitePath(cells["suite"]),
		Type:  cells["type"],
	}}
	for _, name := range strings.FieldsFunc(cells["accounts"], func(r rune) bool { return r == ',' || r == ';' || r == '\n' }) {
		if name = strings.TrimSpace(name); name != "" {
			row.Accounts = append(row.Accounts, name)
		}
	}
	return row
}

// continues diz se a linha é mais um passo do caso de cima: ou vem sem título, ou
// repete o título, como fazem algumas ferramentas ao exportar.
func (row *SheetCase) continues(cells map[string]string) bool {
	if cells["title"] == "" {
		return true
	}
	return strings.EqualFold(cells["title"], row.Title) && (cells["suite"] == "" || slices.EqualFunc(domain.SuitePath(cells["suite"]), row.Suite, strings.EqualFold))
}

// addSteps junta os passos de uma linha aos do caso.
func (row *SheetCase) addSteps(sheet *CaseSheet, line int, cells map[string]string) {
	actions := splitSteps(cells["steps"], false)
	// Com as ações numeradas, o primeiro resultado pode ser o do passo 2.
	numbered := len(actions) > 0 && actions[0].number > 0
	steps, ok := pairSteps(actions, splitSteps(cells["expected"], numbered))
	if !ok {
		sheet.Problems = append(sheet.Problems, SheetProblem{Line: line, Field: "expected", Key: "err.sheet_steps"})
	}
	row.Steps = append(row.Steps, steps...)
}

// sheetStep é um passo da célula, com o número que veio escrito, se houver.
type sheetStep struct {
	number int
	text   string
}

var stepNumber = regexp.MustCompile(`^(\d{1,3})\s*[.)\-:]\s*(.*)$`)

// splitSteps separa os passos de uma célula, um por linha. Se eles estiverem
// numerados, uma linha sem número continua o passo de cima. Sem saber se a lista
// é numerada, ela só conta como tal se começar do 1: "3. andar" também é texto.
func splitSteps(cell string, numbered bool) []sheetStep {
	var steps []sheetStep
	for _, line := range strings.Split(cell, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		match := stepNumber.FindStringSubmatch(line)
		if match != nil && (numbered || (len(steps) == 0 && match[1] == "1")) {
			number, _ := strconv.Atoi(match[1])
			numbered = true
			steps = append(steps, sheetStep{number: number, text: match[2]})
			continue
		}
		if numbered && len(steps) > 0 {
			steps[len(steps)-1].text += "\n" + line
			continue
		}
		steps = append(steps, sheetStep{text: line})
	}
	return steps
}

// pairSteps casa cada ação com o seu resultado: pelo número, pela ordem quando
// as quantidades batem, ou no último passo quando há um resultado só.
func pairSteps(actions, results []sheetStep) ([]domain.Step, bool) {
	steps := make([]domain.Step, 0, len(actions))
	for _, action := range actions {
		steps = append(steps, domain.Step{Action: action.text})
	}

	switch {
	case len(results) == 0:
		return steps, true
	case len(actions) == 0:
		return steps, false
	case len(results) == len(actions):
		for i, result := range results {
			steps[i].Expected = result.text
		}
		return steps, true
	case len(results) == 1 && results[0].number == 0:
		steps[len(steps)-1].Expected = results[0].text
		return steps, true
	}

	for _, result := range results {
		i := slices.IndexFunc(actions, func(action sheetStep) bool { return action.number != 0 && action.number == result.number })
		if i < 0 {
			return steps, false
		}
		steps[i].Expected = result.text
	}
	return steps, true
}

// sheetSeparator descobre o separador pelo cabeçalho: o Excel em português usa
// ponto e vírgula.
func sheetSeparator(text string) rune {
	header, _, _ := strings.Cut(text, "\n")
	best, count := ',', strings.Count(header, ",")
	for _, separator := range []rune{';', '\t'} {
		if n := strings.Count(header, string(separator)); n > count {
			best, count = separator, n
		}
	}
	return best
}

// windows1252 são os caracteres de 0x80 a 0x9F, que diferem do Unicode.
var windows1252 = []rune("€\u0081‚ƒ„…†‡ˆ‰Š‹Œ\u008dŽ\u008f\u0090‘’“”•–—˜™š›œ\u009džŸ")

// DecodeSheet devolve o texto em UTF-8. O Excel em português ainda salva CSV na
// codificação antiga do Windows.
func DecodeSheet(content []byte) string {
	content = bytes.TrimPrefix(content, []byte("\xef\xbb\xbf"))
	if mostlyUTF8(content) {
		return strings.ReplaceAll(strings.ToValidUTF8(string(content), "\uFFFD"), "\r\n", "\n")
	}
	var text strings.Builder
	for _, b := range content {
		if b >= 0x80 && b <= 0x9f {
			text.WriteRune(windows1252[b-0x80])
			continue
		}
		text.WriteRune(rune(b))
	}
	return strings.ReplaceAll(text.String(), "\r\n", "\n")
}

// mostlyUTF8 aceita um byte estragado no meio de um arquivo em UTF-8: sem isso,
// ele faria todos os acentos do arquivo saírem errados. Na codificação do
// Windows quase nenhum acento forma um caractere válido.
func mostlyUTF8(content []byte) bool {
	valid, broken := 0, 0
	for len(content) > 0 {
		r, size := utf8.DecodeRune(content)
		switch {
		case r == utf8.RuneError && size == 1:
			broken++
		case size > 1:
			valid++
		}
		content = content[size:]
	}
	return broken == 0 || valid > broken
}

// fold compara nomes escritos à mão: sem acento, sem maiúsculas e sem espaço
// sobrando.
func fold(value string) string { return domain.Fold(strings.TrimSpace(value)) }

// foldHeader ignora também o que costuma enfeitar um cabeçalho, como "Título *"
// e "test_data".
func foldHeader(name string) string {
	return strings.TrimSpace(strings.Trim(strings.ReplaceAll(fold(name), "_", " "), "*: "))
}
