package orchestrator

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
)

// maxSnapshotBytes limita o tamanho total do snapshot enviado no brief.
const maxSnapshotBytes = 20 * 1024

// sensitivePatterns nunca entram no status nem no diff enviados ao QA.
var sensitivePatterns = []string{
	".env*",
	"*.pem",
	"*.key",
	"*.p12",
	"id_rsa*",
	"id_ed25519*",
	"credentials*",
	"secrets*",
}

// GitDiffSnapshot devolve um coletor de resumo de alterações Git no diretório
// informado. Arquivos sensíveis são excluídos e o total é limitado a
// maxSnapshotBytes. Se o diretório não for um repositório Git ou o comando
// falhar, devolve string vazia sem bloquear o fluxo.
func GitDiffSnapshot(workDir string) func(context.Context) string {
	return func(ctx context.Context) string {
		if strings.TrimSpace(workDir) == "" {
			return ""
		}
		pathspecs := sensitivePathspecs()
		status, ok := runGit(ctx, workDir, withPathspecs([]string{"status", "--short", "--"}, pathspecs)...)
		if !ok {
			return ""
		}
		stat, _ := runGit(ctx, workDir, withPathspecs([]string{"diff", "--stat", "--"}, pathspecs)...)
		diff, _ := runGit(ctx, workDir, withPathspecs([]string{"diff", "--"}, pathspecs)...)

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
			b.WriteString(d)
			b.WriteString("\n```\n")
		}
		return truncateSnapshot(strings.TrimSpace(b.String()))
	}
}

// sensitivePathspecs monta os pathspecs de exclusão do Git (raiz e subdiretórios).
func sensitivePathspecs() []string {
	out := make([]string, 0, len(sensitivePatterns)*2)
	for _, pattern := range sensitivePatterns {
		out = append(out, ":(exclude)"+pattern)
		if !strings.HasPrefix(pattern, "*.") {
			out = append(out, ":(exclude,glob)**/"+pattern)
		}
	}
	return out
}

// withPathspecs devolve base + pathspecs sem compartilhar o array original.
func withPathspecs(base, pathspecs []string) []string {
	out := make([]string, 0, len(base)+len(pathspecs))
	out = append(out, base...)
	return append(out, pathspecs...)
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

// truncateSnapshot corta o snapshot no limite e avisa no próprio texto.
func truncateSnapshot(s string) string {
	if len(s) <= maxSnapshotBytes {
		return s
	}
	cut := s[:maxSnapshotBytes]
	if idx := strings.LastIndexByte(cut, '\n'); idx > maxSnapshotBytes/2 {
		cut = cut[:idx]
	}
	return fmt.Sprintf("%s\n... (snapshot truncado em %d bytes; arquivos sensíveis são excluídos)", cut, maxSnapshotBytes)
}
