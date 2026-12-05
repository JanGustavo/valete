package agy

import (
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// Erros tipados do adapter. Use errors.Is para comparar.
var (
	ErrConversationNotFound = errors.New("agy: conversa não encontrada")
	ErrAgentFailed          = errors.New("agy: agente falhou")
	ErrTimeout              = errors.New("agy: tempo de impressão esgotado")
	ErrInterrupted          = errors.New("agy: execução interrompida")
	ErrBinaryNotFound       = errors.New("agy: binário não encontrado no PATH")
	ErrPermissionDenied     = errors.New("agy: permissão negada no modo headless")
)

// PermissionDeniedError lista as ações que o agy negou e sugere --allow.
type PermissionDeniedError struct {
	Actions []string
	Stderr  string
}

func (e *PermissionDeniedError) Error() string {
	msg := ErrPermissionDenied.Error()
	if len(e.Actions) > 0 {
		msg += ": ações negadas: " + strings.Join(e.Actions, ", ")
	}
	msg += `; use --allow "<comando>" para liberar o comando`
	if detail := strings.TrimSpace(e.Stderr); detail != "" {
		msg += " (stderr: " + truncateStderr(detail) + ")"
	}
	return msg
}

// Unwrap permite errors.Is(err, ErrPermissionDenied).
func (e *PermissionDeniedError) Unwrap() error { return ErrPermissionDenied }

// Permanent indica erro determinístico que não se resolve repetindo a chamada.
func (e *PermissionDeniedError) Permanent() bool { return true }

// truncateStderr limita o stderr exibido na mensagem de erro.
func truncateStderr(s string) string {
	const limit = 300
	runes := []rune(s)
	if len(runes) <= limit {
		return s
	}
	return string(runes[:limit-1]) + "…"
}

// AgentFailedError carrega o exit code e o stderr de uma falha de execução.
type AgentFailedError struct {
	ExitCode int
	Stderr   string
}

func (e *AgentFailedError) Error() string {
	msg := fmt.Sprintf("%s (exit %d)", ErrAgentFailed, e.ExitCode)
	if detail := strings.TrimSpace(e.Stderr); detail != "" {
		msg += ": " + detail
	}
	return msg
}

// Unwrap permite errors.Is(err, ErrAgentFailed).
func (e *AgentFailedError) Unwrap() error { return ErrAgentFailed }

// ConversationNotFoundError indica que a sessão pedida não existe.
type ConversationNotFoundError struct {
	SessionID string
	Stderr    string
}

func (e *ConversationNotFoundError) Error() string {
	msg := fmt.Sprintf("%s %q", ErrConversationNotFound, e.SessionID)
	if detail := strings.TrimSpace(e.Stderr); detail != "" {
		msg += ": " + detail
	}
	return msg
}

// Unwrap permite errors.Is(err, ErrConversationNotFound).
func (e *ConversationNotFoundError) Unwrap() error { return ErrConversationNotFound }

// ConversationNotFound sinaliza sessão inexistente para o orquestrador.
func (e *ConversationNotFoundError) ConversationNotFound() bool { return true }

// BinaryNotFoundError indica que o executável do agente não foi encontrado.
type BinaryNotFoundError struct {
	Bin string
}

func (e *BinaryNotFoundError) Error() string {
	return fmt.Sprintf("%s: %s", ErrBinaryNotFound, e.Bin)
}

// Unwrap permite errors.Is(err, ErrBinaryNotFound).
func (e *BinaryNotFoundError) Unwrap() error { return ErrBinaryNotFound }

// Permanent indica erro determinístico sem o binário instalado.
func (e *BinaryNotFoundError) Permanent() bool { return true }

// ResultError traduz um result terminal que não foi SUCCESS limpo.
type ResultError struct {
	Kind    error
	Status  string
	Reason  string
	Message string
	Partial string
}

func (e *ResultError) Error() string {
	msg := e.Kind.Error()
	if e.Status != "" {
		msg += fmt.Sprintf(" (status %s)", e.Status)
	}
	if e.Reason != "" {
		msg += fmt.Sprintf(" (finished_reason %s)", e.Reason)
	}
	if e.Message != "" {
		msg += ": " + e.Message
	}
	if partial := strings.TrimSpace(e.Partial); partial != "" {
		msg += " (parcial: " + partial + ")"
	}
	return msg
}

// Unwrap permite errors.Is contra ErrTimeout, ErrInterrupted ou
// ErrAgentFailed.
func (e *ResultError) Unwrap() error { return e.Kind }

// permissionDeniedError detecta a negação automática do modo headless:
// denied_actions preenchido, ou response vazia com o aviso no stderr.
func permissionDeniedError(res *wireResult, stderr string) error {
	actions := make([]string, 0, len(res.DeniedActions))
	for _, denied := range res.DeniedActions {
		name := strings.TrimSpace(denied.DisplayName)
		if name == "" {
			name = strings.TrimSpace(denied.Action)
		}
		if name != "" {
			actions = append(actions, name)
		}
	}
	if len(actions) > 0 {
		return &PermissionDeniedError{Actions: actions, Stderr: stderr}
	}
	if strings.TrimSpace(res.Response) == "" && strings.Contains(stderr, "headless mode cannot prompt") {
		return &PermissionDeniedError{Stderr: stderr}
	}
	return nil
}

// resultError classifica um result terminal.
func resultError(res *wireResult) error {
	err := &ResultError{
		Status:  res.Status,
		Reason:  res.FinishedReason,
		Message: res.Error,
		Partial: res.Response,
	}
	switch res.FinishedReason {
	case "print_timeout":
		err.Kind = ErrTimeout
	case "interrupted":
		err.Kind = ErrInterrupted
	default:
		err.Kind = ErrAgentFailed
	}
	return err
}

// processError traduz uma saída diferente de zero em AgentFailedError.
func processError(exitCode int, stderr string) error {
	return &AgentFailedError{ExitCode: exitCode, Stderr: stderr}
}

// exitError classifica a falha de execução: se uma conversa foi pedida e o
// stream terminou sem init, o agy saiu imediatamente sem criar sessão, o que
// caracteriza conversa inexistente.
func exitError(sessionID string, sawInit bool, exitCode int, stderr string) error {
	if sessionID != "" && !sawInit {
		return &ConversationNotFoundError{SessionID: sessionID, Stderr: stderr}
	}
	return processError(exitCode, stderr)
}

// startError traduz a falha ao iniciar o processo.
func (a *Agent) startError(err error) error {
	if errors.Is(err, exec.ErrNotFound) {
		bin := a.bin
		if bin == "" {
			bin = "agy"
		}
		return &BinaryNotFoundError{Bin: bin}
	}
	return err
}
