package handoff

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func writeReport(t *testing.T, root, taskID, content string) {
	t.Helper()
	dir := filepath.Join(root, ".valete", "tasks", taskID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, reportName), []byte(content), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
}

func TestWriteBrief(t *testing.T) {
	root := t.TempDir()
	h := New(root)

	content := "# Brief\n\nImplemente o parser.\n"
	if err := h.WriteBrief(context.Background(), "t1", content); err != nil {
		t.Fatalf("WriteBrief: %v", err)
	}

	path := filepath.Join(root, ".valete", "tasks", "t1", briefName)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if string(raw) != content {
		t.Fatalf("brief = %q, quer %q", raw, content)
	}
}

func TestWriteBriefCanceledContext(t *testing.T) {
	h := New(t.TempDir())
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if err := h.WriteBrief(ctx, "t1", "x"); err == nil {
		t.Fatal("WriteBrief com ctx cancelado: erro esperado")
	}
}

func TestReadReportPassed(t *testing.T) {
	root := t.TempDir()
	writeReport(t, root, "t1", `---
status: passed
---

Tudo certo, sem problemas.
- nada a corrigir
`)

	report, err := New(root).ReadReport(context.Background(), "t1")
	if err != nil {
		t.Fatalf("ReadReport: %v", err)
	}
	if report.Status != StatusPassed {
		t.Fatalf("status = %q, quer %q", report.Status, StatusPassed)
	}
	want := []string{"nada a corrigir"}
	if !reflect.DeepEqual(report.Problems, want) {
		t.Fatalf("problems = %#v, quer %#v", report.Problems, want)
	}
}

func TestReadReportFailedWithProblems(t *testing.T) {
	root := t.TempDir()
	writeReport(t, root, "t1", `---
status: failed
model: fake
---

Falhou em dois pontos.

- parser ignora CRLF
- falta teste de cancelamento
texto solto
- terceiro problema
`)

	report, err := New(root).ReadReport(context.Background(), "t1")
	if err != nil {
		t.Fatalf("ReadReport: %v", err)
	}
	if report.Status != StatusFailed {
		t.Fatalf("status = %q, quer %q", report.Status, StatusFailed)
	}
	want := []string{
		"parser ignora CRLF",
		"falta teste de cancelamento",
		"terceiro problema",
	}
	if !reflect.DeepEqual(report.Problems, want) {
		t.Fatalf("problems = %#v, quer %#v", report.Problems, want)
	}
	if !strings.Contains(report.Body, "Falhou em dois pontos") {
		t.Fatalf("body = %q", report.Body)
	}
}

func TestReadReportCRLF(t *testing.T) {
	root := t.TempDir()
	writeReport(t, root, "t1", "---\r\nstatus: failed\r\n---\r\n\r\n- um\r\n- dois\r\n")

	report, err := New(root).ReadReport(context.Background(), "t1")
	if err != nil {
		t.Fatalf("ReadReport: %v", err)
	}
	want := []string{"um", "dois"}
	if !reflect.DeepEqual(report.Problems, want) {
		t.Fatalf("problems = %#v, quer %#v", report.Problems, want)
	}
}

func TestReadReportInvalid(t *testing.T) {
	tests := map[string]string{
		"sem frontmatter": "status: passed\n",
		"sem fechamento":  "---\nstatus: passed\n",
		"sem status":      "---\nmodel: fake\n---\nok\n",
		"status invalido": "---\nstatus: talvez\n---\nok\n",
	}

	for name, content := range tests {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			writeReport(t, root, "t1", content)
			if _, err := New(root).ReadReport(context.Background(), "t1"); err == nil {
				t.Fatal("erro esperado")
			}
		})
	}
}

func TestReadReportMissingFile(t *testing.T) {
	if _, err := New(t.TempDir()).ReadReport(context.Background(), "t1"); err == nil {
		t.Fatal("ReadReport sem arquivo: erro esperado")
	}
}

func TestInvalidTaskID(t *testing.T) {
	h := New(t.TempDir())
	for _, id := range []string{"", "..", "../x", "a/b"} {
		if err := h.WriteBrief(context.Background(), id, "x"); err == nil {
			t.Errorf("WriteBrief(%q): erro esperado", id)
		}
		if _, err := h.ReadReport(context.Background(), id); err == nil {
			t.Errorf("ReadReport(%q): erro esperado", id)
		}
	}
}

func TestReadReportResilientFormats(t *testing.T) {
	root := t.TempDir()
	writeReport(t, root, "t1", "```markdown\n---\nstatus: \"failed\"\n---\n\n* primeiro\n1. segundo\n2) terceiro\n```\n")

	report, err := New(root).ReadReport(context.Background(), "t1")
	if err != nil {
		t.Fatalf("ReadReport: %v", err)
	}
	if report.Status != StatusFailed {
		t.Fatalf("status = %q, quer %q", report.Status, StatusFailed)
	}
	want := []string{"primeiro", "segundo", "terceiro"}
	if !reflect.DeepEqual(report.Problems, want) {
		t.Fatalf("problems = %#v, quer %#v", report.Problems, want)
	}
}

func TestReadBriefAndRawReport(t *testing.T) {
	root := t.TempDir()
	h := New(root)
	if err := h.WriteBrief(context.Background(), "t1", "meu brief"); err != nil {
		t.Fatalf("WriteBrief: %v", err)
	}
	raw := "---\nstatus: passed\n---\n"
	writeReport(t, root, "t1", raw)

	gotBrief, err := h.ReadBrief(context.Background(), "t1")
	if err != nil || gotBrief != "meu brief" {
		t.Fatalf("ReadBrief = %q, err=%v", gotBrief, err)
	}
	gotReport, err := h.ReadRawReport(context.Background(), "t1")
	if err != nil || gotReport != raw {
		t.Fatalf("ReadRawReport = %q, err=%v", gotReport, err)
	}
}

func TestReadReportAdversarialCases(t *testing.T) {
	for name, content := range map[string]string{
		"vazio":           "",
		"apenas_espacos":  "   \n\n  ",
		"truncado":        "---\nstatus: passed\n",
		"status_invalido": "---\nstatus: maybe\n---\n",
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			writeReport(t, root, "t1", content)
			if _, err := New(root).ReadReport(context.Background(), "t1"); err == nil {
				t.Fatalf("esperava erro para %s", name)
			}
		})
	}

	// BOM UTF-8 + cercas + prosa misturada com lista.
	root := t.TempDir()
	writeReport(t, root, "bom", "\xef\xbb\xbf```md\n---\nstatus: 'failed'\n---\n\nResumo do erro.\n\n  - erro com indentação\n---\nTexto após linha horizontal.\n```\n")
	rep, err := New(root).ReadReport(context.Background(), "bom")
	if err != nil {
		t.Fatalf("ReadReport BOM: %v", err)
	}
	if rep.Status != StatusFailed || len(rep.Problems) != 1 || rep.Problems[0] != "erro com indentação" {
		t.Fatalf("report inesperado: %+v", rep)
	}
}

func TestHandoffHugeBriefAndUnicodePaths(t *testing.T) {
	root := filepath.Join(t.TempDir(), "espaços e açúcares", "projeto 🚀")
	h := New(root)
	huge := strings.Repeat("linha grande com unicode çãõ 🚀\n", 30000)

	if err := h.WriteBrief(context.Background(), "t-unicode", huge); err != nil {
		t.Fatalf("WriteBrief huge: %v", err)
	}
	got, err := h.ReadBrief(context.Background(), "t-unicode")
	if err != nil {
		t.Fatalf("ReadBrief huge: %v", err)
	}
	if got != huge {
		t.Fatalf("ReadBrief len = %d, quer %d", len(got), len(huge))
	}
}

func TestContextFileAndReportDecision(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	h := New(root)

	if got, err := h.ReadContext(ctx); err != nil || got != "" {
		t.Fatalf("contexto ausente deveria retornar vazio, got (%q, %v)", got, err)
	}
	wantCtx := "# Regras de Negócio\n- Pagamento exige idempotência\n"
	if err := h.WriteContext(ctx, wantCtx); err != nil {
		t.Fatalf("WriteContext: %v", err)
	}
	gotCtx, err := h.ReadContext(ctx)
	if err != nil || gotCtx != wantCtx {
		t.Fatalf("ReadContext = (%q, %v), quer %q", gotCtx, err, wantCtx)
	}

	writeReport(t, root, "t-dec", "---\nstatus: failed\ndecision: revert\n---\n- Quebrou contrato de pagamento\n")
	rep, err := h.ReadReport(ctx, "t-dec")
	if err != nil {
		t.Fatalf("ReadReport: %v", err)
	}
	if rep.Status != StatusFailed || rep.Decision != "revert" || len(rep.Problems) != 1 {
		t.Fatalf("report inesperado: %+v", rep)
	}
}

func TestRoleContextsAndEnsureDefaults(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	h := New(root)

	created, err := h.EnsureDefaultContexts(ctx)
	if err != nil || len(created) != 3 {
		t.Fatalf("EnsureDefaultContexts = (%v, %v), quer 3 criados", created, err)
	}
	if err := h.WriteRoleContext(ctx, ContextDev, "# Dev\n- usar stdlib\n"); err != nil {
		t.Fatalf("WriteRoleContext dev: %v", err)
	}
	created2, err := h.EnsureDefaultContexts(ctx)
	if err != nil || len(created2) != 0 {
		t.Fatalf("segunda chamada criou %v, err=%v", created2, err)
	}
	gotDev, _ := h.ReadRoleContext(ctx, "dev")
	if !strings.Contains(gotDev, "usar stdlib") {
		t.Fatalf("dev-context.md sobrescrito: %q", gotDev)
	}
	if _, err := h.RoleContextPath("invalido"); err == nil {
		t.Fatal("esperava erro em escopo inválido")
	}
}
