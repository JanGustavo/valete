package tui

import (
	"regexp"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/jangustavo/valete/internal/theme"
)

// No fim da tarefa a entrega do Dev aparece inteira, antes das mudanças:
// numa tarefa sem código (naming) é o que importa.
func TestFinishedTaskShowsDevResultBeforeChanges(t *testing.T) {
	defer theme.ForceTrueColor()()
	m := newTestModel()
	m, _ = update(t, m, tea.WindowSizeMsg{Width: 120, Height: 40})
	m.finished = true
	m.cardFor("dev").lastOutput = "## Finalistas\n\n1. **Prumo** — fio de prumo\n- Naipe\n"
	m.changes = "A tarefa não alterou arquivos do projeto."
	m.scrollToBottom()

	box := m.renderChangesBox(116)
	plain := regexp.MustCompile(`\x1b\[[0-9;]*m`).ReplaceAllString(box, "")
	for _, want := range []string{"RESULTADO E MUDANÇAS", "== Resultado do Dev ==", "Finalistas", "1. Prumo — fio de prumo", "• Naipe", "A tarefa não alterou"} {
		if !strings.Contains(plain, want) {
			t.Fatalf("caixa sem %q:\n%s", want, plain)
		}
	}
	if strings.Contains(plain, "**") || strings.Index(plain, "Prumo") > strings.Index(plain, "A tarefa não alterou") {
		t.Fatalf("resultado com Markdown cru ou depois das mudanças:\n%s", plain)
	}
	if err := theme.CheckPainted(m.View()); err != nil {
		t.Fatalf("buracos: %v", err)
	}
}
