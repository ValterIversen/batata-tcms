package domain

import (
	"fmt"
	"time"
)

// Severity é a gravidade do bug.
type Severity string

const (
	SeverityLow      Severity = "low"
	SeverityMedium   Severity = "medium"
	SeverityHigh     Severity = "high"
	SeverityCritical Severity = "critical"
)

// Severities lista as gravidades na ordem da interface.
var Severities = []Severity{SeverityLow, SeverityMedium, SeverityHigh, SeverityCritical}

func ValidSeverity(s string) bool {
	for _, severity := range Severities {
		if string(severity) == s {
			return true
		}
	}
	return false
}

// BugStatus é o andamento da correção.
type BugStatus string

const (
	BugOpen       BugStatus = "open"
	BugInProgress BugStatus = "in_progress"
	BugResolved   BugStatus = "resolved"
	BugClosed     BugStatus = "closed"
	BugNotABug    BugStatus = "not_a_bug"
)

// BugStatuses lista os status na ordem do fluxo de trabalho.
var BugStatuses = []BugStatus{BugOpen, BugInProgress, BugResolved, BugClosed, BugNotABug}

func ValidBugStatus(s string) bool {
	for _, status := range BugStatuses {
		if string(status) == s {
			return true
		}
	}
	return false
}

// Pending diz se o bug ainda demanda ação do time de desenvolvimento.
func (s BugStatus) Pending() bool { return s == BugOpen || s == BugInProgress }

// Bug é um defeito encontrado, ligado ou não a um caso e a uma execução.
type Bug struct {
	ID           int64
	ProjectID    int64
	Seq          int64
	Title        string
	Description  string
	Steps        string
	Actual       string
	Expected     string
	Severity     Severity
	Status       BugStatus
	Environment  string
	ExternalLink string

	CaseID      *int64
	CaseSeq     int64
	ExecutionID *int64

	ReporterID   *int64
	ReporterName string
	AssigneeID   *int64
	AssigneeName string

	Attachments []Attachment

	CreatedAt time.Time
	UpdatedAt time.Time
}

// BugKey monta o identificador visível do bug, como APP-B7.
func BugKey(projectKey string, seq int64) string {
	return fmt.Sprintf("%s-B%d", projectKey, seq)
}

// BugFilter são os filtros da listagem de bugs.
type BugFilter struct {
	Status      BugStatus
	Severity    Severity
	AssigneeID  int64
	ExecutionID int64
	Query       string
}

// BugSummary é a contagem de bugs por gravidade e por status, usada no
// relatório e nos painéis.
type BugSummary struct {
	Total        int
	BySeverity   map[Severity]int
	ByStatus     map[BugStatus]int
	PendingCount int
}

// SummarizeBugs monta o resumo a partir de uma lista de bugs.
func SummarizeBugs(bugs []Bug) BugSummary {
	summary := BugSummary{
		Total:      len(bugs),
		BySeverity: map[Severity]int{},
		ByStatus:   map[BugStatus]int{},
	}

	for _, bug := range bugs {
		summary.BySeverity[bug.Severity]++
		summary.ByStatus[bug.Status]++
		if bug.Status.Pending() {
			summary.PendingCount++
		}
	}

	return summary
}
