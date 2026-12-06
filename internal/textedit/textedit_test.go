package textedit

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestApplyEditsLikeAShell(t *testing.T) {
	type step struct {
		msg  tea.KeyMsg
		want string
	}
	text := ""
	for i, s := range []step{
		{tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("criar o")}, "criar o"},
		{tea.KeyMsg{Type: tea.KeySpace}, "criar o "},
		{tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("parser")}, "criar o parser"},
		{tea.KeyMsg{Type: tea.KeyBackspace, Alt: true}, "criar o "},
		{tea.KeyMsg{Type: tea.KeyBackspace, Alt: true}, "criar "},
		{tea.KeyMsg{Type: tea.KeyCtrlW}, ""},
		{tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("ab")}, "ab"},
		{tea.KeyMsg{Type: tea.KeyBackspace}, "a"},
		{tea.KeyMsg{Type: tea.KeyCtrlU}, ""},
	} {
		var ok bool
		text, ok = Apply(text, s.msg, true)
		if !ok || text != s.want {
			t.Fatalf("passo %d (%s): %q ok=%v, quer %q", i, s.msg, text, ok, s.want)
		}
	}
	if _, ok := Apply("x", tea.KeyMsg{Type: tea.KeyEnter}, true); ok {
		t.Fatal("Enter não é edição: quem chama decide")
	}
}

// Colar com Ctrl+Shift+V chega como um KeyRunes com Paste=true; o XFCE cola
// as quebras como \r, que levavam o cursor ao início da linha e
// embaralhavam a tela.
func TestPasteNormalizesLineBreaks(t *testing.T) {
	paste := tea.KeyMsg{Type: tea.KeyRunes, Paste: true, Runes: []rune("# TÍTULO\r\rVocê é\r\n\t- item\x1b")}
	got, _ := Apply("", paste, true)
	if got != "# TÍTULO\n\nVocê é\n    - item" {
		t.Fatalf("multilinha = %q", got)
	}
	got, _ = Apply("", paste, false)
	if strings.ContainsAny(got, "\r\n") {
		t.Fatalf("linha única com quebra: %q", got)
	}
}

func TestDeleteWordAndLineAcrossBreaks(t *testing.T) {
	if got := DeleteWord("a\nb  "); got != "a\n" {
		t.Fatalf("DeleteWord = %q", got)
	}
	if got := DeleteWord("a\n"); got != "a" {
		t.Fatalf("DeleteWord na quebra = %q", got)
	}
	if got := DeleteLine("um\ndois"); got != "um\n" {
		t.Fatalf("DeleteLine = %q", got)
	}
	if got := DeleteLine("um\n"); got != "um" {
		t.Fatalf("DeleteLine vazia = %q", got)
	}
}

func TestBoxKeepsEndVisibleWithinSize(t *testing.T) {
	text := strings.Repeat("linha com várias palavras para quebrar\n", 40) + "fim"
	lines := Box(text, 30, 6)
	if len(lines) != 6 {
		t.Fatalf("%d linhas, quer 6", len(lines))
	}
	for _, l := range lines {
		if n := len([]rune(l)); n > 30 {
			t.Fatalf("linha com %d colunas > 30: %q", n, l)
		}
		if strings.ContainsAny(l, "\r\n") {
			t.Fatalf("linha com quebra: %q", l)
		}
	}
	if !strings.HasPrefix(lines[0], "↑ ") || !strings.Contains(lines[0], "41 linhas") {
		t.Fatalf("cabeçalho = %q", lines[0])
	}
	if lines[5] != "  fim█" {
		t.Fatalf("fim não visível: %q", lines[5])
	}
	if got := Box("oi", 30, 6); len(got) != 1 || got[0] != "> oi█" {
		t.Fatalf("texto curto = %q", got)
	}
}
