package service

import (
	"cmp"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"

	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/htmltext"
)

// TestLinkNotes diz o que não chega igual do TestLink, para a prévia avisar.
type TestLinkNotes struct {
	// NoSteps são os casos sem passos, que entram com o título no lugar deles.
	NoSteps int
	// Obsolete são os casos que o TestLink marca como obsoletos. Ficam de fora.
	Obsolete int
	// NoKeywords avisa que nenhum caso trouxe palavra-chave: o TestLink só as
	// exporta quando a pessoa pede.
	NoKeywords bool
	// LeftOut é o que há no arquivo e não tem lugar aqui: attachments, images,
	// suites, relations, platforms e duration.
	LeftOut []string
}

func (notes *TestLinkNotes) leaveOut(what string) {
	if !slices.Contains(notes.LeftOut, what) {
		notes.LeftOut = append(notes.LeftOut, what)
	}
}

// inlineImage é como o editor do TestLink aponta para um anexo no meio do texto.
var inlineImage = regexp.MustCompile(`\[tlInlineImage\][^\[]*\[/tlInlineImage\]`)

// text converte um campo do editor do TestLink.
func (notes *TestLinkNotes) text(raw string) string {
	marked := inlineImage.ReplaceAllString(raw, htmltext.Image)
	text, images := htmltext.Plain(marked)
	if images || marked != raw {
		notes.leaveOut("images")
	}
	return text
}

// O TestLink grava a importância, a execução e a situação como números.
const (
	testLinkAutomated = "2"
	testLinkObsolete  = "5"
)

var testLinkImportance = map[string]domain.Priority{
	"1": domain.PriorityLow, "2": domain.PriorityMedium, "3": domain.PriorityHigh,
}

// testLinkCase são as partes de um <testcase> que interessam.
type testLinkCase struct {
	Name          string `xml:"name,attr"`
	ExternalID    string `xml:"externalid"`
	FullID        string `xml:"fullexternalid"`
	Summary       string `xml:"summary"`
	Preconditions string `xml:"preconditions"`
	Importance    string `xml:"importance"`
	Execution     string `xml:"execution_type"`
	OldExecution  string `xml:"executiontype"`
	Status        string `xml:"status"`
	Duration      string `xml:"estimated_exec_duration"`

	Steps struct {
		// Text é o formato antigo, de antes de os passos serem separados.
		Text string `xml:",chardata"`
		List []struct {
			Actions  string `xml:"actions"`
			Expected string `xml:"expectedresults"`
		} `xml:"step"`
	} `xml:"steps"`
	OldExpected string `xml:"expectedresults"`

	Keywords []struct {
		Name string `xml:"name,attr"`
	} `xml:"keywords>keyword"`
	Fields []struct {
		Name  string `xml:"name"`
		Value string `xml:"value"`
	} `xml:"custom_fields>custom_field"`
	Requirements []struct {
		ID    string `xml:"doc_id"`
		Title string `xml:"title"`
	} `xml:"requirements>requirement"`

	Attachments []struct{} `xml:"attachments>attachment"`
	Platforms   []struct{} `xml:"platforms>platform"`
	Relations   []struct{} `xml:"relation"`

	// JUnitClass e JUnitTime só existem no resultado de testes automatizados, que
	// usa os mesmos nomes de elemento.
	JUnitClass string `xml:"classname,attr"`
	JUnitTime  string `xml:"time,attr"`
}

// readTestLink entende o XML exportado pelo TestLink: a árvore de suítes ou só
// os casos de uma delas.
func readTestLink(text string) (CaseSheet, error) {
	decoder := xml.NewDecoder(strings.NewReader(strings.Map(xmlRune, text)))
	// O texto já está em UTF-8, seja qual for a codificação que o arquivo declara.
	decoder.CharsetReader = func(_ string, input io.Reader) (io.Reader, error) { return input, nil }
	decoder.Entity = xml.HTMLEntity

	notes := &TestLinkNotes{NoKeywords: true}
	sheet := CaseSheet{TestLink: notes}
	suites := []string{}
	titles := map[string]int{}
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return CaseSheet{}, sheetError("err.testlink_unreadable")
		}

		if element, ok := token.(xml.EndElement); ok && element.Name.Local == "testsuite" {
			suites = suites[:len(suites)-1]
		}
		element, ok := token.(xml.StartElement)
		if !ok {
			continue
		}
		switch element.Name.Local {
		case "testsuite":
			name := ""
			for _, attr := range element.Attr {
				if attr.Name.Local == "name" {
					name = oneLine(attr.Value)
				}
			}
			if suites = append(suites, name); len(suites) > maxSuiteDepth {
				return CaseSheet{}, sheetError("err.suite_depth")
			}
		case "details", "value":
			// Descrição e campos personalizados da própria suíte.
			var details string
			if err := decoder.DecodeElement(&details, &element); err != nil {
				return CaseSheet{}, sheetError("err.testlink_unreadable")
			}
			if text, _ := htmltext.Plain(details); text != "" {
				notes.leaveOut("suites")
			}
		case "keyword":
			notes.leaveOut("suites")
		case "attachments", "relation":
			if err := decoder.Skip(); err != nil {
				return CaseSheet{}, sheetError("err.testlink_unreadable")
			}
			notes.leaveOut(map[string]string{"attachments": "attachments", "relation": "relations"}[element.Name.Local])
		case "testcase":
			line, _ := decoder.InputPos()
			var item testLinkCase
			if err := decoder.DecodeElement(&item, &element); err != nil {
				return CaseSheet{}, sheetError("err.testlink_unreadable")
			}
			if item.JUnitClass != "" || item.JUnitTime != "" {
				return CaseSheet{}, sheetError("err.testlink_empty")
			}
			if strings.TrimSpace(item.Status) == testLinkObsolete {
				notes.Obsolete++
				continue
			}
			if len(sheet.Cases) == maxSheetCases {
				return CaseSheet{}, sheetError("err.sheet_too_many")
			}

			draft := notes.draft(item)
			// A raiz do projeto é uma suíte sem nome.
			draft.Suite = slices.DeleteFunc(slices.Clone(suites), func(name string) bool { return name == "" })
			// O TestLink deixa repetir o título na mesma suíte. Aqui o segundo
			// passaria por um caso que já existe, então ganha o próximo número livre.
			key := func(title string) string {
				return strings.ToLower(strings.Join(append(slices.Clone(draft.Suite), title), "\n"))
			}
			title := draft.Title
			for n := titles[key(title)] + 1; titles[key(draft.Title)] > 0; n++ {
				draft.Title = fmt.Sprintf("%s (%d)", title, n)
				titles[key(title)] = n
			}
			titles[key(draft.Title)]++
			sheet.Cases = append(sheet.Cases, SheetCase{Line: line, CaseDraft: draft})
		}
	}

	if len(sheet.Cases) == 0 && notes.Obsolete == 0 {
		return CaseSheet{}, sheetError("err.testlink_empty")
	}
	return sheet, nil
}

// draft converte o caso, anotando o que fica para trás.
func (notes *TestLinkNotes) draft(item testLinkCase) CaseDraft {
	draft := CaseDraft{CaseInput: CaseInput{
		Title:         oneLine(item.Name),
		Description:   notes.description(item),
		Preconditions: notes.text(item.Preconditions),
		Priority:      cmp.Or(testLinkImportance[strings.TrimSpace(item.Importance)], domain.PriorityMedium),
		Automated:     strings.TrimSpace(cmp.Or(item.Execution, item.OldExecution)) == testLinkAutomated,
	}}

	keywords := make([]string, 0, len(item.Keywords))
	for _, keyword := range item.Keywords {
		keywords = append(keywords, oneLine(keyword.Name))
		notes.NoKeywords = false
	}
	draft.Tags = strings.Join(keywords, ",")

	for _, step := range item.Steps.List {
		draft.Steps = append(draft.Steps, domain.Step{Action: notes.text(step.Actions), Expected: notes.text(step.Expected)})
	}
	draft.Steps = append(draft.Steps, domain.Step{Action: notes.text(item.Steps.Text), Expected: notes.text(item.OldExpected)})
	if draft.Steps = domain.CleanSteps(draft.Steps); len(draft.Steps) == 0 {
		draft.Steps = []domain.Step{{Action: draft.Title}}
		notes.NoSteps++
	}

	if len(item.Attachments) > 0 {
		notes.leaveOut("attachments")
	}
	if len(item.Relations) > 0 {
		notes.leaveOut("relations")
	}
	if len(item.Platforms) > 0 {
		notes.leaveOut("platforms")
	}
	if strings.TrimSpace(item.Duration) != "" {
		notes.leaveOut("duration")
	}
	return draft
}

// description junta ao resumo o que não tem campo próprio aqui: os campos
// personalizados, os requisitos e o número que o caso tinha no TestLink, com o
// qual outros sistemas ainda se referem a ele.
func (notes *TestLinkNotes) description(item testLinkCase) string {
	extra := []string{}
	for _, field := range item.Fields {
		if value := notes.text(field.Value); value != "" {
			extra = append(extra, oneLine(field.Name)+": "+value)
		}
	}
	for _, requirement := range item.Requirements {
		extra = append(extra, strings.Trim(oneLine(requirement.ID)+": "+oneLine(requirement.Title), ": "))
	}
	if id := cmp.Or(oneLine(item.FullID), oneLine(item.ExternalID)); id != "" {
		extra = append(extra, "TestLink: "+id)
	}
	return strings.TrimSpace(notes.text(item.Summary) + "\n\n" + strings.Join(extra, "\n"))
}

func oneLine(text string) string { return strings.Join(strings.Fields(text), " ") }

// xmlRune tira os caracteres que o XML não aceita e que o TestLink exporta assim
// mesmo quando alguém colou um texto do Word.
func xmlRune(r rune) rune {
	if (r < ' ' && r != '\t' && r != '\n' && r != '\r') || r == '\ufffe' || r == '\uffff' {
		return -1
	}
	return r
}
