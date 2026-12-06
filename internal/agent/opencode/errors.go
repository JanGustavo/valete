package opencode

import (
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/jangustavo/valete/internal/agent"
)

// Erros tipados do adapter. Use errors.Is para comparar.
var (
	ErrConversationNotFound = errors.New("opencode: sessão não encontrada")
	ErrAgentFailed          = errors.New("opencode: agente falhou")
	ErrTimeout              = errors.New("opencode: tempo do turno esgotado")
	ErrBinaryNotFound       = errors.New("opencode: binário não encontrado no PATH")
	ErrPermissionDenied     = errors.New("opencode: permissão negada no modo headless")
	ErrAuth                 = errors.New("opencode: falha de autenticação")
	ErrRateLimit            = errors.New("opencode: limite de uso atingido")
)

// PermissionDeniedError lista as ferramentas e os comandos que o OpenCode
// negou e sugere --allow para os segmentos ainda não cobertos.
type PermissionDeniedError struct {
	Tools    []string
	Commands []string
	Rules    []string
}

func (e *PermissionDeniedError) Error() string {
	msg := ErrPermissionDenied.Error()
	switch {
	case len(e.Commands) == 1:
		msg += ": comando negado: " + e.Commands[0]
	case len(e.Commands) > 1:
		msg += ": comandos negados: " + strings.Join(e.Commands, "; ")
	case len(e.Tools) > 0:
		msg += ": ferramentas negadas: " + strings.Join(e.Tools, ", ")
	}
	if suggestions := e.AllowSuggestions(); len(suggestions) > 0 {
		flags := make([]string, 0, len(suggestions))
		for _, s := range suggestions {
			flags = append(flags, "--allow "+agent.QuoteArg(s))
		}
		msg += ". Tente: " + strings.Join(flags, ", ")
	} else if len(e.Commands) == 0 {
		msg += `; use --allow "<comando>" para liberar`
	}
	return msg
}

// Unwrap permite errors.Is(err, ErrPermissionDenied).
func (e *PermissionDeniedError) Unwrap() error { return ErrPermissionDenied }

// Permanent indica erro determinístico que não se resolve repetindo.
func (e *PermissionDeniedError) Permanent() bool { return true }

// PermissionDenied sinaliza ao orquestrador que a falha é de permissão.
func (e *PermissionDeniedError) PermissionDenied() bool { return true }

// AllowSuggestions devolve os segmentos de comando não cobertos por Rules,
// na ordem em que apareceram e sem repetição.
func (e *PermissionDeniedError) AllowSuggestions() []string {
	var (
		out  []string
		seen = make(map[string]bool)
	)
	add := func(s string) {
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	for _, command := range e.Commands {
		for _, segment := range splitCommand(command) {
			if !coveredByRules(segment, e.Rules) {
				add(agent.SuggestRule(segment))
			}
		}
	}
	if len(e.Commands) == 0 {
		for _, tool := range e.Tools {
			if !coveredByRules(tool, e.Rules) {
				add(tool)
			}
		}
	}
	return out
}

// splitCommand divide comandos encadeados (&&, ||, ;, |, &, quebras de linha)
// em segmentos simples, preservando redirecionamentos como 2>&1.
func splitCommand(command string) []string {
	var parts []string
	var cur strings.Builder
	flush := func() {
		parts = append(parts, cur.String())
		cur.Reset()
	}

	for i := 0; i < len(command); i++ {
		ch := command[i]
		switch ch {
		case ';', '\n':
			flush()
		case '|':
			flush()
			if i+1 < len(command) && (command[i+1] == '|' || command[i+1] == '&') {
				i++
			}
		case '&':
			if (i > 0 && (command[i-1] == '>' || command[i-1] == '<')) || (i+1 < len(command) && command[i+1] == '>') {
				cur.WriteByte(ch)
				continue
			}
			flush()
			if i+1 < len(command) && command[i+1] == '&' {
				i++
			}
		default:
			cur.WriteByte(ch)
		}
	}
	flush()

	out := make([]string, 0, len(parts))
	for _, segment := range parts {
		if normalized := strings.Join(strings.Fields(segment), " "); normalized != "" {
			out = append(out, normalized)
		}
	}
	return out
}

// coveredByRules informa se o segmento casa com alguma regra configurada.
func coveredByRules(segment string, rules []string) bool {
	segment = strings.Join(strings.Fields(segment), " ")
	for _, raw := range rules {
		rule := normalizeRule(raw)
		if rule == "" {
			continue
		}
		if rule == "*" {
			return true
		}
		if segment == rule || strings.HasPrefix(segment, rule+" ") {
			return true
		}
	}
	return false
}

// AgentFailedError carrega o exit code e o stderr de uma falha de execução.
type AgentFailedError struct {
	ExitCode int
	Stderr   string
}

func (e *AgentFailedError) Error() string {
	msg := fmt.Sprintf("%s (exit %d)", ErrAgentFailed, e.ExitCode)
	if detail := strings.TrimSpace(e.Stderr); detail != "" {
		msg += ": " + truncate(detail)
	}
	return msg
}

func (e *AgentFailedError) Unwrap() error { return ErrAgentFailed }

// StreamError traduz um evento `type: "error"` emitido no NDJSON.
type StreamError struct {
	Code    string
	Message string
}

func (e *StreamError) Error() string {
	msg := ErrAgentFailed.Error()
	if e.Code != "" {
		msg += fmt.Sprintf(" (%s)", e.Code)
	}
	if detail := strings.TrimSpace(e.Message); detail != "" {
		msg += ": " + truncate(detail)
	}
	return msg
}

func (e *StreamError) Unwrap() error { return ErrAgentFailed }

// RateLimitError indica erro 429 / cota gratuita esgotada no provider.
type RateLimitError struct {
	Code       string
	Message    string
	RetryAfter time.Duration
}

func (e *RateLimitError) Error() string {
	msg := ErrRateLimit.Error()
	if e.Code != "" {
		msg += fmt.Sprintf(" (%s)", e.Code)
	}
	if detail := strings.TrimSpace(e.Message); detail != "" {
		msg += ": " + truncate(detail)
	}
	if e.RetryAfter > 0 {
		msg += fmt.Sprintf(" (tente novamente em %s)", e.RetryAfter.Round(time.Second))
	}
	return msg
}

func (e *RateLimitError) Unwrap() error { return ErrRateLimit }

// ConversationNotFoundError indica que a sessão pedida em --session não existe.
type ConversationNotFoundError struct {
	SessionID string
	Detail    string
}

func (e *ConversationNotFoundError) Error() string {
	msg := fmt.Sprintf("%s %q", ErrConversationNotFound, e.SessionID)
	if detail := strings.TrimSpace(e.Detail); detail != "" {
		msg += ": " + truncate(detail)
	}
	return msg
}

func (e *ConversationNotFoundError) Unwrap() error              { return ErrConversationNotFound }
func (e *ConversationNotFoundError) ConversationNotFound() bool { return true }

// BinaryNotFoundError indica que o executável do opencode não foi encontrado.
type BinaryNotFoundError struct {
	Bin string
}

func (e *BinaryNotFoundError) Error() string {
	return fmt.Sprintf("%s: %s", ErrBinaryNotFound, e.Bin)
}

func (e *BinaryNotFoundError) Unwrap() error   { return ErrBinaryNotFound }
func (e *BinaryNotFoundError) Permanent() bool { return true }

// AuthError indica credencial ausente, expirada ou inválida no OpenCode.
type AuthError struct {
	Detail string
}

func (e *AuthError) Error() string {
	msg := ErrAuth.Error() + `; rode "opencode auth login" ou verifique a chave do provider`
	if detail := strings.TrimSpace(e.Detail); detail != "" {
		msg += ": " + truncate(detail)
	}
	return msg
}

func (e *AuthError) Unwrap() error   { return ErrAuth }
func (e *AuthError) Permanent() bool { return true }

func isAuthFailure(status int, code, text string) bool {
	if status == 401 || status == 403 {
		return true
	}
	lower := strings.ToLower(code + " " + text)
	return strings.Contains(lower, "unauthorized") ||
		strings.Contains(lower, "invalid api key") ||
		strings.Contains(lower, "authentication") ||
		strings.Contains(lower, "not authenticated") ||
		strings.Contains(lower, "missing api key") ||
		strings.Contains(lower, "provider.auth")
}

func isRateLimitFailure(status int, code, text string) bool {
	if status == 429 {
		return true
	}
	lower := strings.ToLower(code + " " + text)
	return strings.Contains(lower, "free-limit") ||
		strings.Contains(lower, "rate limit") ||
		strings.Contains(lower, "rate_limit") ||
		strings.Contains(lower, "usage limit")
}

func isNotFound(text string) bool {
	lower := strings.ToLower(text)
	return strings.Contains(lower, "session not found") ||
		strings.Contains(lower, "no session found") ||
		strings.Contains(lower, "notfounderror")
}

func isPermissionFailure(text string) bool {
	lower := strings.ToLower(text)
	return strings.Contains(lower, "permission denied") ||
		strings.Contains(lower, "cannot ask the user for permission") ||
		strings.Contains(lower, "permission requested") ||
		strings.Contains(lower, "request was rejected")
}

func truncate(s string) string {
	const limit = 300
	runes := []rune(s)
	if len(runes) <= limit {
		return s
	}
	return string(runes[:limit-1]) + "…"
}

func (a *Agent) startError(err error) error {
	if errors.Is(err, exec.ErrNotFound) {
		return &BinaryNotFoundError{Bin: a.bin}
	}
	return err
}
