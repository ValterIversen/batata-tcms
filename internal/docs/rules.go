package docs

import (
	"slices"
	"strconv"
	"strings"

	"github.com/yuin/goldmark/ast"
	extast "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"

	"github.com/valteriversen/batata-tcms/internal/domain"
)

// Rules acha as regras de negócio do texto, na ordem em que aparecem. Vale o que
// a âncora da página também reconhece: um item de lista, uma linha de tabela, um
// parágrafo ou um título que começa pelo código, como "RN-03". Na regra escrita
// como título, o texto vai até o próximo título do mesmo nível. Um código repetido
// fica com a primeira regra, como a âncora.
func Rules(source string) []domain.DocRule {
	src := []byte(source)
	root := markdown.Parser().Parse(text.NewReader(src))

	rules, seen := []domain.DocRule{}, map[string]bool{}
	add := func(value string) bool {
		value = strings.Join(strings.Fields(value), " ")
		match := ruleRe.FindStringSubmatch(value)
		if match == nil {
			return false
		}
		id := Slug(match[0])
		if !seen[id] {
			seen[id] = true
			number, _ := strconv.Atoi(match[1])
			rules = append(rules, domain.DocRule{ID: id, Code: strings.ToUpper(id), Number: number, Text: value})
		}
		return true
	}

	_ = ast.Walk(root, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch node := node.(type) {
		case *ast.ListItem:
			// Os itens de dentro de uma regra são detalhes dela.
			if add(blockText(node, src)) {
				return ast.WalkSkipChildren, nil
			}
		case *extast.TableRow:
			if node.FirstChild() != nil && ruleRe.MatchString(strings.TrimSpace(plainText(node.FirstChild(), src))) {
				add(rowText(node, src))
			}
			return ast.WalkSkipChildren, nil
		case *ast.Paragraph:
			if _, inList := node.Parent().(*ast.ListItem); !inList {
				add(plainText(node, src))
			}
		case *ast.Heading:
			if ruleRe.MatchString(strings.TrimSpace(plainText(node, src))) {
				add(sectionText(node, src))
			}
		}
		return ast.WalkContinue, nil
	})
	return rules
}

// blockText junta o texto de um bloco, com um espaço entre os parágrafos.
func blockText(node ast.Node, src []byte) string {
	var out strings.Builder
	_ = ast.Walk(node, func(child ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		if child.Type() == ast.TypeBlock && child != node {
			out.WriteByte(' ')
		}
		switch child := child.(type) {
		case *ast.Text:
			out.Write(child.Segment.Value(src))
			if child.SoftLineBreak() || child.HardLineBreak() {
				out.WriteByte(' ')
			}
		case *ast.String:
			out.Write(child.Value)
		}
		return ast.WalkContinue, nil
	})
	return out.String()
}

// rowText junta as células da linha, como em "RN-04 | Frete grátis | Acima de R$ 200".
func rowText(row ast.Node, src []byte) string {
	cells := []string{}
	for cell := row.FirstChild(); cell != nil; cell = cell.NextSibling() {
		cells = append(cells, strings.TrimSpace(plainText(cell, src)))
	}
	return strings.Join(cells, " | ")
}

// sectionText é o título com o que vem embaixo dele, até o próximo título do
// mesmo nível ou de um nível acima.
func sectionText(heading *ast.Heading, src []byte) string {
	parts := []string{plainText(heading, src)}
	for next := heading.NextSibling(); next != nil; next = next.NextSibling() {
		if other, ok := next.(*ast.Heading); ok && other.Level <= heading.Level {
			break
		}
		parts = append(parts, blockText(next, src))
	}
	return strings.Join(parts, " ")
}

// RuleChanges compara as regras de dois textos: as que entraram e as que mudaram,
// na ordem do texto novo, e depois as que saíram.
func RuleChanges(before, after string) []domain.DocRuleChange {
	old := Rules(before)
	byID := make(map[string]domain.DocRule, len(old))
	for _, rule := range old {
		byID[rule.ID] = rule
	}

	changes, kept := []domain.DocRuleChange{}, map[string]bool{}
	for _, rule := range Rules(after) {
		kept[rule.ID] = true
		previous, existed := byID[rule.ID]
		switch {
		case !existed:
			changes = append(changes, domain.DocRuleChange{ID: rule.ID, Code: rule.Code, Kind: domain.RuleAdded, After: rule.Text})
		case previous.Text != rule.Text:
			changes = append(changes, domain.DocRuleChange{ID: rule.ID, Code: rule.Code, Kind: domain.RuleChanged, Before: previous.Text, After: rule.Text})
		}
	}
	for _, rule := range old {
		if !kept[rule.ID] {
			changes = append(changes, domain.DocRuleChange{ID: rule.ID, Code: rule.Code, Kind: domain.RuleRemoved, Before: rule.Text})
		}
	}
	return changes
}

// RuleHistory conta a história de uma regra: as versões em que ela entrou, mudou
// ou saiu, da mais nova para a mais antiga. As versões vêm como no histórico, da
// mais nova para a mais antiga.
func RuleHistory(versions []domain.DocVersion, id string) []domain.DocRuleStep {
	steps := []domain.DocRuleStep{}
	previous := ""
	for i := len(versions) - 1; i >= 0; i-- {
		body := versions[i].Body
		for _, change := range RuleChanges(previous, body) {
			if change.ID == id {
				steps = append(steps, domain.DocRuleStep{Version: versions[i], Change: change})
			}
		}
		previous = body
	}
	slices.Reverse(steps)
	return steps
}

// AllRules junta as regras que já existiram na página, em qualquer versão, pela
// ordem do número. O texto é o da versão mais nova em que cada uma aparece.
func AllRules(versions []domain.DocVersion) []domain.DocRule {
	rules, seen := []domain.DocRule{}, map[string]bool{}
	for _, version := range versions {
		for _, rule := range Rules(version.Body) {
			if !seen[rule.ID] {
				seen[rule.ID] = true
				rules = append(rules, rule)
			}
		}
	}
	slices.SortStableFunc(rules, func(a, b domain.DocRule) int {
		if a.Number != b.Number {
			return a.Number - b.Number
		}
		return strings.Compare(a.ID, b.ID)
	})
	return rules
}
