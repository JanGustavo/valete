package theme

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
)

func TestFrameFillsTerminalAndPinsFooter(t *testing.T) {
	for _, size := range []struct{ w, h int }{{80, 24}, {150, 50}, {60, 12}} {
		out := Frame(size.w, size.h, "HEAD", "corpo", "PE", Ink)
		lines := strings.Split(out, "\n")
		if len(lines) != size.h {
			t.Fatalf("%dx%d: %d linhas, quer %d", size.w, size.h, len(lines), size.h)
		}
		if !strings.Contains(lines[0], "HEAD") || !strings.Contains(lines[len(lines)-1], "PE") {
			t.Fatalf("%dx%d: header/footer fora do lugar:\n%s", size.w, size.h, out)
		}
		for i, l := range lines {
			if lipgloss.Width(l) > size.w {
				t.Fatalf("%dx%d: linha %d com %d células", size.w, size.h, i, lipgloss.Width(l))
			}
		}
	}
}

func TestFrameClipsTallBodyKeepingChrome(t *testing.T) {
	body := strings.Repeat("linha\n", 40) + "FIM"
	out := Frame(40, 10, "HEAD", body, "PE", Ink)
	lines := strings.Split(out, "\n")
	if len(lines) != 10 || !strings.Contains(lines[9], "PE") || !strings.Contains(lines[0], "HEAD") {
		t.Fatalf("chrome perdido em terminal baixo:\n%s", out)
	}
	if strings.Contains(out, "FIM") {
		t.Fatal("corpo deveria ser cortado por baixo")
	}
}

func TestFrameTinyAndUnknownSizes(t *testing.T) {
	if out := Frame(40, 1, "HEAD", "x", "PE", Ink); strings.Count(out, "\n") != 0 {
		t.Fatalf("altura 1 deveria render 1 linha: %q", out)
	}
	if out := Frame(0, 0, "HEAD", "x", "PE", Ink); !strings.Contains(out, "HEAD") || !strings.Contains(out, "PE") {
		t.Fatalf("tamanho desconhecido perdeu partes: %q", out)
	}
}
