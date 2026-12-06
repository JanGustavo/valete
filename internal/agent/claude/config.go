package claude

import (
	"strings"
	"sync"
	"time"

	"github.com/jangustavo/valete/internal/agent"
)

// DefaultAllowRules são os comandos liberados no modo headless por padrão.
// Cada regra literal vira "Bash(<regra> *)" em --allowedTools. Comandos de
// rede (go get, go mod tidy, go install) ficam fora: para liberá-los use
// --allow ou .valete/config.json.
func DefaultAllowRules() []string {
	return append([]string{
		"go build",
		"go test",
		"go vet",
		"go run",
		"go fmt",
		"gofmt",
		"go version",
		"go env",
		"go list",
		"go mod init",
		"mkdir",
		"pwd",
		"ls",
		"cat",
		"find",
		"git status",
		"git diff",
	}, agent.ReadOnlyAllowRules()...)
}

// DefaultTurnTimeout limita um turno do claude quando Config.TurnTimeout é zero.
const DefaultTurnTimeout = 15 * time.Minute

// Config configura o adapter do Claude Code.
type Config struct {
	// Bin é o caminho do claude. Vazio usa "claude" do PATH.
	Bin string

	// Model é o alias ou ID do modelo (ex.: sonnet, opus, claude-opus-5-5).
	// Vazio usa o modelo padrão do Claude Code.
	Model string

	// Effort é o esforço (low|medium|high|xhigh|max). Vazio usa o padrão.
	Effort string

	// FallbackModel é repassado a --fallback-model quando preenchido.
	FallbackModel string

	// Mode é o modo de permissão. Aceita as grafias do Valete
	// (accept-edits, auto, plan, dont-ask, default) e as do Claude Code
	// (acceptEdits, dontAsk). bypassPermissions só via SkipPermissions.
	Mode string

	// Sandbox liga o sandbox de Bash do Claude Code via --settings. Fica
	// desligado por padrão porque o sandbox bloqueia escrita fora do
	// projeto (ex.: cache do go build).
	Sandbox bool

	// TurnTimeout limita um turno. Zero usa DefaultTurnTimeout.
	TurnTimeout time.Duration

	// WorkDir é o diretório de trabalho do processo.
	WorkDir string

	// LogDir grava um arquivo por turno (args, NDJSON e stderr).
	// Vazio desliga o log.
	LogDir string

	// Role identifica o agente nos nomes dos logs: "dev" ou "qa".
	Role string

	// Runner substitui a execução do processo (usado em testes). Nil usa
	// ExecRunner{Bin: Bin}.
	Runner Runner

	// AllowRules são comandos literais liberados no modo headless. Regras
	// já no formato do Claude Code (ex.: "Bash(npm run *)", "WebFetch")
	// passam sem alteração. Nil usa DefaultAllowRules; vazio não libera nada.
	AllowRules []string

	// SkipPermissions passa --dangerously-skip-permissions. É opt-in
	// explícito e nunca fica ligado por padrão.
	SkipPermissions bool
}

// DefaultConfig devolve os defaults seguros: modo acceptEdits, timeout de
// 15 minutos por turno e as regras de permissão padrão.
func DefaultConfig() Config {
	return Config{
		Bin:         "claude",
		Mode:        "accept-edits",
		TurnTimeout: DefaultTurnTimeout,
		AllowRules:  DefaultAllowRules(),
	}
}

// Agent é o adapter do Claude Code.
type Agent struct {
	bin             string
	model           string
	effort          string
	fallbackModel   string
	mode            string
	sandbox         bool
	turnTimeout     time.Duration
	workDir         string
	logDir          string
	role            string
	allowRules      []string
	skipPermissions bool
	runner          Runner

	mu        sync.Mutex
	turn      int
	lastModel string
	quota     []agent.QuotaLine
}

// New cria o adapter aplicando os defaults de Bin, Mode, TurnTimeout e
// AllowRules quando vierem vazios.
func New(cfg Config) *Agent {
	if cfg.Bin == "" {
		cfg.Bin = "claude"
	}
	if cfg.Mode == "" {
		cfg.Mode = "accept-edits"
	}
	if cfg.TurnTimeout == 0 {
		cfg.TurnTimeout = DefaultTurnTimeout
	}
	if cfg.AllowRules == nil {
		cfg.AllowRules = DefaultAllowRules()
	}

	runner := cfg.Runner
	if runner == nil {
		runner = ExecRunner{Bin: cfg.Bin}
	}

	return &Agent{
		bin:             cfg.Bin,
		model:           cfg.Model,
		effort:          cfg.Effort,
		fallbackModel:   cfg.FallbackModel,
		mode:            cfg.Mode,
		sandbox:         cfg.Sandbox,
		turnTimeout:     cfg.TurnTimeout,
		workDir:         cfg.WorkDir,
		logDir:          cfg.LogDir,
		role:            cfg.Role,
		allowRules:      append([]string(nil), cfg.AllowRules...),
		skipPermissions: cfg.SkipPermissions,
		runner:          runner,
	}
}

// Name implementa agent.Agent.
func (a *Agent) Name() string { return "claude" }

// AddAllowRules acrescenta regras de permissão em tempo de execução.
func (a *Agent) AddAllowRules(rules ...string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	seen := make(map[string]bool, len(a.allowRules)+len(rules))
	for _, r := range a.allowRules {
		seen[r] = true
	}
	for _, r := range rules {
		r = strings.TrimSpace(r)
		if r == "" || seen[r] {
			continue
		}
		seen[r] = true
		a.allowRules = append(a.allowRules, r)
	}
}

// EnableSkipPermissions ativa --dangerously-skip-permissions em tempo de execução.
func (a *Agent) EnableSkipPermissions() {
	a.mu.Lock()
	a.skipPermissions = true
	a.mu.Unlock()
}

func (a *Agent) allowRulesSnapshot() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]string(nil), a.allowRules...)
}

func (a *Agent) skipPermissionsEnabled() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.skipPermissions
}
