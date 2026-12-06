package orchestrator

import (
	"context"
	"time"

	"github.com/jangustavo/valete/internal/agent"
)

// infoTimeout limita a consulta de Info após o turno: ela só atualiza a
// telemetria e não pode segurar o ciclo Dev ↔ QA.
const infoTimeout = 5 * time.Second

// runTurn executa o turno de um papel avisando a UI de quem está
// trabalhando (EventTurn) e, ao fim, do Info atualizado do agente
// (EventInfo), já que modelo efetivo e cota só se conhecem depois de rodar.
func (o *Orchestrator) runTurn(ctx context.Context, a agent.Agent, role, prompt string, session *string, taskID string, ch chan<- Event) agentOutcome {
	emit(ctx, ch, Event{Kind: EventTurn, TaskID: taskID, Role: role})
	out := o.runAgent(ctx, a, role, prompt, session, taskID, ch)
	if ctx.Err() == nil {
		infoCtx, cancel := context.WithTimeout(ctx, infoTimeout)
		info, err := a.Info(infoCtx)
		cancel()
		if err == nil {
			emit(ctx, ch, Event{Kind: EventInfo, TaskID: taskID, Role: role, Info: &info})
		}
	}
	return out
}

// emitProgress repassa o uso parcial de um passo, se houver.
func emitProgress(ctx context.Context, ch chan<- Event, taskID, role string, u *agent.Usage) {
	if u == nil || (u.Total == 0 && u.Thinking == 0 && u.Output == 0) {
		return
	}
	cp := *u
	emit(ctx, ch, Event{Kind: EventProgress, TaskID: taskID, Role: role, Usage: &cp})
}
