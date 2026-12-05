package orchestrator

import (
	"bytes"
	"context"
	"os/exec"
	"strings"
)

const maxDiffBytes = 4096

// GitDiffSnapshot devolve um coletor de resumo de alterações Git no diretório
// informado. Se o diretório não for um repositório Git ou o comando falhar,
// devolve string vazia sem bloquear o fluxo.
func GitDiffSnapshot(workDir string) func(context.Context) string {
	return func(ctx context.Context) string {
		if strings.TrimSpace(workDir) == "" {
			return ""
		}
		status, ok := runGit(ctx, workDir, "status", "--short")
		if !ok {
			return ""
		}
		stat, _ := runGit(ctx, workDir, "diff", "--stat")
		diff, _ := runGit(ctx, workDir, "diff")

		var b strings.Builder
		if s := strings.TrimSpace(status); s != "" {
			b.WriteString("### Arquivos alterados (git status --short)\n```text\n")
			b.WriteString(s)
			b.WriteString("\n```\n")
		}
		if s := strings.TrimSpace(stat); s != "" {
			b.WriteString("\n### Resumo do diff (git diff --stat)\n```text\n")
			b.WriteString(s)
			b.WriteString("\n```\n")
		}
		if d := strings.TrimSpace(diff); d != "" {
			b.WriteString("\n### Patch resumido\n```diff\n")
			b.WriteString(truncateBytes(d, maxDiffBytes))
			b.WriteString("\n```\n")
		}
		return strings.TrimSpace(b.String())
	}
}

func runGit(ctx context.Context, dir string, args ...string) (string, bool) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	if err := cmd.Run(); err != nil {
		return "", false
	}
	return stdout.String(), true
}

func truncateBytes(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	cut := s[:limit]
	if idx := strings.LastIndexByte(cut, '\n'); idx > limit/2 {
		cut = cut[:idx]
	}
	return cut + "\n... (diff truncado)"
}
