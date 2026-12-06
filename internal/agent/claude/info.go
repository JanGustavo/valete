package claude

import (
	"context"
	"fmt"

	"github.com/jangustavo/valete/internal/agent"
)

// Info implementa agent.Agent sem executar o binário: o Claude Code não
// tem subcomando local de cota. Model é o configurado ou, se vazio, o
// último anunciado no init de um turno. Quota vem do último
// rate_limit_event visto no stream (nil antes do primeiro turno).
func (a *Agent) Info(ctx context.Context) (agent.Info, error) {
	if err := ctx.Err(); err != nil {
		return agent.Info{}, fmt.Errorf("claude: info: %w", err)
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	model := a.model
	if model == "" {
		model = a.lastModel
	}
	info := agent.Info{Model: model, Effort: a.effort}
	if len(a.quota) > 0 {
		info.Quota = append([]agent.QuotaLine(nil), a.quota...)
	}
	return info, nil
}

// rememberModel guarda o modelo anunciado no init.
func (a *Agent) rememberModel(model string) {
	if model == "" {
		return
	}
	a.mu.Lock()
	a.lastModel = model
	a.mu.Unlock()
}

// rememberQuota guarda as linhas de cota do último rate_limit_event.
func (a *Agent) rememberQuota(lines []agent.QuotaLine) {
	if len(lines) == 0 {
		return
	}
	a.mu.Lock()
	a.quota = lines
	a.mu.Unlock()
}
