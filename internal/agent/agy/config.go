package agy

import (
	"strings"
	"time"

	"github.com/jangustavo/valete/internal/agent"
)

// DefaultAllowRules são os comandos liberados no modo headless por padrão.
// Comandos de rede (go get, go mod tidy, go install) ficam fora: para
// liberá-los use --allow ou .valete/config.json.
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

// Config configura o adapter do Antigravity.
type Config struct {
	// Bin é o caminho do agy. Vazio usa "agy" do PATH.
	Bin string

	// Model é o ID do modelo do agy (ex.: gemini-4-hydrogen-low).
	Model string

	// Effort é o esforço padrão (low|medium|high|xhigh|max).
	Effort string

	// Sandbox liga o modo sandbox do agy. Use DefaultConfig para o padrão
	// seguro (ligado).
	Sandbox bool

	// Mode é o modo de permissão (accept-edits|auto|plan).
	Mode string

	// PrintTimeout limita o turno único. Zero usa 15m.
	PrintTimeout time.Duration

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

	// AllowRules são comandos literais liberados no modo headless, sem o
	// embrulho "command(...)". Nil usa DefaultAllowRules; um slice vazio
	// não libera nada.
	AllowRules []string

	// SkipPermissions passa --dangerously-skip-permissions ao agy. É
	// opt-in explícito e nunca fica ligado por padrão.
	SkipPermissions bool
}

// DefaultConfig devolve os defaults seguros: sandbox ligado, modo
// accept-edits, timeout de 15 minutos e as regras de permissão padrão.
// Nunca habilita --dangerously-skip-permissions.
func DefaultConfig() Config {
	return Config{
		Bin:          "agy",
		Sandbox:      true,
		Mode:         "accept-edits",
		PrintTimeout: 15 * time.Minute,
		AllowRules:   DefaultAllowRules(),
	}
}

// New cria o adapter do agy aplicando os defaults de Bin, Mode,
// PrintTimeout e AllowRules quando vierem vazios.
func New(cfg Config) *Agent {
	if cfg.Bin == "" {
		cfg.Bin = "agy"
	}
	if cfg.Mode == "" {
		cfg.Mode = "accept-edits"
	}
	if cfg.PrintTimeout == 0 {
		cfg.PrintTimeout = 15 * time.Minute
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
		workDir:         cfg.WorkDir,
		sandbox:         cfg.Sandbox,
		mode:            cfg.Mode,
		printTimeout:    cfg.PrintTimeout,
		logDir:          cfg.LogDir,
		role:            cfg.Role,
		allowRules:      append([]string(nil), cfg.AllowRules...),
		skipPermissions: cfg.SkipPermissions,
		runner:          runner,
	}
}

// AddAllowRules acrescenta regras de permissão em tempo de execução (seguro para
// uso concorrente durante retomada interativa de turno).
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
