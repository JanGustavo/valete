package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/jangustavo/valete/internal/config"
)

// configUsesAgent informa se o papel raiz ou algum preset usa o agente.
func configUsesAgent(cfg config.Config, name string) bool {
	roles := []config.RoleConfig{cfg.Dev, cfg.QA}
	for _, p := range cfg.Presets {
		roles = append(roles, p.Dev, p.QA)
	}
	for _, r := range roles {
		if strings.TrimSpace(r.Agent) == name {
			return true
		}
	}
	return false
}

// agyRequired diz se a ausência do agy reprova o doctor: só deixa de ser
// obrigatório quando a config usa claude ou opencode e nenhum papel usa o agy.
func agyRequired(cfg config.Config) bool {
	return configUsesAgent(cfg, "agy") || (!configUsesAgent(cfg, "claude") && !configUsesAgent(cfg, "opencode"))
}

// checkClaude verifica o Claude Code CLI sem gastar cota: só lookPath e
// `claude --version`. A ausência só reprova se a config usar o claude.
func checkClaude(ctx context.Context, dir string, cfg config.Config, deps cliDeps, ok *bool) doctorCheck {
	required := configUsesAgent(cfg, "claude")
	path, err := deps.lookPath("claude")
	if err != nil {
		if required {
			*ok = false
			return doctorCheck{Name: "claude", Status: "fail", Detail: "binário claude não encontrado no PATH (usado na config)"}
		}
		return doctorCheck{Name: "claude", Status: "ok", Detail: "opcional; não encontrado no PATH"}
	}

	verOut, _, verErr := deps.runCmd(ctx, dir, "claude", "--version")
	ver := strings.TrimSpace(verOut)
	if verErr != nil || ver == "" {
		return doctorCheck{Name: "claude", Status: "warn", Detail: fmt.Sprintf("%s (falha ao ler --version)", path)}
	}
	return doctorCheck{Name: "claude", Status: "ok", Detail: fmt.Sprintf("%s (%s)", path, ver)}
}
