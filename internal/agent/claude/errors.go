package claude

import (
	"errors"
	"fmt"
	"github.com/jangustavo/valete/internal/agent"
	"os/exec"
	"strings"
)

// Erros tipados do adapter. Use errors.Is para comparar.
var (
	ErrConversationNotFound = errors.New("claude: sessão não encontrada")
	ErrAgentFailed          = errors.New("claude: agente falhou")
	ErrMaxTurns             = errors.New("claude: limite de turnos atingido")
	ErrTimeout              = errors.New("claude: tempo do turno esgotado")
	ErrBinaryNotFound       = errors.New("claude: binário não encontrado no PATH")
	ErrPermissionDenied     = errors.New("claude: permissão negada no modo headless")
	ErrAuth                 = errors.New("claude: falha de autenticação")
)

// PermissionDeniedError lista as ferramentas e os comandos que o Claude
// Code negou e sugere --allow para os segmentos ainda não cobertos.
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
		msg += `; use --allow "<Ferramenta>" para liberar`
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
// na ordem em que apareceram e sem repetição. Ferramentas negadas sem
// comando (ex.: WebFetch) são sugeridas pelo nome.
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

// splitCommand divide comandos encadeados (&&, ||, ;, |, &, quebras de
// linha) em segmentos simples, preservando redirecionamentos como 2>&1.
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

// coveredByRules informa se o segmento casa com alguma regra literal
// (prefixo por palavra) ou com uma regra Bash(<prefixo> *) / Ferramenta.
func coveredByRules(segment string, rules []string) bool {
	segment = strings.Join(strings.Fields(segment), " ")
	for _, rule := range rules {
		rule = strings.Join(strings.Fields(rule), " ")
		if inner, ok := strings.CutPrefix(rule, "Bash("); ok && strings.HasSuffix(inner, ")") {
			inner = strings.TrimSuffix(inner, ")")
			if inner == "*" {
				return true
			}
			rule = strings.TrimSuffix(strings.TrimSuffix(inner, "*"), " ")
		}
		if rule == "" {
			continue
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

// Unwrap permite errors.Is(err, ErrAgentFailed).
func (e *AgentFailedError) Unwrap() error { return ErrAgentFailed }

// ConversationNotFoundError indica que a sessão pedida em --resume não existe.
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

// Unwrap permite errors.Is(err, ErrConversationNotFound).
func (e *ConversationNotFoundError) Unwrap() error { return ErrConversationNotFound }

// ConversationNotFound sinaliza sessão inexistente para o orquestrador.
func (e *ConversationNotFoundError) ConversationNotFound() bool { return true }

// BinaryNotFoundError indica que o executável do claude não foi encontrado.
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

// AuthError indica credencial ausente, expirada ou inválida.
type AuthError struct {
	Detail string
}

func (e *AuthError) Error() string {
	msg := ErrAuth.Error() + `; rode "claude" e faça /login`
	if detail := strings.TrimSpace(e.Detail); detail != "" {
		msg += ": " + truncate(detail)
	}
	return msg
}

// Unwrap permite errors.Is(err, ErrAuth).
func (e *AuthError) Unwrap() error { return ErrAuth }

// Permanent indica que repetir sem autenticar não resolve.
func (e *AuthError) Permanent() bool { return true }

// ResultError traduz um result terminal que não foi sucesso.
type ResultError struct {
	Kind    error
	Subtype string
	Message string
}

func (e *ResultError) Error() string {
	msg := e.Kind.Error()
	if e.Subtype != "" {
		msg += fmt.Sprintf(" (subtype %s)", e.Subtype)
	}
	if detail := strings.TrimSpace(e.Message); detail != "" {
		msg += ": " + truncate(detail)
	}
	return msg
}

// Unwrap permite errors.Is contra ErrMaxTurns ou ErrAgentFailed.
func (e *ResultError) Unwrap() error { return e.Kind }

// isAuthFailure reconhece mensagens de credencial inválida ou ausente.
func isAuthFailure(status, text string) bool {
	if status == "401" || status == "403" {
		return true
	}
	lower := strings.ToLower(text)
	return strings.Contains(lower, "/login") ||
		strings.Contains(lower, "invalid api key") ||
		strings.Contains(lower, "not logged in") ||
		strings.Contains(lower, "authentication_error")
}

// isNotFound reconhece a mensagem de sessão inexistente do --resume.
func isNotFound(text string) bool {
	return strings.Contains(strings.ToLower(text), "no conversation found")
}

// truncate limita o detalhe exibido na mensagem de erro.
func truncate(s string) string {
	const limit = 300
	runes := []rune(s)
	if len(runes) <= limit {
		return s
	}
	return string(runes[:limit-1]) + "…"
}

// startError traduz a falha ao iniciar o processo.
func (a *Agent) startError(err error) error {
	if errors.Is(err, exec.ErrNotFound) {
		return &BinaryNotFoundError{Bin: a.bin}
	}
	return err
}
