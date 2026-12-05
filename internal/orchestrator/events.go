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
)

// Event é uma atualização do orquestrador para a UI.
type Event struct {
	Kind    EventKind
	TaskID  string
	Role    string
	Status  state.Status
	Attempt int
	Text    string
	Usage   *agent.Usage
	Err     error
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
