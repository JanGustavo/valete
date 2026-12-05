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
)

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
		return fmt.Errorf("%w: %s", ErrBinaryNotFound, bin)
	}
	return err
}
