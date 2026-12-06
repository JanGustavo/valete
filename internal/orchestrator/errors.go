package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"github.com/jangustavo/valete/internal/agent"
	"path/filepath"
	"strings"

	"github.com/jangustavo/valete/internal/state"
)

// permanentError indica erro determinístico que não melhora com novas
// tentativas (binário ausente, permissão negada, credencial inválida).
type permanentError interface {
	Permanent() bool
}

// conversationNotFoundError indica que o SessionID informado não existe mais.
type conversationNotFoundError interface {
	ConversationNotFound() bool
}

// permissionDeniedError é implementada por adapters que sabem qual comando
// foi negado e quais regras --allow sugerir.
type permissionDeniedError interface {
	PermissionDenied() bool
	AllowSuggestions() []string
}

func isPermanentError(err error) bool {
	var p permanentError
	return errors.As(err, &p) && p.Permanent()
}

func isConversationNotFoundError(err error) bool {
	var c conversationNotFoundError
	return errors.As(err, &c) && c.ConversationNotFound()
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

// withResumeHint acrescenta ao erro final como retomar a tarefa sem perder o
// trabalho já feito; em falhas de permissão, inclui os --allow sugeridos.
func (o *Orchestrator) withResumeHint(taskID string, cause error) error {
	hint := fmt.Sprintf("para retomar sem perder o trabalho do Dev: valete resume %s", taskID)

	var denied permissionDeniedError
	if errors.As(cause, &denied) && denied.PermissionDenied() {
		suggestions := denied.AllowSuggestions()
		if len(suggestions) == 0 {
			hint += ` --allow "<cmd>"`
		}
		for _, suggestion := range suggestions {
			hint += " --allow " + agent.QuoteArg(suggestion)
		}
		if len(suggestions) > 0 {
			hint += fmt.Sprintf(`; para liberar sempre, adicione "allow": [%s] ao papel em .valete/config.json`, quotedList(suggestions))
		}
	}

	return fmt.Errorf("%w; %s", cause, hint)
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
	if cause != nil {
		cause = o.withResumeHint(task.ID, cause)
	}
	task.Status = status
	if cause != nil {
		task.LastError = cause.Error()
	} else {
		task.LastError = ""
	}
	if err := o.saveTask(ctx, task); err != nil {
		emit(ctx, ch, Event{Kind: EventError, TaskID: task.ID, Err: err})
	}
	emit(ctx, ch, Event{Kind: EventState, TaskID: task.ID, Status: status, Err: cause})
	if cause != nil {
		emit(ctx, ch, Event{Kind: EventError, TaskID: task.ID, Err: cause})
	}
}

func quotedList(items []string) string {
	q := make([]string, len(items))
	for i, it := range items {
		q[i] = fmt.Sprintf("%q", it)
	}
	return strings.Join(q, ", ")
}
