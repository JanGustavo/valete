package opencode

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jangustavo/valete/internal/agent"
)

// modeAliases traduz as grafias aceitas para os modos do Valete.
var modeAliases = map[string]string{
	"accept-edits": "accept-edits",
	"acceptedits":  "accept-edits",
	"auto":         "auto",
	"plan":         "plan",
	"default":      "default",
	"manual":       "default",
	"dont-ask":     "dont-ask",
	"dontask":      "dont-ask",
}

// ModeError indica modo de permissão inválido ou não permitido.
type ModeError struct {
	Mode string
}

func (e *ModeError) Error() string {
	return fmt.Sprintf("opencode: modo de permissão %q inválido; use accept-edits, auto, plan, dont-ask ou default", e.Mode)
}

// Permanent marca modo inválido como erro determinístico sem retry.
func (e *ModeError) Permanent() bool { return true }

// NormalizeMode valida e normaliza o modo de permissão.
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

var semverMajorRe = regexp.MustCompile(`(?:^|[^0-9])v?([0-9]+)\.[0-9]+`)

// ParseMajorVersion extrai a versão major (1, 2, ...) da saída de
// `opencode --version` (ex.: "opencode v2.4.5" -> 2, "1.3.12" -> 1).
// Devolve 0 quando não encontra uma versão reconhecível.
func ParseMajorVersion(raw string) int {
	m := semverMajorRe.FindStringSubmatch(raw)
	if len(m) < 2 {
		return 0
	}
	n, err := strconv.Atoi(m[1])
	if err != nil || n <= 0 {
		return 0
	}
	return n
}

// detectMajorVersion resolve a versão major do binário (cacheada na instância).
func (a *Agent) detectMajorVersion(ctx context.Context) (int, error) {
	a.mu.Lock()
	cached := a.majorVersion
	a.mu.Unlock()
	if cached > 0 {
		return cached, nil
	}

	vCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	stdout, wait, err := a.runner.Start(vCtx, []string{"--version"}, a.workDir, nil)
	if err != nil {
		return 0, a.startError(err)
	}
	raw, _ := io.ReadAll(stdout)
	_ = stdout.Close()
	_, stderr, _ := wait()

	major := ParseMajorVersion(string(raw))
	if major == 0 {
		major = ParseMajorVersion(stderr)
	}
	if major == 0 {
		major = 2 // padrão conservador para builds sem versão parseável
	}

	a.mu.Lock()
	a.majorVersion = major
	a.mu.Unlock()
	return major, nil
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

// argsAndEnv monta a linha de comando e as variáveis de ambiente para um turno
// único, adaptando as flags entre OpenCode v1.x e v2.x.
func (a *Agent) argsAndEnv(req agent.Request, major int) ([]string, []string, error) {
	mode, err := NormalizeMode(a.mode)
	if err != nil {
		return nil, nil, err
	}

	args := []string{"run", "--format", "json"}
	if major >= 2 && a.standalone {
		args = append(args, "--standalone")
	}
	if major >= 2 && a.archived {
		args = append(args, "--archived")
	}
	if req.SessionID != "" {
		args = append(args, "--session", req.SessionID)
	}

	model, effort := a.resolveModelAndEffort(req)
	if major >= 2 {
		if model == "" && effort != "" {
			// No v2 o variant só pode ser enviado junto de --model provider/model#variant.
			model = readConfiguredModel(a.directory(req))
		}
		if model != "" {
			if effort != "" && !strings.Contains(model, "#") {
				model = model + "#" + effort
			}
			args = append(args, "--model", model)
		}
	} else {
		if model != "" {
			args = append(args, "--model", model)
		}
		if effort != "" {
			args = append(args, "--variant", effort)
		}
	}

	agentName := strings.TrimSpace(a.agentName)
	if agentName == "" && mode == "plan" {
		agentName = "plan"
	}
	if agentName != "" {
		args = append(args, "--agent", agentName)
	}

	var env []string
	autoApprove := a.skipPermissions || mode == "auto"
	if autoApprove {
		if major >= 2 {
			args = append(args, "--auto")
		} else {
			env = append(env, `OPENCODE_CONFIG_CONTENT={"permission":{"*":"allow","bash":"allow","edit":"allow"}}`)
		}
	} else {
		rules := append([]string(nil), a.allowRules...)
		if mode != "plan" {
			rules = append(rules, readConfiguredBashAllows(a.directory(req))...)
		}
		cfgJSON, err := permissionConfigJSON(rules, mode)
		if err != nil {
			return nil, nil, err
		}
		env = append(env, "OPENCODE_CONFIG_CONTENT="+cfgJSON)
	}

	args = append(args, "--", req.Prompt)
	return args, env, nil
}

// topLevelTools são ferramentas que podem ser liberadas diretamente pelo nome.
var topLevelTools = map[string]bool{
	"read":      true,
	"edit":      true,
	"write":     true,
	"glob":      true,
	"grep":      true,
	"list":      true,
	"webfetch":  true,
	"websearch": true,
	"skill":     true,
	"patch":     true,
}

// permissionConfigJSON gera o JSON para OPENCODE_CONFIG_CONTENT no formato
// `{"permission": ...}` aceito nativamente no v1 e traduzido automaticamente
// para `permissions` (action: "shell") no v2. O curinga `"*"` sempre vem
// primeiro porque a avaliação usa last-match-wins.
func permissionConfigJSON(rules []string, mode string) (string, error) {
	var (
		bashEntries []string
		seenBash    = make(map[string]bool)
		extraTools  []string
		seenTool    = make(map[string]bool)
	)
	addBash := func(pattern string) {
		if pattern == "" || seenBash[pattern] {
			return
		}
		seenBash[pattern] = true
		bashEntries = append(bashEntries, pattern)
	}
	addTool := func(name string) {
		if name == "" || seenTool[name] {
			return
		}
		seenTool[name] = true
		extraTools = append(extraTools, name)
	}

	for _, raw := range rules {
		rule := normalizeRule(raw)
		if rule == "" {
			continue
		}
		lower := strings.ToLower(rule)
		if topLevelTools[lower] {
			addTool(lower)
			continue
		}
		if rule == "*" {
			addBash("*")
			continue
		}
		addBash(rule)
		if !strings.HasSuffix(rule, "*") {
			addBash(rule + " *")
		}
	}

	var buf bytes.Buffer
	if seenBash["*"] {
		buf.WriteString(`{"permission":{"bash":{"*":"allow"`)
	} else {
		buf.WriteString(`{"permission":{"bash":{"*":"ask"`)
	}
	for _, pat := range bashEntries {
		if pat == "*" {
			continue
		}
		k, err := json.Marshal(pat)
		if err != nil {
			return "", fmt.Errorf("opencode: serializar regra %q: %w", pat, err)
		}
		buf.WriteByte(',')
		buf.Write(k)
		buf.WriteString(`:"allow"`)
	}
	buf.WriteByte('}')

	if mode == "plan" {
		buf.WriteString(`,"edit":"deny","write":"deny"`)
	}
	for _, tool := range extraTools {
		if mode == "plan" && (tool == "edit" || tool == "write") {
			continue
		}
		k, err := json.Marshal(tool)
		if err != nil {
			return "", fmt.Errorf("opencode: serializar ferramenta %q: %w", tool, err)
		}
		buf.WriteByte(',')
		buf.Write(k)
		buf.WriteString(`:"allow"`)
	}
	buf.WriteString(`}}`)
	return buf.String(), nil
}

// normalizeRule limpa espaços e aceita regras no formato "Bash(...)" ou "shell(...)".
func normalizeRule(rule string) string {
	rule = strings.Join(strings.Fields(rule), " ")
	if rule == "" {
		return ""
	}
	for _, prefix := range []string{"Bash(", "bash(", "Shell(", "shell("} {
		if inner, ok := strings.CutPrefix(rule, prefix); ok && strings.HasSuffix(inner, ")") {
			inner = strings.TrimSpace(strings.TrimSuffix(inner, ")"))
			if inner == "*" {
				return "*"
			}
			inner = strings.TrimSpace(strings.TrimSuffix(inner, "*"))
			return inner
		}
	}
	return rule
}

func (a *Agent) directory(req agent.Request) string {
	if req.WorkDir != "" {
		return req.WorkDir
	}
	return a.workDir
}
