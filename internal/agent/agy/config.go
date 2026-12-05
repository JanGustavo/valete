package agy

import "time"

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
}

// DefaultConfig devolve os defaults seguros: sandbox ligado, modo
// accept-edits e timeout de 15 minutos. Nunca habilita
// --dangerously-skip-permissions.
func DefaultConfig() Config {
	return Config{
		Bin:          "agy",
		Sandbox:      true,
		Mode:         "accept-edits",
		PrintTimeout: 15 * time.Minute,
	}
}

// New cria o adapter do agy aplicando os defaults de Bin, Mode e
// PrintTimeout quando vierem vazios.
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

	return &Agent{
		bin:          cfg.Bin,
		model:        cfg.Model,
		effort:       cfg.Effort,
		workDir:      cfg.WorkDir,
		sandbox:      cfg.Sandbox,
		mode:         cfg.Mode,
		printTimeout: cfg.PrintTimeout,
		logDir:       cfg.LogDir,
		role:         cfg.Role,
		runner:       ExecRunner{Bin: cfg.Bin},
	}
}
