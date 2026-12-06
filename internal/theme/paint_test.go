package theme

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
)

func TestCheckPaintedFindsHoles(t *testing.T) {
	defer ForceTrueColor()()
	bg := lipgloss.NewStyle().Background(Ink)
	if err := CheckPainted(bg.Render("tudo pintado")); err != nil {
		t.Fatalf("falso positivo: %v", err)
	}
	if err := CheckPainted(bg.Render("ab") + "  " + bg.Render("cd")); err == nil || !strings.Contains(err.Error(), "colunas 2-3") {
		t.Fatalf("buraco não detectado: %v", err)
	}
}

func TestFrameAndBannerArePainted(t *testing.T) {
	defer ForceTrueColor()()
	for _, s := range TerminalSizes {
		bar := Bar(s.W, "♦ título", "♣", lipgloss.NewStyle().Background(Surface))
		body := lipgloss.NewStyle().Background(Surface).Render("corpo\ncom duas linhas")
		if err := CheckPainted(Frame(s.W, s.H, bar, body, bar, Ink)); err != nil {
			t.Errorf("Frame %dx%d: %v", s.W, s.H, err)
		}
		if err := CheckPainted(Banner(BannerInfo{Version: "1", Dev: "claude", QA: "agy", Dir: "/p"}, BannerOptions{Width: s.W - 6, Background: Surface})); err != nil {
			t.Errorf("Banner %d: %v", s.W, err)
		}
	}
}
