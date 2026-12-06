package opencode

import (
	"strings"
	"sync"
	"time"

	"github.com/jangustavo/valete/internal/agent"
)

// DefaultAllowRules são os comandos liberados no modo headless por padrão.
// Inclui toolchain Go, build/test/typecheck locais comuns (Node/TS/Python/Rust)
// e comandos só de leitura. Comandos de rede (go get, go mod tidy, npm install)
// e destrutivos (rm, mv, chmod) ficam fora: use --allow ou .valete/config.json.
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
		"npm run build",
		"npm run test",
		"npm run lint",
		"npm run typecheck",
		"npm run check",
		"npm test",
		"pnpm run build",
		"pnpm run test",
		"pnpm run lint",
		"pnpm run typecheck",
		"pnpm test",
		"yarn build",
		"yarn test",
		"yarn lint",
		"yarn typecheck",
		"bun run build",
		"bun test",
		"./node_modules/.bin/tsc",
		"./node_modules/.bin/vite",
		"./node_modules/.bin/eslint",
		"./node_modules/.bin/vitest",
		"./node_modules/.bin/jest",
		"tsc",
		"pytest",
		"python -m pytest",
		"python3 -m pytest",
		"cargo build",
		"cargo test",
		"cargo check",
		"cargo clippy",
		"make",
		"mkdir",
		"pwd",
		"ls",
		"cat",
		"find",
		"git status",
		"git diff",
	}, agent.ReadOnlyAllowRules()...)
}

// DefaultTurnTimeout limita um turno do opencode quando Config.TurnTimeout é zero.
const DefaultTurnTimeout = 15 * time.Minute

// Config configura o adapter do OpenCode CLI (v1.x e v2.x).
type Config struct {
	// Bin é o caminho do opencode. Vazio usa "opencode" do PATH.
	Bin string

	// Model é o ID do modelo no formato provider/model (ex.:
	// opencode/deepseek-v4.1-flash-free). Vazio usa o padrão do opencode.json.
	Model string

	// Effort é o esforço/variant (low|medium|high|xhigh|max). No v1 vai em
	// --variant; no v2 é anexado ao modelo como provider/model#variant.
	Effort string

	// Mode é o modo de permissão: accept-edits, auto, plan, dont-ask ou default.
	Mode string

	// AgentName seleciona um agente do OpenCode via --agent (ex.: build, plan).
	// Vazio usa o padrão do modo (plan -> "plan", demais -> padrão do CLI).
	AgentName string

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

	// AllowRules são comandos literais liberados no modo headless. Nil usa
	// DefaultAllowRules; vazio não libera comandos de shell extras.
	AllowRules []string

	// SkipPermissions libera todas as permissões sem confirmação (--auto no v2,
	// permission allow no v1). Opt-in explícito, nunca ligado por padrão.
	SkipPermissions bool

	// MajorVersion fixa a versão major do CLI (1 ou 2). Zero detecta uma vez
	// via `opencode --version` e guarda em cache na instância.
	MajorVersion int

	// Standalone força --standalone no v2 para que OPENCODE_CONFIG_CONTENT seja
	// aplicado em vez de reusar o serviço em segundo plano. Nil equivale a true.
	Standalone *bool

	// Archived passa --archived no v2 para manter sessões fora da lista padrão.
	Archived bool
}

// DefaultConfig devolve os defaults seguros: modo accept-edits, timeout de
// 15 minutos por turno e as regras de permissão padrão.
func DefaultConfig() Config {
	return Config{
		Bin:         "opencode",
		Mode:        "accept-edits",
		TurnTimeout: DefaultTurnTimeout,
		AllowRules:  DefaultAllowRules(),
	}
}

// Agent é o adapter do OpenCode CLI compatível com v1.x e v2.x.
type Agent struct {
	bin             string
	model           string
	effort          string
	mode            string
	agentName       string
	turnTimeout     time.Duration
	workDir         string
	logDir          string
	role            string
	allowRules      []string
	skipPermissions bool
	standalone      bool
	archived        bool
	runner          Runner

	mu           sync.Mutex
	turn         int
	majorVersion int
	lastModel    string
}

// New cria o adapter aplicando os defaults de Bin, Mode, TurnTimeout e
// AllowRules quando vierem vazios.
func New(cfg Config) *Agent {
	if cfg.Bin == "" {
		cfg.Bin = "opencode"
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
	standalone := true
	if cfg.Standalone != nil {
		standalone = *cfg.Standalone
	}

	runner := cfg.Runner
	if runner == nil {
		runner = ExecRunner{Bin: cfg.Bin}
	}

	return &Agent{
		bin:             cfg.Bin,
		model:           cfg.Model,
		effort:          cfg.Effort,
		mode:            cfg.Mode,
		agentName:       cfg.AgentName,
		turnTimeout:     cfg.TurnTimeout,
		workDir:         cfg.WorkDir,
		logDir:          cfg.LogDir,
		role:            cfg.Role,
		allowRules:      append([]string(nil), cfg.AllowRules...),
		skipPermissions: cfg.SkipPermissions,
		standalone:      standalone,
		archived:        cfg.Archived,
		runner:          runner,
		majorVersion:    cfg.MajorVersion,
	}
}

// Name implementa agent.Agent.
func (a *Agent) Name() string { return "opencode" }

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

// EnableSkipPermissions libera todas as permissões em tempo de execução.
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
