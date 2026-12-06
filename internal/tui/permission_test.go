package tui

import (
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/jangustavo/valete/internal/orchestrator"
	"github.com/jangustavo/valete/internal/theme"
)

func newPermModel(w, h int, rules []string) (Model, chan orchestrator.PermissionDecision) {
	m := newTestModel()
	m.width = w
	m.height = h
	resp := make(chan orchestrator.PermissionDecision, 1)
	m.apply(orchestrator.Event{
		Kind: orchestrator.EventPermission,
		Role: "dev",
		Permission: &orchestrator.PermissionRequest{
			TaskID:    "task-1",
			Role:      "dev",
			AgentName: "agy",
			Rules:     rules,
			Summary:   "comando negado: vercel --prod",
			Respond:   resp,
		},
	})
	return m, resp
}

func TestPermissionModalPaintedAndResponsive(t *testing.T) {
	defer theme.ForceTrueColor()()
	for _, size := range []struct{ w, h int }{{120, 36}, {70, 24}} {
		m, _ := newPermModel(size.w, size.h, []string{"vercel"})
		view := m.View()
		if err := theme.CheckPainted(view); err != nil {
			t.Fatalf("%dx%d modal com buraco ANSI: %v\n%s", size.w, size.h, err, view)
		}
		if !strings.Contains(view, "PERMISSÃO SOLICITADA") || !strings.Contains(view, "Permitir nesta tarefa") {
			t.Fatalf("%dx%d modal sem título ou botão:\n%s", size.w, size.h, view)
		}
	}
}

func TestPermissionModalKeyboardAndCardScroll(t *testing.T) {
	m, resp := newPermModel(120, 34, []string{"vercel"})
	m.apply(orchestrator.Event{Kind: orchestrator.EventThinking, Role: "dev", Text: "PENSA_TOPO_PERM"})
	for i := 0; i < 30; i++ {
		m.apply(orchestrator.Event{Kind: orchestrator.EventTool, Role: "dev", Text: "$ step"})
	}

	// Mesmo com modal aberto, ↑/Home rola o card selecionado.
	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyHome})
	if !strings.Contains(m.View(), "PENSA_TOPO_PERM") {
		t.Fatal("deveria conseguir rolar card enquanto aguarda permissão")
	}

	// Navega para "Permitir sempre" (direita) e confirma com Enter.
	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyRight})
	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if got := <-resp; got != orchestrator.PermissionAllowAlways {
		t.Fatalf("decisão = %v, quer PermissionAllowAlways", got)
	}
	if m.pendingPerm != nil {
		t.Fatal("pendingPerm deveria ser limpo após decisão")
	}

	// Modal sem regras específicas oferece "Permitir tudo nesta tarefa" (atalho 1) e Recusar (Esc).
	m2, resp2 := newPermModel(100, 30, nil)
	m2, _ = update(t, m2, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'1'}})
	if got := <-resp2; got != orchestrator.PermissionAllowAll {
		t.Fatalf("atalho 1 sem regras = %v, quer PermissionAllowAll", got)
	}

	m3, resp3 := newPermModel(100, 30, []string{"gh"})
	m3, _ = update(t, m3, tea.KeyMsg{Type: tea.KeyEsc})
	if got := <-resp3; got != orchestrator.PermissionDeny {
		t.Fatalf("Esc = %v, quer PermissionDeny", got)
	}
}

func TestPermissionModalMouseClickHitsRenderedButtons(t *testing.T) {
	for _, tc := range []struct {
		w, h int
	}{
		{120, 36}, // lado a lado
		{68, 28},  // empilhado (botões podem quebrar em 2 linhas)
	} {
		btns := permissionButtons(&orchestrator.PermissionRequest{Rules: []string{"vercel"}})
		for idx, wantBtn := range btns {
			m, resp := newPermModel(tc.w, tc.h, []string{"vercel"})
			viewLines := strings.Split(m.View(), "\n")
			rects := m.permissionButtonRects()
			if len(rects) != len(btns) {
				t.Fatalf("%dx%d: rects=%d, quer %d", tc.w, tc.h, len(rects), len(btns))
			}
			r := rects[idx]
			if r.y < 0 || r.y >= len(viewLines) {
				t.Fatalf("%dx%d: rect y=%d fora da tela (%d linhas)", tc.w, tc.h, r.y, len(viewLines))
			}
			// Verifica que a substring nas coordenadas [r.x0, r.x1) contém o texto do botão.
			plainRow := regexp.MustCompile(`\x1b\[[0-9;]*[a-zA-Z]`).ReplaceAllString(viewLines[r.y], "")
			rowRunes := []rune(plainRow)
			if r.x0 < 0 || r.x1 > len(rowRunes) {
				t.Fatalf("%dx%d: rect x=[%d,%d) fora da linha (%d runas): %q", tc.w, tc.h, r.x0, r.x1, len(rowRunes), plainRow)
			}
			slice := string(rowRunes[r.x0:r.x1])
			if !strings.Contains(slice, wantBtn.label) || utf8.RuneCountInString(slice) != r.x1-r.x0 {
				t.Fatalf("%dx%d botão %d: slice=%q não bate com %q", tc.w, tc.h, idx, slice, wantBtn.label)
			}

			m, _ = update(t, m, tea.MouseMsg{
				X:      r.x0 + 2,
				Y:      r.y,
				Button: tea.MouseButtonLeft,
				Action: tea.MouseActionPress,
			})
			if got := <-resp; got != wantBtn.decision {
				t.Fatalf("%dx%d clique botão %d: decisão=%v, quer %v", tc.w, tc.h, idx, got, wantBtn.decision)
			}
		}
	}
}
