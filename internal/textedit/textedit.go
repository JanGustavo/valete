// Package textedit é a edição mínima dos campos de texto do Valete (objetivo
// da tarefa, regras de contexto, nomes): digitar, colar textos grandes
// (bracketed paste, Ctrl+Shift+V), apagar letra, palavra ou linha como num
// shell, e mostrar o texto em uma caixa de altura fixa.
package textedit

import (
	"fmt"
	"strings"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"
)

// Apply aplica a tecla ao texto. handled=false quando a tecla não é de
// edição (Enter, Esc, setas...) e cabe a quem chamou tratá-la.
//
//	letras, espaço, colar   acrescentam (multiline=false troca \n por espaço)
//	backspace               apaga a última letra
//	alt+backspace, ctrl+w   apagam a última palavra
//	ctrl+u                  apaga a linha atual (ou a quebra, se vazia)
func Apply(text string, msg tea.KeyMsg, multiline bool) (string, bool) {
	switch msg.String() {
	case "alt+backspace", "ctrl+w":
		return DeleteWord(text), true
	case "ctrl+u":
		return DeleteLine(text), true
	}
	switch msg.Type {
	case tea.KeyBackspace:
		if msg.Alt {
			return DeleteWord(text), true
		}
		return dropLastRune(text), true
	case tea.KeySpace:
		return text + " ", true
	case tea.KeyRunes:
		return text + Normalize(string(msg.Runes), multiline), true
	}
	return text, false
}

// Normalize prepara texto digitado ou colado: quebras \r\n e \r (o XFCE e
// outros terminais colam com \r) viram \n, tab vira 4 espaços e os demais
// caracteres de controle saem. Sem multiline, as quebras viram espaço.
func Normalize(s string, multiline bool) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	s = strings.ReplaceAll(s, "\t", "    ")
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '\n' && !multiline:
			b.WriteRune(' ')
		case r == '\n':
			b.WriteRune(r)
		case unicode.IsControl(r):
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// DeleteWord apaga a palavra antes do fim, junto com os espaços depois
// dela, como Alt+Backspace no bash/zsh. Uma quebra de linha é uma palavra.
func DeleteWord(text string) string {
	r := []rune(text)
	i := len(r)
	for i > 0 && r[i-1] == ' ' {
		i--
	}
	if i > 0 && r[i-1] == '\n' {
		return string(r[:i-1])
	}
	for i > 0 && !unicode.IsSpace(r[i-1]) {
		i--
	}
	return string(r[:i])
}

// DeleteLine apaga a linha atual; numa linha vazia, apaga a quebra.
func DeleteLine(text string) string {
	if strings.HasSuffix(text, "\n") {
		return strings.TrimSuffix(text, "\n")
	}
	if i := strings.LastIndexByte(text, '\n'); i >= 0 {
		return text[:i+1]
	}
	return ""
}

func dropLastRune(s string) string {
	r := []rune(s)
	if len(r) == 0 {
		return s
	}
	return string(r[:len(r)-1])
}

// Box devolve as linhas para mostrar o texto em width colunas e no máximo
// rows linhas, com o cursor █ no fim. Se não couber, a primeira linha
// avisa quanto ficou acima e o tamanho do texto; o fim (onde se digita)
// fica sempre visível.
func Box(text string, width, rows int) []string {
	width = max(4, width)
	rows = max(1, rows)
	var lines []string
	for i, l := range strings.Split(text+"█", "\n") {
		prefix := "  "
		if i == 0 {
			prefix = "> "
		}
		lines = append(lines, wrap(prefix+l, width)...)
	}
	if len(lines) <= rows {
		return lines
	}
	keep := max(1, rows-1)
	hidden := len(lines) - keep
	head := fmt.Sprintf("↑ %d linhas acima · %d linhas, %d caracteres", hidden, strings.Count(text, "\n")+1, len([]rune(text)))
	if rows == 1 {
		return lines[len(lines)-1:]
	}
	return append([]string{cut(head, width)}, lines[len(lines)-keep:]...)
}

func wrap(s string, width int) []string {
	r := []rune(s)
	if len(r) <= width {
		return []string{s}
	}
	var out []string
	for len(r) > width {
		at := width
		for j := width; j > width/2; j-- {
			if r[j-1] == ' ' {
				at = j
				break
			}
		}
		out = append(out, string(r[:at]))
		r = r[at:]
	}
	return append(out, string(r))
}

func cut(s string, width int) string {
	r := []rune(s)
	if len(r) <= width {
		return s
	}
	return string(r[:width-1]) + "…"
}
