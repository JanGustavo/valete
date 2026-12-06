package claude

import (
	"fmt"
	"strings"

	"github.com/jangustavo/valete/internal/agent"
)

// modeAliases traduz as grafias aceitas para os modos do Claude Code.
// bypassPermissions fica de fora de propósito: só via SkipPermissions.
var modeAliases = map[string]string{
	"accept-edits": "acceptEdits",
	"acceptedits":  "acceptEdits",
	"auto":         "auto",
	"plan":         "plan",
	"default":      "default",
	"manual":       "default",
	"dont-ask":     "dontAsk",
	"dontask":      "dontAsk",
}

// ModeError indica modo de permissão inválido ou não permitido.
type ModeError struct {
	Mode string
}

func (e *ModeError) Error() string {
	return fmt.Sprintf("claude: modo de permissão %q inválido; use accept-edits, auto, plan, dont-ask ou default (bypass só com --skip-permissions)", e.Mode)
}

// Permanent marca modo inválido como erro determinístico sem retry.
func (e *ModeError) Permanent() bool { return true }

// NormalizeMode converte mode para o valor de --permission-mode.
func NormalizeMode(mode string) (string, error) {
	key := strings.ToLower(strings.TrimSpace(mode))
	if key == "" {
		return "", nil
	}
	if norm, ok := modeAliases[key]; ok {
		return norm, nil
	}
	return "", &ModeError{Mode: mode}
}

func (a *Agent) resolveModelAndEffort(req agent.Request) (string, string) {
	model := req.Model
	if model == "" {
		model = a.model
	}
	effort := req.Effort
	if effort == "" {
		effort = a.effort
	}
	return model, effort
}

// args monta a linha de comando de um turno único em modo print.
func (a *Agent) args(req agent.Request) ([]string, error) {
	mode, err := NormalizeMode(a.mode)
	if err != nil {
		return nil, err
	}

	args := []string{"-p", req.Prompt, "--output-format", "stream-json", "--verbose"}
	if req.SessionID != "" {
		args = append(args, "--resume", req.SessionID)
	}

	model, effort := a.resolveModelAndEffort(req)
	if model != "" {
		args = append(args, "--model", model)
	}
	if effort != "" {
		args = append(args, "--effort", effort)
	}
	if a.fallbackModel != "" {
		args = append(args, "--fallback-model", a.fallbackModel)
	}
	if mode != "" {
		args = append(args, "--permission-mode", mode)
	}
	if a.skipPermissionsEnabled() {
		args = append(args, "--dangerously-skip-permissions")
	}
	if tools := allowedTools(a.allowRulesSnapshot()); tools != "" {
		args = append(args, "--allowedTools", tools)
	}
	if a.sandbox {
		args = append(args, "--settings", `{"sandbox":{"enabled":true}}`)
	}
	return args, nil
}

// allowedTools converte as regras literais em regras do Claude Code,
// juntas por vírgula: "go test" vira "Bash(go test *)", que também casa o
// comando sem argumentos. Regras já no formato Ferramenta(...) ou nomes de
// ferramenta (ex.: "WebFetch") passam como estão.
func allowedTools(rules []string) string {
	var (
		out  []string
		seen = make(map[string]bool)
	)
	for _, rule := range rules {
		tool := toolRule(rule)
		if tool == "" || seen[tool] {
			continue
		}
		seen[tool] = true
		out = append(out, tool)
	}
	return strings.Join(out, ",")
}

func toolRule(rule string) string {
	rule = strings.Join(strings.Fields(rule), " ")
	if rule == "" {
		return ""
	}
	if isToolRule(rule) {
		return rule
	}
	return "Bash(" + rule + " *)"
}

// isToolRule reconhece "Ferramenta(...)" ou um nome de ferramenta isolado
// começando com maiúscula (ex.: Read, WebFetch).
func isToolRule(rule string) bool {
	if rule[0] < 'A' || rule[0] > 'Z' {
		return false
	}
	if open := strings.IndexByte(rule, '('); open > 0 {
		return strings.HasSuffix(rule, ")")
	}
	return !strings.ContainsAny(rule, " /.")
}

func (a *Agent) directory(req agent.Request) string {
	if req.WorkDir != "" {
		return req.WorkDir
	}
	return a.workDir
}
