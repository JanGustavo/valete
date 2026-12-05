// Package orchestrator executa o loop dev↔QA sobre agent.Agent, mantendo o
// estado da tarefa e lendo/gravando os arquivos de handoff.
package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"time"

	"github.com/jangustavo/valete/internal/agent"
	"github.com/jangustavo/valete/internal/handoff"
	"github.com/jangustavo/valete/internal/state"
)

// Handoff é o que o orquestrador precisa dos arquivos de troca.
type Handoff interface {
	WriteBrief(ctx context.Context, taskID, brief string) error
	ReadReport(ctx context.Context, taskID string) (handoff.Report, error)
}

// Orchestrator conduz a troca dev↔QA de uma tarefa. Ele nunca chama modelo:
// conversa apenas com agent.Agent.
type Orchestrator struct {
	Dev         agent.Agent
	QA          agent.Agent
	Store       state.Store
	Handoff     Handoff
	MaxAttempts int
	Timeout     time.Duration

	// LogDir é o diretório dos logs por turno, citado nas mensagens de
	// falha. Vazio usa .valete/logs.
	LogDir string
}

// Run inicia a tarefa e devolve o canal de eventos para a UI. O consumidor
// deve drenar o canal até o fechamento.
func (o *Orchestrator) Run(ctx context.Context, goal string) (<-chan Event, error) {
	if err := o.validate(); err != nil {
		return nil, err
	}

	ch := make(chan Event, 64)
	go func() {
		defer close(ch)
		o.run(ctx, goal, ch)
	}()
	return ch, nil
}

func (o *Orchestrator) validate() error {
	switch {
	case o.Dev == nil:
		return fmt.Errorf("orchestrator: agente Dev não configurado")
	case o.QA == nil:
		return fmt.Errorf("orchestrator: agente QA não configurado")
	case o.Store == nil:
		return fmt.Errorf("orchestrator: Store não configurado")
	case o.Handoff == nil:
		return fmt.Errorf("orchestrator: Handoff não configurado")
	}
	return nil
}

func (o *Orchestrator) maxAttempts() int {
	if o.MaxAttempts > 0 {
		return o.MaxAttempts
	}
	return 3
}

func (o *Orchestrator) run(ctx context.Context, goal string, ch chan<- Event) {
	persist := context.WithoutCancel(ctx)

	task := state.Task{
		ID:        newTaskID(),
		Goal:      goal,
		Status:    state.StatusRunning,
		UpdatedAt: time.Now().UTC(),
	}
	if err := o.Store.Save(persist, task); err != nil {
		emit(persist, ch, Event{Kind: EventError, TaskID: task.ID, Err: fmt.Errorf("orchestrator: criar tarefa: %w", err)})
		return
	}
	emit(persist, ch, Event{Kind: EventState, TaskID: task.ID, Status: state.StatusRunning})

	runCtx := ctx
	if o.Timeout > 0 {
		var cancel context.CancelFunc
		runCtx, cancel = context.WithTimeout(ctx, o.Timeout)
		defer cancel()
	}

	maxAttempts := o.maxAttempts()
	var problems []string
	var lastErr error

	for attempt := 1; attempt <= maxAttempts; attempt++ {
		if err := runCtx.Err(); err != nil {
			o.conclude(persist, ch, &task, state.StatusFailed, interruptError(err))
			return
		}

		task.Attempts = attempt
		task.Status = state.StatusRunning
		if err := o.saveTask(persist, &task); err != nil {
			emit(persist, ch, Event{Kind: EventError, TaskID: task.ID, Err: err})
			return
		}
		emit(runCtx, ch, Event{Kind: EventAttempt, TaskID: task.ID, Attempt: attempt})
		emit(runCtx, ch, Event{Kind: EventState, TaskID: task.ID, Status: state.StatusRunning})

		// Dev implementa.
		emit(runCtx, ch, Event{Kind: EventState, TaskID: task.ID, Status: state.StatusWaiting})
		dev := o.runAgent(runCtx, o.Dev, "dev", devPrompt(goal, attempt, maxAttempts, problems), &task.DevSession, task.ID, ch)

		if err := runCtx.Err(); err != nil {
			o.conclude(persist, ch, &task, state.StatusFailed, interruptError(err))
			return
		}
		if dev.err != nil {
			lastErr = agentError("dev", attempt, dev.err)
			emit(runCtx, ch, Event{Kind: EventError, TaskID: task.ID, Role: "dev", Attempt: attempt, Err: lastErr})
			continue
		}
		if dev.usage != nil {
			emit(runCtx, ch, Event{Kind: EventUsage, TaskID: task.ID, Role: "dev", Usage: dev.usage})
		}
		if err := o.saveTask(persist, &task); err != nil {
			emit(persist, ch, Event{Kind: EventError, TaskID: task.ID, Err: err})
			return
		}
		emit(runCtx, ch, Event{Kind: EventState, TaskID: task.ID, Status: state.StatusRunning})

		// Grava o brief e deixa o QA validar.
		if err := o.Handoff.WriteBrief(runCtx, task.ID, briefContent(goal, attempt, dev.text)); err != nil {
			lastErr = fmt.Errorf("orchestrator: gravar brief: %w", err)
			emit(runCtx, ch, Event{Kind: EventError, TaskID: task.ID, Err: lastErr})
			continue
		}

		emit(runCtx, ch, Event{Kind: EventState, TaskID: task.ID, Status: state.StatusWaiting})
		qa := o.runAgent(runCtx, o.QA, "qa", qaPrompt(task), &task.QASession, task.ID, ch)

		if err := runCtx.Err(); err != nil {
			o.conclude(persist, ch, &task, state.StatusFailed, interruptError(err))
			return
		}
		if qa.err != nil {
			lastErr = agentError("qa", attempt, qa.err)
			// Sem report.md a causa real quase sempre é o erro do próprio
			// agente; cite o arquivo ausente e onde procurar os logs.
			if _, reportErr := o.Handoff.ReadReport(runCtx, task.ID); errors.Is(reportErr, fs.ErrNotExist) {
				lastErr = o.missingReportError(task.ID, lastErr)
			}
			emit(runCtx, ch, Event{Kind: EventError, TaskID: task.ID, Role: "qa", Attempt: attempt, Err: lastErr})
			continue
		}
		if qa.usage != nil {
			emit(runCtx, ch, Event{Kind: EventUsage, TaskID: task.ID, Role: "qa", Usage: qa.usage})
		}
		if err := o.saveTask(persist, &task); err != nil {
			emit(persist, ch, Event{Kind: EventError, TaskID: task.ID, Err: err})
			return
		}
		emit(runCtx, ch, Event{Kind: EventState, TaskID: task.ID, Status: state.StatusRunning})

		report, err := o.Handoff.ReadReport(runCtx, task.ID)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				lastErr = o.missingReportError(task.ID, nil)
			} else {
				lastErr = fmt.Errorf("orchestrator: ler report: %w", err)
			}
			emit(runCtx, ch, Event{Kind: EventError, TaskID: task.ID, Err: lastErr})
			continue
		}
		if report.Status == handoff.StatusPassed {
			o.conclude(persist, ch, &task, state.StatusCompleted, nil)
			return
		}

		problems = report.Problems
		if len(problems) == 0 {
			problems = []string{"QA reprovou sem detalhar problemas"}
		}
		lastErr = fmt.Errorf("orchestrator: QA reprovou a tentativa %d", attempt)
	}

	cause := fmt.Errorf("orchestrator: %d tentativas esgotadas; intervenção humana necessária", maxAttempts)
	if lastErr != nil {
		cause = fmt.Errorf("%w: %v", cause, lastErr)
	}
	o.conclude(persist, ch, &task, state.StatusFailed, cause)
}

// agentOutcome resume o resultado de uma execução de agente.
type agentOutcome struct {
	text  string
	usage *agent.Usage
	err   error
}

// runAgent envia o pedido e consome o canal até o fechamento, repassando
// texto/usage para a UI e capturando o SessionID.
func (o *Orchestrator) runAgent(ctx context.Context, a agent.Agent, role, prompt string, session *string, taskID string, ch chan<- Event) agentOutcome {
	events, err := a.Send(ctx, agent.Request{SessionID: *session, Prompt: prompt})
	if err != nil {
		return agentOutcome{err: fmt.Errorf("orchestrator: %s: enviar: %w", role, err)}
	}

	var out agentOutcome
	var text strings.Builder

	for {
		select {
		case ev, ok := <-events:
			if !ok {
				out.text = text.String()
				return out
			}
			switch ev.Kind {
			case agent.EventInit:
				if ev.SessionID != "" {
					*session = ev.SessionID
				}
			case agent.EventText:
				text.WriteString(ev.Text)
				emit(ctx, ch, Event{Kind: EventText, TaskID: taskID, Role: role, Text: ev.Text})
			case agent.EventResult:
				if ev.Usage != nil {
					out.usage = ev.Usage
				}
				if ev.Text != "" && text.Len() == 0 {
					text.WriteString(ev.Text)
				}
			case agent.EventError:
				out.err = ev.Err
				if out.err == nil {
					out.err = errors.New("agente reportou erro sem detalhe")
				}
			}
		case <-ctx.Done():
			// Drena em segundo plano para não travar um agente que ainda
			// tente enviar eventos depois do cancelamento.
			go func() {
				for range events {
				}
			}()
			out.err = ctx.Err()
			return out
		}
	}
}

func (o *Orchestrator) saveTask(ctx context.Context, task *state.Task) error {
	task.UpdatedAt = time.Now().UTC()
	if err := o.Store.Save(ctx, *task); err != nil {
		return fmt.Errorf("orchestrator: salvar tarefa %s: %w", task.ID, err)
	}
	return nil
}

// agentError contextualiza a falha de um agente com o papel e a tentativa,
// preservando a causa original para errors.Is/As.
func agentError(role string, attempt int, err error) error {
	return fmt.Errorf("orchestrator: %s falhou na tentativa %d: %w", role, attempt, err)
}

// missingReportError descreve o QA que terminou sem gravar report.md,
// preservando a causa do agente quando houver e apontando os logs.
func (o *Orchestrator) missingReportError(taskID string, cause error) error {
	logs := o.LogDir
	if logs == "" {
		logs = filepath.Join(".valete", "logs")
	}
	err := fmt.Errorf("orchestrator: o QA terminou sem gravar report.md (tarefa %s); logs: %s", taskID, logs)
	if cause != nil {
		return fmt.Errorf("%w; erro do agente: %w", err, cause)
	}
	return err
}

// interruptError descreve a parada da tarefa, distinguindo timeout de
// cancelamento para que a causa fique visível no evento final.
func interruptError(err error) error {
	if errors.Is(err, context.DeadlineExceeded) {
		return fmt.Errorf("orchestrator: timeout da tarefa: %w", err)
	}
	return fmt.Errorf("orchestrator: execução interrompida: %w", err)
}

func (o *Orchestrator) conclude(ctx context.Context, ch chan<- Event, task *state.Task, status state.Status, cause error) {
	task.Status = status
	if err := o.saveTask(ctx, task); err != nil {
		emit(ctx, ch, Event{Kind: EventError, TaskID: task.ID, Err: err})
	}
	emit(ctx, ch, Event{Kind: EventState, TaskID: task.ID, Status: status, Err: cause})
	if cause != nil {
		emit(ctx, ch, Event{Kind: EventError, TaskID: task.ID, Err: cause})
	}
}
