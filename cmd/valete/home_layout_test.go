package main

import (
	"context"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
)

func layoutTestModel(w, h int) homeModel {
	m := newHomeModel(context.Background(), "/p", cliDeps{}, hubSnapshot{
		dir: "/home/x", profileLabel: "padrão", profilesLine: "nenhum",
		devSummary: "fake", qaSummary: "fake", qaSession: "nova",
	})
	m.width, m.height = w, h
	return m
}

// A central ocupa exatamente o terminal, com o rodapé na última linha, e o
// menu inteiro continua visível em terminais baixos.
func TestHomeFillsTerminalAndKeepsMenuVisible(t *testing.T) {
	for _, size := range []struct{ w, h int }{{150, 40}, {80, 24}, {70, 18}, {45, 30}, {40, 15}} {
		m := layoutTestModel(size.w, size.h)
		lines := strings.Split(m.View(), "\n")
		if len(lines) != size.h {
			t.Fatalf("%dx%d: %d linhas", size.w, size.h, len(lines))
		}
		if !strings.Contains(lines[len(lines)-1], "Enter") {
			t.Fatalf("%dx%d: rodapé não está na última linha: %q", size.w, size.h, lines[len(lines)-1])
		}
		view := m.View()
		for _, it := range m.menuItems() {
			if !strings.Contains(view, strings.TrimSpace(it.label)) {
				t.Fatalf("%dx%d: item %q cortado:\n%s", size.w, size.h, it.label, view)
			}
		}
		for i, l := range lines {
			if lipgloss.Width(l) > size.w {
				t.Fatalf("%dx%d: linha %d larga demais (%d)", size.w, size.h, i, lipgloss.Width(l))
			}
		}
	}
}

func TestHomeShowsCardOnlyWhenTallEnough(t *testing.T) {
	if !strings.Contains(layoutTestModel(100, 40).View(), "╭─────╮") {
		t.Fatal("terminal alto deveria mostrar a carta do valete")
	}
	if strings.Contains(layoutTestModel(100, 20).View(), "╭─────╮") {
		t.Fatal("terminal baixo deveria esconder a carta do valete")
	}
}
