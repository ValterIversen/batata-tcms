package service

import (
	"context"
	"strings"

	"github.com/valteriversen/batata-tcms/internal/domain"
)

// maxSuiteDepth limita os níveis de uma suíte que vem de fora. Sem ele, um arquivo
// errado criaria milhares de suítes, uma dentro da outra.
const maxSuiteDepth = 30

// CaseDraft é um caso vindo de fora, da API ou de um arquivo, com suíte, tipo e
// contas pelo nome.
type CaseDraft struct {
	CaseInput
	// Suite é o caminho, com o nome de cada nível. O que faltar é criado.
	Suite []string
	Type  string
	// Accounts são os nomes das contas de teste.
	Accounts []string
}

// CaseDraftResult diz o que aconteceu com cada caso enviado, na mesma ordem.
type CaseDraftResult struct {
	Case    domain.TestCase
	Version domain.CaseVersion
	// Existing marca um caso que já estava na suíte com o mesmo título e por
	// isso não foi criado de novo.
	Existing bool
}

// caseLookup guarda o que a resolução dos nomes consulta, para uma lista longa
// não repetir as mesmas leituras.
type caseLookup struct {
	types    map[string]int64
	accounts map[string]int64
	suites   map[string]int64
	titles   map[int64]map[string]domain.TestCase
}

func (s *Services) newCaseLookup(ctx context.Context, projectID int64) (*caseLookup, error) {
	lookup := &caseLookup{
		types: map[string]int64{}, accounts: map[string]int64{}, suites: map[string]int64{},
		titles: map[int64]map[string]domain.TestCase{},
	}

	types, err := s.store.ListCaseTypes(ctx, true)
	if err != nil {
		return nil, err
	}
	for _, caseType := range types {
		lookup.types[strings.ToLower(caseType.Name)] = caseType.ID
	}

	accounts, err := s.store.ListTestAccounts(ctx, projectID)
	if err != nil {
		return nil, err
	}
	for _, account := range accounts {
		lookup.accounts[strings.ToLower(account.Name)] = account.ID
	}

	suites, err := s.store.ListSuites(ctx, projectID)
	if err != nil {
		return nil, err
	}
	paths := domain.SuitePaths(suites)
	for _, suite := range suites {
		if !suite.Archived {
			lookup.suites[strings.ToLower(paths[suite.ID])] = suite.ID
		}
	}
	return lookup, nil
}

// resolve troca os nomes pelos ids e confere o conteúdo, sem gravar nada.
func (lookup *caseLookup) resolve(draft CaseDraft) (CaseInput, error) {
	in := draft.CaseInput
	if in.Priority == "" {
		in.Priority = domain.PriorityMedium
	}

	v := &domain.ValidationError{}
	if len(draft.Suite) > maxSuiteDepth {
		v.Add("suite", "err.suite_depth")
	}
	if name := strings.ToLower(strings.TrimSpace(draft.Type)); name != "" {
		id, ok := lookup.types[name]
		if !ok {
			v.Add("type", "err.not_found")
		}
		in.TypeID = id
	}
	for _, name := range draft.Accounts {
		id, ok := lookup.accounts[strings.ToLower(strings.TrimSpace(name))]
		if !ok {
			v.Add("accounts", "err.not_found")
			continue
		}
		in.AccountIDs = append(in.AccountIDs, id)
	}
	if err := in.validate(); err != nil {
		_ = collectErrors(v, "", 0, 1, err)
	}
	return in, v.OrNil()
}

// CreateCases cria vários casos em rascunho. Tudo é conferido antes: se um caso
// tiver problema, nenhum entra. Repetir o envio não duplica, porque um título
// que já está na suíte é só devolvido.
func (s *Services) CreateCases(ctx context.Context, actor domain.User, projectID int64, drafts []CaseDraft) ([]CaseDraftResult, error) {
	if err := s.require(ctx, actor, projectID, domain.ManageCases); err != nil {
		return nil, err
	}

	lookup, err := s.newCaseLookup(ctx, projectID)
	if err != nil {
		return nil, err
	}

	inputs := make([]CaseInput, 0, len(drafts))
	problems := &domain.ValidationError{}
	for i, draft := range drafts {
		in, err := lookup.resolve(draft)
		if err := collectErrors(problems, "cases", i, len(drafts), err); err != nil {
			return nil, err
		}
		if len(draft.Suite) == 0 {
			missing := &domain.ValidationError{}
			missing.Add("suite", "err.required")
			_ = collectErrors(problems, "cases", i, len(drafts), missing)
		}
		inputs = append(inputs, in)
	}
	if problems.Any() {
		return nil, problems
	}

	results := make([]CaseDraftResult, 0, len(drafts))
	for i, in := range inputs {
		suiteID, err := s.ensureSuite(ctx, projectID, lookup, drafts[i].Suite)
		if err != nil {
			return results, err
		}
		titles, err := s.suiteTitles(ctx, projectID, lookup, suiteID)
		if err != nil {
			return results, err
		}

		title := strings.ToLower(strings.TrimSpace(in.Title))
		if existing, ok := titles[title]; ok {
			version, err := s.store.LatestCaseVersion(ctx, existing.ID)
			if err != nil {
				return results, err
			}
			results = append(results, CaseDraftResult{Case: existing, Version: version, Existing: true})
			continue
		}

		testCase, version, err := s.CreateCase(ctx, actor, projectID, suiteID, in)
		if err != nil {
			return results, err
		}
		titles[title] = testCase
		results = append(results, CaseDraftResult{Case: testCase, Version: version})
	}
	return results, nil
}

// SaveCaseDraft troca o conteúdo do caso, sempre em rascunho: se a última versão
// já estava pronta, ela fica como está e nasce uma nova para alguém aprovar.
func (s *Services) SaveCaseDraft(ctx context.Context, actor domain.User, projectKey, caseKey string, draft CaseDraft) (domain.TestCase, domain.CaseVersion, error) {
	project, testCase, version, err := s.CaseByKey(ctx, actor, projectKey, caseKey)
	if err != nil {
		return domain.TestCase{}, domain.CaseVersion{}, err
	}
	if err := s.require(ctx, actor, project.ID, domain.ManageCases); err != nil {
		return domain.TestCase{}, domain.CaseVersion{}, err
	}

	lookup, err := s.newCaseLookup(ctx, project.ID)
	if err != nil {
		return domain.TestCase{}, domain.CaseVersion{}, err
	}
	in, err := lookup.resolve(draft)
	if err != nil {
		return domain.TestCase{}, domain.CaseVersion{}, err
	}

	if !version.Status.Editable() {
		if version, err = s.NewDraftFrom(ctx, actor, testCase.ID, version.ID); err != nil {
			return domain.TestCase{}, domain.CaseVersion{}, err
		}
	}
	if version, err = s.UpdateCaseVersion(ctx, actor, testCase.ID, version.ID, in); err != nil {
		return domain.TestCase{}, domain.CaseVersion{}, err
	}

	// Sem suíte no corpo, o caso fica onde está.
	if len(draft.Suite) > 0 {
		suiteID, err := s.ensureSuite(ctx, project.ID, lookup, draft.Suite)
		if err != nil {
			return domain.TestCase{}, domain.CaseVersion{}, err
		}
		if suiteID != testCase.SuiteID {
			if err := s.MoveCase(ctx, actor, testCase.ID, suiteID); err != nil {
				return domain.TestCase{}, domain.CaseVersion{}, err
			}
			testCase.SuiteID = suiteID
		}
	}
	return testCase, version, nil
}

// ensureSuite devolve a suíte do caminho, criando os níveis que faltarem.
func (s *Services) ensureSuite(ctx context.Context, projectID int64, lookup *caseLookup, path []string) (int64, error) {
	var parent *int64
	walked := ""
	for _, name := range path {
		if walked != "" {
			walked += " / "
		}
		walked += strings.ToLower(name)

		id, ok := lookup.suites[walked]
		if !ok {
			suite, err := s.store.CreateSuite(ctx, projectID, parent, name, s.now())
			if err != nil {
				return 0, err
			}
			id = suite.ID
			lookup.suites[walked] = id
		}
		parent = &id
	}
	return *parent, nil
}

// suiteTitles lista os títulos ativos de uma suíte, em minúsculas.
func (s *Services) suiteTitles(ctx context.Context, projectID int64, lookup *caseLookup, suiteID int64) (map[string]domain.TestCase, error) {
	if titles, ok := lookup.titles[suiteID]; ok {
		return titles, nil
	}
	cases, err := s.store.ListCases(ctx, projectID, domain.CaseFilter{SuiteID: suiteID})
	if err != nil {
		return nil, err
	}
	titles := make(map[string]domain.TestCase, len(cases))
	for _, summary := range cases {
		titles[strings.ToLower(summary.Version.Title)] = summary.Case
	}
	lookup.titles[suiteID] = titles
	return titles, nil
}
