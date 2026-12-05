package agy

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"strings"
	"time"

	"github.com/jangustavo/valete/internal/agent"
)

// infoCacheTTL evita rodar `agy usage` a cada frame da TUI.
const infoCacheTTL = 30 * time.Second

var _ agent.Agent = (*Agent)(nil)

// ModelInfo é um modelo listado por `agy models`.
type ModelInfo struct {
	ID   string
	Name string
}

// Info implementa agent.Agent consultando `agy usage --output-format json`.
func (a *Agent) Info(ctx context.Context) (agent.Info, error) {
	if err := ctx.Err(); err != nil {
		return agent.Info{}, fmt.Errorf("agy: info: %w", err)
	}
	if cached, ok := a.cachedInfo(); ok {
		return cached, nil
	}

	raw, err := a.runCommand(ctx, []string{"usage", "--output-format", "json"})
	if err != nil {
		return agent.Info{}, fmt.Errorf("agy: info: %w", err)
	}

	info, err := parseUsage(raw)
	if err != nil {
		return agent.Info{}, fmt.Errorf("agy: info: %w", err)
	}
	info.Model = a.model
	info.Effort = a.effort
	if info.Effort == "" {
		info.Effort = ModelEffort(a.model)
	}

	a.storeInfo(info)
	return cloneInfo(info), nil
}

// ListModels lista os modelos com `agy models` (texto puro).
func (a *Agent) ListModels(ctx context.Context) ([]ModelInfo, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("agy: listar modelos: %w", err)
	}

	raw, err := a.runCommand(ctx, []string{"models"})
	if err != nil {
		return nil, fmt.Errorf("agy: listar modelos: %w", err)
	}
	return parseModels(raw), nil
}

// runCommand executa um comando de leitura e devolve todo o stdout.
func (a *Agent) runCommand(ctx context.Context, args []string) ([]byte, error) {
	stdout, wait, err := a.runner.Start(ctx, args, a.workDir)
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
		return nil, processError(exitCode, stderr)
	}
	if readErr != nil {
		return nil, fmt.Errorf("ler saída: %w", readErr)
	}
	return raw, nil
}

func parseUsage(raw []byte) (agent.Info, error) {
	var envelope usageEnvelope
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return agent.Info{}, fmt.Errorf("decodificar usage: %w", err)
	}
	if envelope.Command == nil || envelope.Command.Data == nil {
		return agent.Info{}, fmt.Errorf("usage sem command.data")
	}

	epoch := time.Date(1970, 1, 1, 0, 0, 0, 0, time.UTC)
	info := agent.Info{}
	for _, group := range envelope.Command.Data.Groups {
		for _, bucket := range group.Buckets {
			resetAt, err := time.Parse(time.RFC3339, bucket.ResetTime)
			if err != nil {
				return agent.Info{}, fmt.Errorf("reset_time inválido %q: %w", bucket.ResetTime, err)
			}
			if resetAt.Equal(epoch) {
				resetAt = time.Time{}
			} else {
				resetAt = resetAt.UTC()
			}

			info.Quota = append(info.Quota, agent.QuotaLine{
				Group:        group.Name,
				Window:       bucket.Window,
				RemainingPct: int(math.Round(bucket.RemainingFraction * 100)),
				ResetsAt:     resetAt,
			})
		}
	}
	return info, nil
}

func parseModels(raw []byte) []ModelInfo {
	var models []ModelInfo
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		id, name, ok := strings.Cut(line, "\t")
		if !ok {
			if left, right, found := cutOnSpaces(line); found {
				id, name = left, right
			} else {
				id, name = line, ""
			}
		}

		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		models = append(models, ModelInfo{ID: id, Name: strings.TrimSpace(name)})
	}
	return models
}

func cutOnSpaces(line string) (string, string, bool) {
	for i := 0; i+1 < len(line); i++ {
		if line[i] != ' ' || line[i+1] != ' ' {
			continue
		}
		j := i
		for j < len(line) && line[j] == ' ' {
			j++
		}
		return line[:i], line[j:], true
	}
	return "", "", false
}

func cloneInfo(info agent.Info) agent.Info {
	out := info
	out.Quota = append([]agent.QuotaLine(nil), info.Quota...)
	return out
}

func (a *Agent) cachedInfo() (agent.Info, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.cachedAt.IsZero() || time.Since(a.cachedAt) > infoCacheTTL {
		return agent.Info{}, false
	}
	return cloneInfo(a.cached), true
}

func (a *Agent) storeInfo(info agent.Info) {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.cached = cloneInfo(info)
	a.cachedAt = time.Now()
}

// usageEnvelope é o JSON de `agy usage --output-format json`.
type usageEnvelope struct {
	Command *usageCommand `json:"command"`
}

type usageCommand struct {
	Data *usageData `json:"data"`
}

type usageData struct {
	Groups []usageGroup `json:"groups"`
}

type usageGroup struct {
	Name    string        `json:"name"`
	Buckets []usageBucket `json:"buckets"`
}

type usageBucket struct {
	Window            string  `json:"window"`
	RemainingFraction float64 `json:"remaining_fraction"`
	ResetTime         string  `json:"reset_time"`
}
