package orchestrator

import (
	"context"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/jangustavo/valete/internal/agent"
	"github.com/jangustavo/valete/internal/state"
)

// EventKind identifica um evento emitido pelo orquestrador para a UI.
type EventKind string

const (
	EventState   EventKind = "state"
	EventAttempt EventKind = "attempt"
	EventText    EventKind = "text"
	EventUsage   EventKind = "usage"
	EventError   EventKind = "error"
	// EventTurn marca o início do turno de um papel (Role): só ele está
	// trabalhando; o outro espera.
	EventTurn EventKind = "turn"
	// EventProgress traz o uso parcial (Usage) de um passo do turno em
	// andamento, inclusive tokens de raciocínio estimados. É uma prévia: o
	// total do turno chega depois em EventUsage.
	EventProgress EventKind = "progress"
	// EventInfo traz o Info atualizado do agente do papel após o turno
	// (modelo efetivo e cota só são conhecidos depois de rodar).
	EventInfo EventKind = "info"
	// EventTool traz, em Text, uma ação do agente do papel (comando, arquivo
	// lido ou escrito) para o mini terminal da UI.
	EventTool EventKind = "tool"
	// EventThinking traz, em Text, trechos do raciocínio do agente do papel.
	EventThinking EventKind = "thinking"
	// EventPermission solicita ao usuário da TUI aprovação para liberar uma
	// ação negada em modo headless e retomar o turno na mesma sessão.
	EventPermission EventKind = "permission"
)

// Event é uma atualização do orquestrador para a UI.
type Event struct {
	Kind       EventKind
	TaskID     string
	Role       string
	Status     state.Status
	Attempt    int
	Text       string
	Usage      *agent.Usage
	Info       *agent.Info
	Permission *PermissionRequest
	Err        error
}

// emit entrega ev, desistindo se o ctx for cancelado para não travar o loop
// quando o consumidor abandonar o canal.
func emit(ctx context.Context, ch chan<- Event, ev Event) {
	select {
	case ch <- ev:
	case <-ctx.Done():
	}
}

var taskIDSeq atomic.Uint64

func newTaskID() string {
	seq := taskIDSeq.Add(1)
	return fmt.Sprintf("task-%d-%d", time.Now().UTC().UnixNano(), seq)
}
