// Package orchestrator executa o loop dev↔QA sobre agent.Agent, mantendo o
// estado da tarefa e lendo/gravando os arquivos de handoff.
package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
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

// ContextHandoff lê o contexto central vivo do projeto (.valete/context.md).
type ContextHandoff interface {
	ReadContext(ctx context.Context) (string, error)
}

// RoleContextHandoff lê contextos específicos por papel ("dev" ou "qa").
type RoleContextHandoff interface {
	ReadRoleContext(ctx context.Context, scope string) (string, error)
}

// TaskMeta guarda metadados opcionais gravados na tarefa para permitir retomada.
type TaskMeta struct {
	WorkDir  string
	DevAgent string
	QAAgent  string
	DevModel string
	QAModel  string
}

// Orchestrator conduz a troca dev↔QA de uma tarefa. Ele nunca chama modelo:
// conversa apenas com agent.Agent.
type Orchestrator struct {
	Dev                 agent.Agent
	QA                  agent.Agent
	Store               state.Store
	Handoff             Handoff
	MaxAttempts         int
	Timeout             time.Duration
	LogDir              string
	Meta                TaskMeta
	DiffSnapshot        func(ctx context.Context) string
	DisablePersistentQA bool
	OnPermissionGrant   func(ctx context.Context, role string, rules []string, decision PermissionDecision) error
}

// Run inicia uma nova tarefa e devolve o canal de eventos para a UI.
// O consumidor deve drenar o canal até o fechamento.
func (o *Orchestrator) Run(ctx context.Context, goal string) (<-chan Event, error) {
	if err := o.validate(); err != nil {
		return nil, err
	}

	var projectQASession string
	if !o.DisablePersistentQA {
		if qs, ok := o.Store.(state.QASessionStore); ok {
			projectQASession, _ = qs.GetProjectQASession(ctx, o.QA.Name())
		}
	}

	task := state.Task{
		ID:        newTaskID(),
		Goal:      goal,
		Status:    state.StatusRunning,
		QASession: projectQASession,
		WorkDir:   o.Meta.WorkDir,
		DevAgent:  o.Meta.DevAgent,
		QAAgent:   o.Meta.QAAgent,
		DevModel:  o.Meta.DevModel,
		QAModel:   o.Meta.QAModel,
		UpdatedAt: time.Now().UTC(),
	}

	ch := make(chan Event, 64)
	go func() {
		defer close(ch)
		o.runNew(ctx, task, ch)
	}()
	return ch, nil
}

// Resume retoma uma tarefa existente não concluída preservando ID, objetivo,
// sessões anteriores e problemas do último report.md.
func (o *Orchestrator) Resume(ctx context.Context, taskID string) (<-chan Event, error) {
	if err := o.validate(); err != nil {
		return nil, err
	}
	task, err := o.Store.Get(ctx, taskID)
	if err != nil {
		return nil, fmt.Errorf("orchestrator: retomar tarefa %s: %w", taskID, err)
	}
	if task.Status == state.StatusCompleted {
		return nil, fmt.Errorf("orchestrator: tarefa %s já está %s", taskID, state.StatusCompleted)
	}

	var problems []string
	if report, err := o.Handoff.ReadReport(ctx, task.ID); err == nil && report.Status == handoff.StatusFailed {
		problems = reportFeedback(report)
	}
	prevErr := task.LastError
	if len(problems) > 0 && strings.Contains(prevErr, "QA reprovou") {
		prevErr = ""
	}
	task.Status = state.StatusRunning
	task.LastError = ""

	ch := make(chan Event, 64)
	go func() {
		defer close(ch)
		o.executeLoop(ctx, task, task.Attempts, problems, prevErr, ch)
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

func (o *Orchestrator) runNew(ctx context.Context, task state.Task, ch chan<- Event) {
	persist := context.WithoutCancel(ctx)
	if err := o.Store.Save(persist, task); err != nil {
		emit(persist, ch, Event{Kind: EventError, TaskID: task.ID, Err: fmt.Errorf("orchestrator: criar tarefa: %w", err)})
		return
	}
	o.executeLoop(ctx, task, 0, nil, "", ch)
}

func (o *Orchestrator) executeLoop(ctx context.Context, task state.Task, baseAttempt int, problems []string, prevErr string, ch chan<- Event) {
	persist := context.WithoutCancel(ctx)
	emit(persist, ch, Event{Kind: EventState, TaskID: task.ID, Status: state.StatusRunning})

	runCtx := ctx
	if o.Timeout > 0 {
		var cancel context.CancelFunc
		runCtx, cancel = context.WithTimeout(ctx, o.Timeout)
		defer cancel()
	}

	maxAttempts := o.maxAttempts()
	var lastErr error

	for i := 1; i <= maxAttempts; i++ {
		if err := runCtx.Err(); err != nil {
			o.conclude(persist, ch, &task, state.StatusFailed, interruptError(err))
			return
		}

		attempt := baseAttempt + i
		task.Attempts = attempt
		task.Status = state.StatusRunning
		if err := o.saveTask(persist, &task); err != nil {
			emit(persist, ch, Event{Kind: EventError, TaskID: task.ID, Err: err})
			return
		}
		emit(runCtx, ch, Event{Kind: EventAttempt, TaskID: task.ID, Attempt: attempt})
		emit(runCtx, ch, Event{Kind: EventState, TaskID: task.ID, Status: state.StatusRunning})

		// Dev implementa.
		projectCtx := o.readProjectContext(runCtx)
		devCtx := composePromptContext(projectCtx, "## Contexto específico do Dev (.valete/dev-context.md)", o.readRoleContext(runCtx, "dev"))
		qaCtx := composePromptContext(projectCtx, "## Contexto específico do QA (.valete/qa-context.md)", o.readRoleContext(runCtx, "qa"))
		emit(runCtx, ch, Event{Kind: EventState, TaskID: task.ID, Status: state.StatusWaiting})
		dev := o.runTurnWithPermissions(runCtx, persist, &task, o.Dev, "dev", devPromptWithContext(task.Goal, attempt, baseAttempt+maxAttempts, problems, prevErr, devCtx), &task.DevSession, ch)

		if err := runCtx.Err(); err != nil {
			_ = o.saveTask(persist, &task)
			o.conclude(persist, ch, &task, state.StatusFailed, interruptError(err))
			return
		}
		if dev.err != nil {
			if isConversationNotFoundError(dev.err) {
				task.DevSession = ""
			}
			lastErr = agentError("dev", attempt, dev.err)
			prevErr = lastErr.Error()
			_ = o.saveTask(persist, &task)
			emit(runCtx, ch, Event{Kind: EventError, TaskID: task.ID, Role: "dev", Attempt: attempt, Err: lastErr})
			if isPermanentError(dev.err) {
				o.conclude(persist, ch, &task, state.StatusFailed, lastErr)
				return
			}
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

		// Grava o brief enriquecido e deixa o QA validar.
		var diffSummary string
		if o.DiffSnapshot != nil {
			diffSummary = o.DiffSnapshot(runCtx)
		}
		brief := briefContent(task.Goal, attempt, dev.text, problems, diffSummary)
		if err := o.Handoff.WriteBrief(runCtx, task.ID, brief); err != nil {
			lastErr = fmt.Errorf("orchestrator: gravar brief: %w", err)
			prevErr = lastErr.Error()
			emit(runCtx, ch, Event{Kind: EventError, TaskID: task.ID, Err: lastErr})
			continue
		}

		emit(runCtx, ch, Event{Kind: EventState, TaskID: task.ID, Status: state.StatusWaiting})
		continuedQA := task.QASession != ""
		qa := o.runTurnWithPermissions(runCtx, persist, &task, o.QA, "qa", qaPromptWithContext(task, qaCtx, continuedQA), &task.QASession, ch)

		if err := runCtx.Err(); err != nil {
			_ = o.saveTask(persist, &task)
			o.conclude(persist, ch, &task, state.StatusFailed, interruptError(err))
			return
		}
		if qa.err != nil {
			if isConversationNotFoundError(qa.err) {
				task.QASession = ""
				o.saveProjectQASession(persist, "")
			}
			lastErr = agentError("qa", attempt, qa.err)
			if _, reportErr := o.Handoff.ReadReport(runCtx, task.ID); errors.Is(reportErr, fs.ErrNotExist) {
				lastErr = o.missingReportError(task.ID, lastErr)
			}
			prevErr = lastErr.Error()
			_ = o.saveTask(persist, &task)
			emit(runCtx, ch, Event{Kind: EventError, TaskID: task.ID, Role: "qa", Attempt: attempt, Err: lastErr})
			if isPermanentError(qa.err) {
				o.conclude(persist, ch, &task, state.StatusFailed, lastErr)
				return
			}
			continue
		}
		if task.QASession != "" {
			o.saveProjectQASession(persist, task.QASession)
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
			prevErr = lastErr.Error()
			emit(runCtx, ch, Event{Kind: EventError, TaskID: task.ID, Err: lastErr})
			continue
		}
		if report.Status == handoff.StatusPassed {
			o.conclude(persist, ch, &task, state.StatusCompleted, nil)
			return
		}

		problems = reportFeedback(report)
		prevErr = ""
		lastErr = fmt.Errorf("orchestrator: QA reprovou a tentativa %d", attempt)
	}

	cause := fmt.Errorf("orchestrator: %d tentativas esgotadas; intervenção humana necessária", maxAttempts)
	if lastErr != nil {
		cause = fmt.Errorf("%w: %w", cause, lastErr)
	}
	o.conclude(persist, ch, &task, state.StatusFailed, cause)
}

func reportFeedback(report handoff.Report) []string {
	var out []string
	if report.Decision != "" {
		out = append(out, "Decisão do QA: "+report.Decision)
	}
	if len(report.Problems) > 0 {
		return append(out, report.Problems...)
	}
	if body := strings.TrimSpace(report.Body); body != "" {
		return append(out, body)
	}
	if len(out) > 0 {
		return out
	}
	return []string{"QA reprovou sem detalhar problemas"}
}

func (o *Orchestrator) readProjectContext(ctx context.Context) string {
	if ch, ok := o.Handoff.(ContextHandoff); ok {
		raw, err := ch.ReadContext(ctx)
		if err == nil {
			return raw
		}
	}
	return ""
}

func (o *Orchestrator) readRoleContext(ctx context.Context, scope string) string {
	if rch, ok := o.Handoff.(RoleContextHandoff); ok {
		raw, err := rch.ReadRoleContext(ctx, scope)
		if err == nil {
			return raw
		}
	}
	return ""
}

func (o *Orchestrator) saveProjectQASession(ctx context.Context, sessionID string) {
	if o.DisablePersistentQA {
		return
	}
	if qs, ok := o.Store.(state.QASessionStore); ok {
		_ = qs.SaveProjectQASession(ctx, o.QA.Name(), sessionID)
	}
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
			case agent.EventStepDone:
				emitProgress(ctx, ch, taskID, role, ev.Usage)
			case agent.EventTool:
				emit(ctx, ch, Event{Kind: EventTool, TaskID: taskID, Role: role, Text: ev.Text})
			case agent.EventThinking:
				emit(ctx, ch, Event{Kind: EventThinking, TaskID: taskID, Role: role, Text: ev.Text})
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
