package agy

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/jangustavo/valete/internal/agent"
)

var effortSuffixes = []string{"xhigh", "medium", "high", "low", "max"}

// ModelEffort extrai o esforço codificado no sufixo do ID do modelo
// (ex.: "claude-sonnet-5-5-low" -> "low"), ou "" se o ID não tiver sufixo.
func ModelEffort(model string) string {
	norm := strings.ToLower(strings.TrimSpace(model))
	for _, s := range effortSuffixes {
		if strings.HasSuffix(norm, "-"+s) {
			return s
		}
	}
	return ""
}

// ModelEffortConflictError indica que o modelo já traz um esforço no sufixo do ID
// diferente do esforço solicitado via --effort ou configuração.
type ModelEffortConflictError struct {
	Model       string
	ModelEffort string
	Effort      string
}

func (e *ModelEffortConflictError) Error() string {
	wantEffort := strings.ToLower(strings.TrimSpace(e.Effort))
	trimmed := strings.TrimSpace(e.Model)
	altModel := trimmed
	if len(trimmed) > len(e.ModelEffort) {
		altModel = trimmed[:len(trimmed)-len(e.ModelEffort)] + wantEffort
	}
	return fmt.Sprintf(
		"agy: modelo %q já define esforço %q no ID e conflita com effort %q; remova --effort ou use --model %s",
		e.Model, e.ModelEffort, e.Effort, altModel,
	)
}

// Permanent marca conflito modelo/esforço como erro determinístico sem retry.
func (e *ModelEffortConflictError) Permanent() bool { return true }

// ValidateModelEffort verifica se model e effort são compatíveis entre si.
func ValidateModelEffort(model, effort string) error {
	modelEffort := ModelEffort(model)
	normEffort := strings.ToLower(strings.TrimSpace(effort))
	if modelEffort == "" || normEffort == "" || modelEffort == normEffort {
		return nil
	}
	return &ModelEffortConflictError{
		Model:       model,
		ModelEffort: modelEffort,
		Effort:      effort,
	}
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

func (a *Agent) args(req agent.Request) []string {
	args := []string{"-p", req.Prompt, "--output-format", "stream-json"}
	if req.SessionID != "" {
		args = append(args, "--conversation", req.SessionID)
	}

	model, effort := a.resolveModelAndEffort(req)
	if model != "" {
		args = append(args, "--model", model)
	}
	if effort != "" {
		args = append(args, "--effort", effort)
	}

	if a.sandbox {
		args = append(args, "--sandbox")
	}
	if a.mode != "" {
		args = append(args, "--mode", a.mode)
	}
	if a.skipPermissionsEnabled() {
		args = append(args, "--dangerously-skip-permissions")
	}
	if settings := a.settings(); settings != "" {
		args = append(args, "--settings", settings)
	}
	if a.printTimeout > 0 {
		args = append(args, "--print-timeout", formatTimeout(a.printTimeout))
	}
	return args
}

// settings monta o JSON de permissões do turno. Regras literais são
// embrulhadas em command(...); regras já no formato ferramenta(...) passam como estão.
func (a *Agent) settings() string {
	rules := a.allowRulesSnapshot()
	if len(rules) == 0 {
		return ""
	}

	type permissions struct {
		Allow []string `json:"allow"`
	}
	payload := struct {
		Permissions permissions `json:"permissions"`
	}{}
	payload.Permissions.Allow = make([]string, 0, len(rules))
	for _, rule := range rules {
		rule = strings.TrimSpace(rule)
		if rule == "" {
			continue
		}
		if isToolCallRule(rule) {
			payload.Permissions.Allow = append(payload.Permissions.Allow, rule)
			continue
		}
		payload.Permissions.Allow = append(payload.Permissions.Allow, "command("+rule+")")
	}
	if len(payload.Permissions.Allow) == 0 {
		return ""
	}

	raw, err := json.Marshal(payload)
	if err != nil {
		return ""
	}
	return string(raw)
}

func isToolCallRule(rule string) bool {
	open := strings.IndexByte(rule, '(')
	if open <= 0 || !strings.HasSuffix(rule, ")") {
		return false
	}
	return !strings.ContainsAny(rule[:open], " \t")
}

func (a *Agent) directory(req agent.Request) string {
	if req.WorkDir != "" {
		return req.WorkDir
	}
	return a.workDir
}
