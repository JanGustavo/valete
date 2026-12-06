package opencode

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/jangustavo/valete/internal/agent"
)

// ModelInfo é um modelo listado por `opencode models` (v1 e v2).
type ModelInfo struct {
	ID       string
	Provider string
	Name     string
}

// SessionInfo representa uma sessão listada por `opencode session list --format json`.
type SessionInfo struct {
	ID        string
	Title     string
	Directory string
	ProjectID string
	Created   time.Time
	Updated   time.Time
}

// Info implementa agent.Agent sem executar o binário (não gasta cota):
// devolve o modelo configurado, o último usado ou o padrão de opencode.json,
// junto com o esforço/variant.
func (a *Agent) Info(ctx context.Context) (agent.Info, error) {
	if err := ctx.Err(); err != nil {
		return agent.Info{}, fmt.Errorf("opencode: info: %w", err)
	}

	a.mu.Lock()
	model := a.model
	if model == "" {
		model = a.lastModel
	}
	workDir := a.workDir
	effort := a.effort
	a.mu.Unlock()

	if model == "" {
		model = readConfiguredModel(workDir)
	}
	return agent.Info{Model: model, Effort: effort}, nil
}

// ListModels executa `opencode models` e devolve os modelos disponíveis
// (compatível com v1.x e v2.x).
func (a *Agent) ListModels(ctx context.Context) ([]ModelInfo, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("opencode: listar modelos: %w", err)
	}

	raw, err := a.runReadCommand(ctx, []string{"models"})
	if err != nil {
		return nil, fmt.Errorf("opencode: listar modelos: %w", err)
	}
	return parseModels(raw), nil
}

// ListSessions executa `opencode session list --format json` (com `-n limit`
// quando limit > 0) e devolve as sessões do projeto (compatível com v1.x e v2.x).
func (a *Agent) ListSessions(ctx context.Context, limit int) ([]SessionInfo, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("opencode: listar sessões: %w", err)
	}

	args := []string{"session", "list", "--format", "json"}
	if limit > 0 {
		args = append(args, "-n", strconv.Itoa(limit))
	}
	raw, err := a.runReadCommand(ctx, args)
	if err != nil {
		return nil, fmt.Errorf("opencode: listar sessões: %w", err)
	}
	sessions, err := parseSessions(raw)
	if err != nil {
		return nil, fmt.Errorf("opencode: listar sessões: %w", err)
	}
	return sessions, nil
}

// MajorVersion devolve a versão major detectada (1 ou 2) consultando
// `opencode --version` uma única vez caso não tenha sido fixada em Config.
func (a *Agent) MajorVersion(ctx context.Context) (int, error) {
	return a.detectMajorVersion(ctx)
}

func (a *Agent) runReadCommand(ctx context.Context, args []string) ([]byte, error) {
	stdout, wait, err := a.runner.Start(ctx, args, a.workDir, nil)
	if err != nil {
		return nil, fmt.Errorf("iniciar processo: %w", a.startError(err))
	}
	defer stdout.Close()

	raw, readErr := io.ReadAll(stdout)
	exitCode, stderr, waitErr := wait()

	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("execução interrompida: %w", err)
	}
	if waitErr != nil {
		return nil, fmt.Errorf("aguardar processo: %w", waitErr)
	}
	if exitCode != 0 {
		return nil, &AgentFailedError{ExitCode: exitCode, Stderr: stderr}
	}
	if readErr != nil {
		return nil, fmt.Errorf("ler saída: %w", readErr)
	}
	return raw, nil
}

func (a *Agent) rememberModel(model string) {
	if model == "" {
		return
	}
	a.mu.Lock()
	a.lastModel = model
	a.mu.Unlock()
}

// parseModels lê linhas no formato `provider/model` (ignorando linhas vazias
// ou decorativas sem `/`).
func parseModels(raw []byte) []ModelInfo {
	var models []ModelInfo
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		id := fields[0]
		provider, name, ok := strings.Cut(id, "/")
		if !ok || provider == "" || name == "" {
			continue
		}
		models = append(models, ModelInfo{
			ID:       id,
			Provider: provider,
			Name:     name,
		})
	}
	return models
}

type wireSession struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Directory string `json:"directory"`
	ProjectID string `json:"projectId"`
	Created   int64  `json:"created"`
	Updated   int64  `json:"updated"`
}

func parseSessions(raw []byte) ([]SessionInfo, error) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" {
		return nil, nil
	}
	var wire []wireSession
	if err := json.Unmarshal([]byte(trimmed), &wire); err != nil {
		return nil, fmt.Errorf("decodificar sessões: %w", err)
	}
	out := make([]SessionInfo, 0, len(wire))
	for _, w := range wire {
		if w.ID == "" {
			continue
		}
		item := SessionInfo{
			ID:        w.ID,
			Title:     w.Title,
			Directory: w.Directory,
			ProjectID: w.ProjectID,
		}
		if w.Created > 0 {
			item.Created = time.UnixMilli(w.Created).UTC()
		}
		if w.Updated > 0 {
			item.Updated = time.UnixMilli(w.Updated).UTC()
		}
		out = append(out, item)
	}
	return out, nil
}
