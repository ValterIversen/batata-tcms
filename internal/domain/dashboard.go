package domain

// OpenExecution é uma execução em andamento, com o que o início precisa para
// levar direto até ela.
type OpenExecution struct {
	Project   Project
	Run       Run
	Execution Execution
	// Mine conta os casos pendentes atribuídos a quem está vendo.
	Mine int
}

// PendingBug é um bug ainda sem solução, com o projeto a que pertence.
type PendingBug struct {
	Project Project
	Bug     Bug
}
