package domain

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
)

// ruleTagRe reconhece a tag de uma regra de negócio: o módulo, dois-pontos e o
// código da regra, como "cupom:rn-02".
var ruleTagRe = regexp.MustCompile(`^(.*[^\s:])\s*:\s*(rn|br)([-_ ]?)(\d+)$`)

// RuleTag monta a tag que liga um caso ou um bug a uma regra da documentação.
func RuleTag(module, ruleID string) string { return module + ":" + ruleID }

// parseRuleTag separa o módulo e a âncora da regra. O código vale escrito de
// qualquer jeito, como "RN 02", porque a âncora da página é sempre a mesma.
func parseRuleTag(tag string) (module, ruleID string, ok bool) {
	// Quase nenhuma tag tem dois-pontos, e o relatório passa por todas.
	if !strings.Contains(tag, ":") {
		return "", "", false
	}
	match := ruleTagRe.FindStringSubmatch(tag)
	if match == nil {
		return "", "", false
	}
	ruleID = match[2] + match[4]
	if match[3] != "" {
		ruleID = match[2] + "-" + match[4]
	}
	return match[1], ruleID, true
}

// IsRuleTag diz se a tag é de uma regra, e não de um módulo.
func IsRuleTag(tag string) bool {
	_, _, ok := parseRuleTag(tag)
	return ok
}

// ModuleTags devolve só as tags de módulo. As de regra detalham um módulo que já
// está na lista, então ficam fora dos filtros e das tabelas por módulo.
func ModuleTags(tags []string) []string {
	if !slices.ContainsFunc(tags, IsRuleTag) {
		return tags
	}
	return slices.DeleteFunc(slices.Clone(tags), IsRuleTag)
}

// ruleCodeRe acha o código no começo do texto de uma regra, com a pontuação que
// o separa do resto. O sinal de "-5%" não é pontuação.
var ruleCodeRe = regexp.MustCompile(`^(?i:RN|BR)[-_ ]?\d+(?:[\s:.|)]|[–—-]\s)*`)

// Statement é o texto da regra sem o código, que a tela já mostra ao lado.
func (r DocRule) Statement() string { return ruleCodeRe.ReplaceAllString(r.Text, "") }

// PageRules são as regras de negócio do texto publicado de uma página.
type PageRules struct {
	Page  DocPage
	Rules []DocRule
}

// CaseRef aponta para um caso em uma lista curta.
type CaseRef struct {
	ID    int64
	Seq   int64
	Title string
}

// TagLinks são os casos ativos e os bugs em aberto que têm uma tag.
type TagLinks struct {
	Cases []CaseRef
	Bugs  []int64
}

// RuleCoverage é uma regra da documentação com os casos que a testam e os bugs
// em aberto que a contrariam.
type RuleCoverage struct {
	DocRule
	Page DocPage
	// Tags ligam um caso ou um bug à regra. A primeira é a que as telas sugerem.
	// Fica vazia quando a página não tem tag.
	Tags []string
	// Shared diz que a tag leva também à regra de outra página. O caso pode ser
	// daquela, então esta não conta como coberta.
	Shared   bool
	Cases    []CaseRef
	OpenBugs int
}

// Covered diz se ao menos um caso testa a regra.
func (r RuleCoverage) Covered() bool { return len(r.Cases) > 0 && !r.Shared }

// Tag é a tag que as telas sugerem para a regra, ou vazia quando não há.
func (r RuleCoverage) Tag() string {
	if len(r.Tags) == 0 {
		return ""
	}
	return r.Tags[0]
}

// TagRules dá a cada regra a tag que a identifica: a mais específica da página, a
// que menos páginas usam, com o código. Assim o cupom, que também é do checkout,
// fica com "cupom:rn-01", e "checkout:rn-01" é da página do checkout. As outras
// tags da página também valem, quando não levam a mais de uma regra.
func TagRules(pages []PageRules) []RuleCoverage {
	usedBy := map[string]int{}
	for _, page := range pages {
		for _, module := range page.Page.Tags {
			usedBy[module]++
		}
	}
	modules := make([][]string, len(pages))
	mains, owners := map[string]int{}, map[string]int{}
	for i, page := range pages {
		modules[i] = slices.Clone(page.Page.Tags)
		slices.SortStableFunc(modules[i], func(a, b string) int { return cmp.Compare(usedBy[a], usedBy[b]) })
		for _, rule := range page.Rules {
			for m, module := range modules[i] {
				tag := RuleTag(module, rule.ID)
				owners[tag]++
				mains[tag] += count(m == 0)
			}
		}
	}

	rules := []RuleCoverage{}
	for i, page := range pages {
		for _, rule := range page.Rules {
			item := RuleCoverage{DocRule: rule, Page: page.Page}
			for m, module := range modules[i] {
				switch tag := RuleTag(module, rule.ID); {
				case m == 0:
					item.Tags, item.Shared = []string{tag}, mains[tag] > 1
				case owners[tag] == 1:
					item.Tags = append(item.Tags, tag)
				}
			}
			rules = append(rules, item)
		}
	}
	return rules
}

// LinkRules preenche em cada regra os casos e os bugs das tags dela. O que tem
// duas das tags conta uma vez.
func LinkRules(rules []RuleCoverage, links map[string]TagLinks) {
	for i := range rules {
		rule := &rules[i]
		bugs := []int64{}
		for _, tag := range rule.Tags {
			rule.Cases = append(rule.Cases, links[tag].Cases...)
			bugs = append(bugs, links[tag].Bugs...)
		}
		slices.SortFunc(rule.Cases, func(a, b CaseRef) int { return cmp.Compare(a.Seq, b.Seq) })
		rule.Cases = slices.Compact(rule.Cases)
		slices.Sort(bugs)
		rule.OpenBugs = len(slices.Compact(bugs))
	}
}

// UnknownRule é uma tag de regra que não leva a nenhuma: a regra saiu do texto,
// mudou de número ou a tag foi escrita errada.
type UnknownRule struct {
	Tag   string
	Cases []CaseRef
}

// UnknownRules lista as tags de regra usadas em casos ativos que nenhuma regra
// reconhece, em ordem alfabética.
func UnknownRules(rules []RuleCoverage, links map[string]TagLinks) []UnknownRule {
	known := map[string]bool{}
	for _, rule := range rules {
		for _, tag := range rule.Tags {
			known[tag] = true
		}
	}
	unknown := []UnknownRule{}
	for tag, link := range links {
		if !known[tag] && len(link.Cases) > 0 {
			unknown = append(unknown, UnknownRule{Tag: tag, Cases: link.Cases})
		}
	}
	slices.SortFunc(unknown, func(a, b UnknownRule) int { return strings.Compare(a.Tag, b.Tag) })
	return unknown
}

// CountCovered conta as regras com caso de teste.
func CountCovered(rules []RuleCoverage) int {
	covered := 0
	for _, rule := range rules {
		covered += count(rule.Covered())
	}
	return covered
}

// RelatedDocs é o que a documentação diz sobre um caso ou um bug: as páginas do
// módulo e as regras que ele cita.
type RelatedDocs struct {
	Pages []DocPage
	Rules []RuleCoverage
}
