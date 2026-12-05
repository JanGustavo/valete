package agy

import (
	"encoding/json"
	"strings"

	"github.com/jangustavo/valete/internal/agent"
)

func (a *Agent) args(req agent.Request) []string {
	args := []string{"-p", req.Prompt, "--output-format", "stream-json"}
	if req.SessionID != "" {
		args = append(args, "--conversation", req.SessionID)
	}

	model := req.Model
	if model == "" {
		model = a.model
	}
	if model != "" {
		args = append(args, "--model", model)
	}

	effort := req.Effort
	if effort == "" {
		effort = a.effort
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
	if a.skipPermissions {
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

// settings monta o JSON de permissões do turno. As regras são literais e o
// adapter as embrulha em command(...), formato aceito pelo agy.
func (a *Agent) settings() string {
	if len(a.allowRules) == 0 {
		return ""
	}

	type permissions struct {
		Allow []string `json:"allow"`
	}
	payload := struct {
		Permissions permissions `json:"permissions"`
	}{}
	payload.Permissions.Allow = make([]string, 0, len(a.allowRules))
	for _, rule := range a.allowRules {
		rule = strings.TrimSpace(rule)
		if rule == "" {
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

func (a *Agent) directory(req agent.Request) string {
	if req.WorkDir != "" {
		return req.WorkDir
	}
	return a.workDir
}
