package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/jangustavo/valete/internal/agent"
	"github.com/jangustavo/valete/internal/agent/agy"
)

// validateAndResolveModel valida modelID contra `agy models`, verifica cota
// do grupo e aplica fallbackModel quando a cota do grupo estiver esgotada.
func validateAndResolveModel(
	ctx context.Context,
	insp agyInspector,
	role, modelID, fallbackModel string,
	warnPct int,
	skipModelCheck bool,
	errOut io.Writer,
) (string, error) {
	if insp == nil {
		return modelID, nil
	}

	var catalog []agy.ModelInfo
	if !skipModelCheck {
		var err error
		catalog, err = insp.ListModels(ctx)
		if err != nil {
			return "", fmt.Errorf("%s: validar modelo %q: %w", role, modelID, err)
		}
		if len(catalog) > 0 && !hasModel(catalog, modelID) {
			return "", withExitCode(exitUsage, fmt.Errorf(
				"%s: modelo %q não encontrado em `agy models`; rode `valete models` para listar os disponíveis",
				role, modelID))
		}
	}

	info, err := insp.Info(ctx)
	if err != nil {
		// Se Info falhar por binário ausente, propaga; erros transitórios não bloqueiam o run.
		return modelID, nil
	}

	return applyQuotaCheck(role, modelID, fallbackModel, catalog, info, warnPct, skipModelCheck, errOut)
}

func applyQuotaCheck(
	role, modelID, fallbackModel string,
	catalog []agy.ModelInfo,
	info agent.Info,
	warnPct int,
	skipModelCheck bool,
	errOut io.Writer,
) (string, error) {
	group := quotaGroupForModel(modelID)
	if group == "" {
		return modelID, nil
	}

	minPct := -1
	var minWindow string
	for _, q := range info.Quota {
		if q.Group != group {
			continue
		}
		if minPct == -1 || q.RemainingPct < minPct {
			minPct = q.RemainingPct
			minWindow = q.Window
		}
	}
	if minPct == -1 {
		return modelID, nil
	}

	if minPct == 0 {
		if fallbackModel != "" && fallbackModel != modelID {
			if !skipModelCheck && len(catalog) > 0 && !hasModel(catalog, fallbackModel) {
				return "", withExitCode(exitUsage, fmt.Errorf(
					"%s: fallback_model %q não encontrado em `agy models`", role, fallbackModel))
			}
			fmt.Fprintf(errOut,
				"aviso: [%s] cota %s (%s) em 0%%; usando fallback_model %s\n",
				role, group, minWindow, fallbackModel)
			return fallbackModel, nil
		}
		fmt.Fprintf(errOut,
			"aviso: [%s] cota %s (%s) esgotada (0%% restante)\n",
			role, group, minWindow)
		return modelID, nil
	}

	if warnPct > 0 && minPct <= warnPct {
		fmt.Fprintf(errOut,
			"aviso: [%s] cota baixa em %s (%s): %d%% restante\n",
			role, group, minWindow, minPct)
	}
	return modelID, nil
}

func hasModel(models []agy.ModelInfo, id string) bool {
	for _, m := range models {
		if strings.EqualFold(m.ID, id) {
			return true
		}
	}
	return false
}

// runJSONEvent é um evento emitido por `valete run --json` e `valete resume --json`.
type runJSONEvent struct {
	Type    string       `json:"type"`
	TaskID  string       `json:"task_id,omitempty"`
	Role    string       `json:"role,omitempty"`
	Status  string       `json:"status,omitempty"`
	Attempt int          `json:"attempt,omitempty"`
	Text    string       `json:"text,omitempty"`
	Usage   *agent.Usage `json:"usage,omitempty"`
	Error   string       `json:"error,omitempty"`
}

func writeJSONLine(enc *json.Encoder, ev runJSONEvent) {
	_ = enc.Encode(ev)
}
