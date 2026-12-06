package textedit

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func key(s string) tea.KeyMsg {
	switch s {
	case "left":
		return tea.KeyMsg{Type: tea.KeyLeft}
	case "right":
		return tea.KeyMsg{Type: tea.KeyRight}
	case "alt+left":
		return tea.KeyMsg{Type: tea.KeyLeft, Alt: true}
	case "alt+right":
		return tea.KeyMsg{Type: tea.KeyRight, Alt: true}
	case "ctrl+left":
		return tea.KeyMsg{Type: tea.KeyCtrlLeft}
	case "home":
		return tea.KeyMsg{Type: tea.KeyHome}
	case "end":
		return tea.KeyMsg{Type: tea.KeyEnd}
	case "ctrl+home":
		return tea.KeyMsg{Type: tea.KeyCtrlHome}
	case "ctrl+end":
		return tea.KeyMsg{Type: tea.KeyCtrlEnd}
	case "up":
		return tea.KeyMsg{Type: tea.KeyUp}
	case "down":
		return tea.KeyMsg{Type: tea.KeyDown}
	case "backspace":
		return tea.KeyMsg{Type: tea.KeyBackspace}
	case "delete":
		return tea.KeyMsg{Type: tea.KeyDelete}
	case "alt+backspace":
		return tea.KeyMsg{Type: tea.KeyBackspace, Alt: true}
	case "ctrl+w":
		return tea.KeyMsg{Type: tea.KeyCtrlW}
	case "alt+d":
		return tea.KeyMsg{Type: tea.KeyRunes, Alt: true, Runes: []rune("d")}
	case "ctrl+a":
		return tea.KeyMsg{Type: tea.KeyCtrlA}
	case "ctrl+e":
		return tea.KeyMsg{Type: tea.KeyCtrlE}
	case "ctrl+u":
		return tea.KeyMsg{Type: tea.KeyCtrlU}
	case "ctrl+k":
		return tea.KeyMsg{Type: tea.KeyCtrlK}
	case " ":
		return tea.KeyMsg{Type: tea.KeySpace}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

// show desenha o cursor como | para comparar.
func show(f Field) string {
	r := []rune(f.Text)
	p := f.Pos()
	return string(r[:p]) + "|" + string(r[p:])
}

func TestKeysMoveAndEditLikeATerminal(t *testing.T) {
	f := NewField("")
	for i, s := range []struct{ key, want string }{
		{"criar o parser", "criar o parser|"},
		{"left", "criar o parse|r"},
		{"alt+left", "criar o |parser"},
		{"ctrl+left", "criar |o parser"},
		{"home", "|criar o parser"},
		{"alt+right", "criar| o parser"},
		{"end", "criar o parser|"},
		{"ctrl+a", "|criar o parser"},
		{"delete", "|riar o parser"},
		{"C", "C|riar o parser"},
		{"right", "Cr|iar o parser"},
		{"backspace", "C|iar o parser"},
		{"r", "Cr|iar o parser"},
		{"alt+d", "Cr| o parser"},
		{"ctrl+e", "Cr o parser|"},
		{"alt+backspace", "Cr o |"},
		{"ctrl+w", "Cr |"},
		{"ctrl+u", "|"},
		{"a b c", "a b c|"},
		{"home", "|a b c"},
		{"ctrl+k", "|"},
	} {
		if !f.Apply(key(s.key), true) {
			t.Fatalf("passo %d: %q não tratado", i, s.key)
		}
		if got := show(f); got != s.want {
			t.Fatalf("passo %d (%s): %q, quer %q", i, s.key, got, s.want)
		}
	}
	if f.Apply(tea.KeyMsg{Type: tea.KeyEnter}, true) {
		t.Fatal("Enter não é edição: quem chama decide")
	}
	if f.Apply(key("up"), true) {
		t.Fatal("↑ em texto de uma linha fica para quem chama (rolar, lista)")
	}
}

func TestMultilineCursor(t *testing.T) {
	f := NewField("título\ncurta\numa linha longa")
	for i, s := range []struct{ key, want string }{
		{"up", "título\ncurta|\numa linha longa"},
		{"up", "títul|o\ncurta\numa linha longa"},
		{"down", "título\ncurta|\numa linha longa"},
		{"home", "título\n|curta\numa linha longa"},
		{"backspace", "título|curta\numa linha longa"},
		{"\n", "título\n|curta\numa linha longa"},
		{"ctrl+u", "título|curta\numa linha longa"},
		{"ctrl+home", "|títulocurta\numa linha longa"},
		{"ctrl+end", "títulocurta\numa linha longa|"},
	} {
		f.Apply(key(s.key), true)
		if got := show(f); got != s.want {
			t.Fatalf("passo %d (%q): %q, quer %q", i, s.key, got, s.want)
		}
	}
}

// Colar com Ctrl+Shift+V chega como KeyRunes com Paste=true; o XFCE cola
// as quebras como \r, que embaralhavam a tela. Cola no lugar do cursor.
func TestPasteAtCursorNormalizesBreaks(t *testing.T) {
	f := NewField("[]")
	f.Apply(key("left"), true)
	f.Apply(tea.KeyMsg{Type: tea.KeyRunes, Paste: true, Runes: []rune("# T\r\rVocê\r\n\tx\x1b")}, true)
	if got := show(f); got != "[# T\n\nVocê\n    x|]" {
		t.Fatalf("colar multilinha = %q", got)
	}
	g := NewField("")
	g.Apply(tea.KeyMsg{Type: tea.KeyRunes, Paste: true, Runes: []rune("a\rb")}, false)
	if g.Text != "a b" {
		t.Fatalf("colar em linha única = %q", g.Text)
	}
	h := NewField("x")
	if h.Apply(tea.KeyMsg{Type: tea.KeyRunes, Alt: true, Runes: []rune("z")}, true) || h.Text != "x" {
		t.Fatalf("alt+letra desconhecida não deve virar texto: %q", h.Text)
	}
}

func TestBoxFollowsCursorWithinSize(t *testing.T) {
	text := strings.Repeat("linha com várias palavras para quebrar\n", 40) + "fim"
	f := NewField(text)
	mark := func(s ...string) string { return "[" + strings.Join(s, "") + "]" }
	lines := f.Box(30, 6, nil, mark)
	if len(lines) != 6 {
		t.Fatalf("%d linhas, quer 6", len(lines))
	}
	for _, l := range lines {
		if n := len([]rune(l)); n > 32 { // 30 + os colchetes do cursor de teste
			t.Fatalf("linha com %d colunas: %q", n, l)
		}
	}
	if !strings.HasPrefix(lines[0], "↑ ") || !strings.Contains(lines[0], "41 linhas") {
		t.Fatalf("cabeçalho = %q", lines[0])
	}
	if lines[5] != "  fim[ ]" {
		t.Fatalf("fim/cursor não visível: %q", lines[5])
	}

	f.Apply(key("ctrl+home"), true)
	lines = f.Box(30, 6, nil, mark)
	if !strings.Contains(lines[0], "↓ ") || lines[1] != "> [l]inha com várias palavras " {
		t.Fatalf("cursor no início não visível:\n%s", strings.Join(lines, "\n"))
	}
	if got := NewField("oi").Box(30, 6, nil, mark); len(got) != 1 || got[0] != "> oi[ ]" {
		t.Fatalf("texto curto = %q", got)
	}
}
