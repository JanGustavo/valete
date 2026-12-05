// Package handoff lê e escreve os arquivos de troca entre Dev e QA:
// .valete/tasks/<id>/brief.md e .valete/tasks/<id>/report.md.
package handoff

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	briefName  = "brief.md"
	reportName = "report.md"
)

// Status é o veredito do QA em report.md.
type Status string

const (
	StatusPassed Status = "passed"
	StatusFailed Status = "failed"
)

// Report é o conteúdo interpretado de report.md.
type Report struct {
	Status   Status
	Problems []string
	Body     string
}

// Handoff acessa os arquivos de troca sob root/.valete/tasks/<id>/.
type Handoff struct {
	root string
}

// New cria um Handoff com base no diretório raiz do projeto.
func New(root string) *Handoff {
	return &Handoff{root: root}
}

// WriteBrief grava brief.md da tarefa com o conteúdo informado.
func (h *Handoff) WriteBrief(ctx context.Context, taskID, brief string) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("handoff: escrever brief: %w", err)
	}

	dir, err := h.taskDir(taskID)
	if err != nil {
		return fmt.Errorf("handoff: escrever brief: %w", err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("handoff: escrever brief: criar %s: %w", dir, err)
	}

	path := filepath.Join(dir, briefName)
	if err := os.WriteFile(path, []byte(brief), 0o644); err != nil {
		return fmt.Errorf("handoff: escrever brief %s: %w", path, err)
	}
	return nil
}

// ReadReport lê e interpreta report.md da tarefa.
func (h *Handoff) ReadReport(ctx context.Context, taskID string) (Report, error) {
	if err := ctx.Err(); err != nil {
		return Report{}, fmt.Errorf("handoff: ler report: %w", err)
	}

	dir, err := h.taskDir(taskID)
	if err != nil {
		return Report{}, fmt.Errorf("handoff: ler report: %w", err)
	}

	path := filepath.Join(dir, reportName)
	raw, err := os.ReadFile(path)
	if err != nil {
		return Report{}, fmt.Errorf("handoff: ler report %s: %w", path, err)
	}

	report, err := parseReport(raw)
	if err != nil {
		return Report{}, fmt.Errorf("handoff: ler report %s: %w", path, err)
	}
	return report, nil
}

func (h *Handoff) taskDir(taskID string) (string, error) {
	if taskID == "" {
		return "", fmt.Errorf("id de tarefa vazio")
	}
	if taskID != filepath.Base(taskID) || taskID == "." || taskID == ".." ||
		strings.ContainsAny(taskID, `/\`) {
		return "", fmt.Errorf("id de tarefa inválido %q", taskID)
	}
	return filepath.Join(h.root, ".valete", "tasks", taskID), nil
}

// parseReport extrai status e problemas (linhas "- ") do report.md.
func parseReport(raw []byte) (Report, error) {
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	lines := strings.Split(text, "\n")

	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return Report{}, fmt.Errorf("frontmatter ausente")
	}

	closing := -1
	for i := 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "---" {
			closing = i
			break
		}
	}
	if closing == -1 {
		return Report{}, fmt.Errorf("frontmatter sem fechamento")
	}

	var rawStatus string
	for _, line := range lines[1:closing] {
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		if strings.TrimSpace(key) == "status" {
			rawStatus = strings.TrimSpace(value)
		}
	}

	report := Report{}
	switch Status(rawStatus) {
	case StatusPassed, StatusFailed:
		report.Status = Status(rawStatus)
	case "":
		return Report{}, fmt.Errorf("frontmatter sem status")
	default:
		return Report{}, fmt.Errorf("status inválido %q", rawStatus)
	}

	bodyLines := lines[closing+1:]
	report.Body = strings.TrimSpace(strings.Join(bodyLines, "\n"))
	for _, line := range bodyLines {
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(trimmed, "- ") {
			continue
		}
		if problem := strings.TrimSpace(trimmed[2:]); problem != "" {
			report.Problems = append(report.Problems, problem)
		}
	}
	return report, nil
}
