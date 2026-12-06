package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/jangustavo/valete/internal/agent/opencode"
	"github.com/jangustavo/valete/internal/config"
)

// checkOpenCode verifica o OpenCode CLI sem gastar cota: só lookPath e
// `opencode --version`, indicando se o binário detectado é v1 ou v2.
// A ausência só reprova o doctor se a config usar o opencode.
func checkOpenCode(ctx context.Context, dir string, cfg config.Config, deps cliDeps, ok *bool) doctorCheck {
	required := configUsesAgent(cfg, "opencode")
	path, err := deps.lookPath("opencode")
	if err != nil {
		if required {
			*ok = false
			return doctorCheck{Name: "opencode", Status: "fail", Detail: "binário opencode não encontrado no PATH (usado na config)"}
		}
		return doctorCheck{Name: "opencode", Status: "ok", Detail: "opcional; não encontrado no PATH"}
	}

	verOut, _, verErr := deps.runCmd(ctx, dir, "opencode", "--version")
	ver := strings.TrimSpace(verOut)
	if verErr != nil || ver == "" {
		return doctorCheck{Name: "opencode", Status: "warn", Detail: fmt.Sprintf("%s (falha ao ler --version)", path)}
	}
	major := opencode.ParseMajorVersion(ver)
	if major > 0 {
		return doctorCheck{Name: "opencode", Status: "ok", Detail: fmt.Sprintf("%s (%s, v%d)", path, ver, major)}
	}
	return doctorCheck{Name: "opencode", Status: "ok", Detail: fmt.Sprintf("%s (%s)", path, ver)}
}
