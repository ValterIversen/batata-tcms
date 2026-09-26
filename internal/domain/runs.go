package domain

import "time"

// ResultStatus é o status de um caso dentro de uma execução.
type ResultStatus string

const (
	ResultNotRun  ResultStatus = "not_run"
	ResultPassed  ResultStatus = "passed"
	ResultFailed  ResultStatus = "failed"
	ResultBlocked ResultStatus = "blocked"
	ResultSkipped ResultStatus = "skipped"
)

// ResultStatuses lista os status que o QA pode marcar, na ordem dos botões.
var ResultStatuses = []ResultStatus{ResultPassed, ResultFailed, ResultBlocked, ResultSkipped}

func ValidResultStatus(s string) bool {
	switch ResultStatus(s) {
	case ResultNotRun, ResultPassed, ResultFailed, ResultBlocked, ResultSkipped:
		return true
	}
	return false
}

// Executed diz se o caso já recebeu algum resultado.
func (s ResultStatus) Executed() bool { return s != ResultNotRun }

// ExecutionStatus controla se a execução ainda aceita alterações.
type ExecutionStatus string

const (
	ExecutionOpen   ExecutionStatus = "open"
	ExecutionClosed ExecutionStatus = "closed"
)

// Run é a definição do ciclo de teste, reutilizável em várias execuções.
type Run struct {
	ID          int64
	ProjectID   int64
	Name        string
	Description string
	Environment string
	Build       string
	CreatedBy   *int64
	Archived    bool
	ArchivedAt  time.Time
	CaseCount   int
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// RunCase é um caso do conjunto da run, com a versão fixada.
type RunCase struct {
	CaseID    int64
	VersionID int64
	Position  int64
	Seq       int64
	SuiteID   int64
	Version   int64
	Title     string
	Priority  Priority
	Automated bool
	TypeName  string
}

// Execution é uma tentativa numerada de rodar a run.
type Execution struct {
	ID        int64
	RunID     int64
	Number    int64
	Status    ExecutionStatus
	CreatedBy *int64
	ClosedAt  time.Time
	CreatedAt time.Time
	UpdatedAt time.Time
	Progress  Progress
}

// Open diz se a execução ainda aceita resultados.
func (e Execution) Open() bool { return e.Status == ExecutionOpen }

// Result é o resultado de um caso dentro de uma execução.
type Result struct {
	ID             int64
	ExecutionID    int64
	CaseID         int64
	VersionID      int64
	Position       int64
	Status         ResultStatus
	Comment        string
	AssigneeID     *int64
	AssigneeName   string
	ExecutedBy     *int64
	ExecutedByName string
	ExecutedAt     time.Time
	UpdatedAt      time.Time

	Seq       int64
	Version   int64
	Title     string
	Priority  Priority
	Automated bool

	Steps       []StepResult
	Attachments []Attachment
}

// StepResult é o resultado de um passo, quando o QA detalha passo a passo.
type StepResult struct {
	Position int
	Status   ResultStatus
}

// Attachment é um arquivo anexado a um resultado ou a um bug.
type Attachment struct {
	ID         int64
	OwnerType  string
	OwnerID    int64
	Filename   string
	Mime       string
	Size       int64
	StorageKey string
	UploadedBy *int64
	CreatedAt  time.Time
}

// IsImage permite mostrar prints direto na tela, em vez de só o link.
func (a Attachment) IsImage() bool {
	switch a.Mime {
	case "image/png", "image/jpeg", "image/gif", "image/webp":
		return true
	}
	return false
}

// Progress resume como está a execução.
type Progress struct {
	Total   int
	Passed  int
	Failed  int
	Blocked int
	Skipped int
	NotRun  int
}

// Executed é quantos casos já receberam resultado.
func (p Progress) Executed() int { return p.Total - p.NotRun }

// Done diz se todos os casos já foram executados.
func (p Progress) Done() bool { return p.Total > 0 && p.NotRun == 0 }

// PassRate é a taxa de aprovação sobre os casos já executados, de 0 a 100.
// Bloqueados e pulados entram no denominador porque também são resultados.
func (p Progress) PassRate() int {
	executed := p.Executed()
	if executed == 0 {
		return 0
	}
	return p.Passed * 100 / executed
}

// Percent devolve a fatia de um total, usada nas barras de progresso.
func Percent(part, total int) int {
	if total <= 0 {
		return 0
	}
	return part * 100 / total
}

// NewProgress monta o resumo a partir da contagem por status.
func NewProgress(counts map[ResultStatus]int) Progress {
	p := Progress{
		Passed:  counts[ResultPassed],
		Failed:  counts[ResultFailed],
		Blocked: counts[ResultBlocked],
		Skipped: counts[ResultSkipped],
		NotRun:  counts[ResultNotRun],
	}
	p.Total = p.Passed + p.Failed + p.Blocked + p.Skipped + p.NotRun
	return p
}

// NextPendingCase devolve o próximo caso ainda não executado, para a tela de
// execução avançar sozinha depois de cada marcação.
func NextPendingCase(results []Result, afterCaseID int64) (int64, bool) {
	// Procura depois do caso atual.
	seen := afterCaseID == 0
	for _, r := range results {
		if !seen {
			if r.CaseID == afterCaseID {
				seen = true
			}
			continue
		}
		if !r.Status.Executed() {
			return r.CaseID, true
		}
	}

	// Se não houver, volta ao início.
	for _, r := range results {
		if !r.Status.Executed() {
			return r.CaseID, true
		}
	}

	return 0, false
}
