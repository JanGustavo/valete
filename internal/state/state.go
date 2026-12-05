// Package state persiste o estado das tarefas e sessões do Valete.
package state

import (
	"context"
	"errors"
	"time"
)

// Status é o estado de uma tarefa no loop dev↔QA.
type Status string

const (
	StatusIdle      Status = "IDLE"
	StatusRunning   Status = "RUNNING"
	StatusWaiting   Status = "WAITING"
	StatusCompleted Status = "COMPLETED"
	StatusFailed    Status = "FAILED"
)

// Task é uma tarefa orquestrada pelo Valete.
type Task struct {
	ID         string    `json:"id"`
	Goal       string    `json:"goal"`
	Status     Status    `json:"status"`
	Attempts   int       `json:"attempts"`
	DevSession string    `json:"dev_session,omitempty"`
	QASession  string    `json:"qa_session,omitempty"`
	WorkDir    string    `json:"work_dir,omitempty"`
	DevAgent   string    `json:"dev_agent,omitempty"`
	QAAgent    string    `json:"qa_agent,omitempty"`
	DevModel   string    `json:"dev_model,omitempty"`
	QAModel    string    `json:"qa_model,omitempty"`
	LastError  string    `json:"last_error,omitempty"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// ErrNotFound indica que a tarefa pedida não existe no estado.
var ErrNotFound = errors.New("tarefa não encontrada")

// Store é a persistência de tarefas do Valete.
type Store interface {
	// List devolve todas as tarefas persistidas.
	List(ctx context.Context) ([]Task, error)

	// Get devolve a tarefa com o ID informado, ou ErrNotFound.
	Get(ctx context.Context, id string) (Task, error)

	// Save cria ou substitui a tarefa pelo ID.
	Save(ctx context.Context, task Task) error
}

// QASessionStore persiste uma sessão contínua de QA por nome de agente no
// projeto, mantendo memória macro e de regras de negócio entre tarefas.
type QASessionStore interface {
	GetProjectQASession(ctx context.Context, agentName string) (string, error)
	SaveProjectQASession(ctx context.Context, agentName, sessionID string) error
}
