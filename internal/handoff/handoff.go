// Package handoff lê e escreve os arquivos de troca entre Dev e QA:
// .valete/tasks/<id>/brief.md e .valete/tasks/<id>/report.md.
package handoff

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const (
	briefName   = "brief.md"
	reportName  = "report.md"
	contextName = "context.md"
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
	Decision string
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

// BriefPath devolve o caminho de brief.md da tarefa.
func (h *Handoff) BriefPath(taskID string) (string, error) {
	dir, err := h.taskDir(taskID)
	if err != nil {
		return "", fmt.Errorf("handoff: caminho do brief: %w", err)
	}
	return filepath.Join(dir, briefName), nil
}

// ReportPath devolve o caminho de report.md da tarefa.
func (h *Handoff) ReportPath(taskID string) (string, error) {
	dir, err := h.taskDir(taskID)
	if err != nil {
		return "", fmt.Errorf("handoff: caminho do report: %w", err)
	}
	return filepath.Join(dir, reportName), nil
}

// ContextPath devolve o caminho do contexto central vivo (.valete/context.md).
func (h *Handoff) ContextPath() string {
	return filepath.Join(h.root, ".valete", contextName)
}

// ReadContext lê o contexto central vivo (.valete/context.md). Se não existir,
// devolve string vazia e nil.
func (h *Handoff) ReadContext(ctx context.Context) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", fmt.Errorf("handoff: ler contexto central: %w", err)
	}
	path := h.ContextPath()
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("handoff: ler contexto central %s: %w", path, err)
	}
	return string(raw), nil
}

// WriteContext grava o contexto central vivo em .valete/context.md.
func (h *Handoff) WriteContext(ctx context.Context, content string) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("handoff: escrever contexto central: %w", err)
	}
	path := h.ContextPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("handoff: escrever contexto central: %w", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		return fmt.Errorf("handoff: escrever contexto central %s: %w", path, err)
	}
	return nil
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

// ReadBrief lê o conteúdo bruto de brief.md da tarefa.
func (h *Handoff) ReadBrief(ctx context.Context, taskID string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", fmt.Errorf("handoff: ler brief: %w", err)
	}
	path, err := h.BriefPath(taskID)
	if err != nil {
		return "", err
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("handoff: ler brief %s: %w", path, err)
	}
	return string(raw), nil
}

// ReadRawReport lê o texto integral de report.md da tarefa.
func (h *Handoff) ReadRawReport(ctx context.Context, taskID string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", fmt.Errorf("handoff: ler report: %w", err)
	}
	path, err := h.ReportPath(taskID)
	if err != nil {
		return "", err
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("handoff: ler report %s: %w", path, err)
	}
	return string(raw), nil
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

// parseReport extrai status e problemas do report.md, tolerando cercas de
// código, aspas em status e bullets "-", "*" ou listas numeradas.
func parseReport(raw []byte) (Report, error) {
	text := strings.TrimPrefix(string(raw), "\xef\xbb\xbf")
	text = strings.ReplaceAll(text, "\r\n", "\n")
	lines := stripOuterFence(strings.Split(text, "\n"))

	start := 0
	for start < len(lines) && strings.TrimSpace(lines[start]) == "" {
		start++
	}
	if start >= len(lines) || strings.TrimSpace(lines[start]) != "---" {
		return Report{}, fmt.Errorf("frontmatter ausente")
	}

	closing := -1
	for i := start + 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "---" {
			closing = i
			break
		}
	}
	if closing == -1 {
		return Report{}, fmt.Errorf("frontmatter sem fechamento")
	}

	var rawStatus, rawDecision string
	for _, line := range lines[start+1 : closing] {
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		switch strings.TrimSpace(key) {
		case "status":
			rawStatus = cleanStatus(value)
		case "decision":
			rawDecision = cleanStatus(value)
		}
	}

	report := Report{Decision: rawDecision}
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
		if problem, ok := extractListItem(line); ok {
			report.Problems = append(report.Problems, problem)
		}
	}
	return report, nil
}

func stripOuterFence(lines []string) []string {
	first := 0
	for first < len(lines) && strings.TrimSpace(lines[first]) == "" {
		first++
	}
	if first >= len(lines) || !strings.HasPrefix(strings.TrimSpace(lines[first]), "```") {
		return lines
	}
	last := len(lines) - 1
	for last > first && strings.TrimSpace(lines[last]) == "" {
		last--
	}
	if last > first && strings.TrimSpace(lines[last]) == "```" {
		return lines[first+1 : last]
	}
	return lines
}

func cleanStatus(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.Trim(s, `"'`)
	return strings.ToLower(strings.TrimSpace(s))
}

func extractListItem(line string) (string, bool) {
	trimmed := strings.TrimSpace(line)
	for _, prefix := range []string{"- ", "* "} {
		if strings.HasPrefix(trimmed, prefix) {
			if item := strings.TrimSpace(trimmed[len(prefix):]); item != "" {
				return item, true
			}
			return "", false
		}
	}
	// Aceita listas numeradas simples como "1. problema" ou "1) problema".
	i := 0
	for i < len(trimmed) && trimmed[i] >= '0' && trimmed[i] <= '9' {
		i++
	}
	if i > 0 && i+1 < len(trimmed) && (trimmed[i] == '.' || trimmed[i] == ')') && trimmed[i+1] == ' ' {
		if item := strings.TrimSpace(trimmed[i+2:]); item != "" {
			return item, true
		}
	}
	return "", false
}
