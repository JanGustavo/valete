// Package textedit é a edição dos campos de texto do Valete (objetivo da
// tarefa, regras de contexto, nomes) com os atalhos de um terminal: cursor
// com setas, Home/End, pular e apagar palavras, colar textos grandes
// (bracketed paste, Ctrl+Shift+V) e uma caixa de altura fixa para mostrar.
package textedit

import (
	"strings"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"
)

// Field é um campo de texto com cursor. After conta as runas depois do
// cursor: o valor zero (e qualquer texto novo) deixa o cursor no fim.
type Field struct {
	Text  string
	After int
}

// NewField cria um campo com o cursor no fim do texto.
func NewField(s string) Field { return Field{Text: s} }

// Pos é a posição do cursor em runas, a partir do início.
func (f Field) Pos() int {
	n := len([]rune(f.Text))
	return n - min(max(f.After, 0), n)
}

func (f *Field) set(r []rune, pos int) {
	pos = min(max(pos, 0), len(r))
	f.Text, f.After = string(r), len(r)-pos
}

// Apply aplica a tecla. handled=false quando a tecla não é de edição
// (Enter, Esc, PgUp...) ou, em ↑/↓, quando o texto tem uma linha só: aí
// quem chamou decide (rolar a tela, mover numa lista).
//
//	←/→  Ctrl+B/Ctrl+F            letra anterior/seguinte
//	Alt+←/→ Ctrl+←/→ Alt+B/Alt+F  palavra anterior/seguinte
//	Home/End  Ctrl+A/Ctrl+E       início/fim da linha
//	Ctrl+Home/Ctrl+End            início/fim do texto
//	↑/↓                           linha de cima/baixo (texto com várias linhas)
//	Backspace / Delete Ctrl+D     apaga antes/depois do cursor
//	Alt+Backspace Ctrl+W / Alt+D  apaga a palavra antes/depois
//	Ctrl+U / Ctrl+K               apaga até o início/fim da linha
//	letras, espaço, colar         inserem no cursor (sem multiline, \n vira espaço)
func (f *Field) Apply(msg tea.KeyMsg, multiline bool) bool {
	r := []rune(f.Text)
	pos := f.Pos()
	switch msg.String() {
	case "left", "ctrl+b":
		f.set(r, pos-1)
	case "right", "ctrl+f":
		f.set(r, pos+1)
	case "alt+left", "ctrl+left", "alt+b":
		f.set(r, wordLeft(r, pos))
	case "alt+right", "ctrl+right", "alt+f":
		f.set(r, wordRight(r, pos))
	case "home", "ctrl+a":
		f.set(r, lineStart(r, pos))
	case "end", "ctrl+e":
		f.set(r, lineEnd(r, pos))
	case "ctrl+home":
		f.set(r, 0)
	case "ctrl+end":
		f.set(r, len(r))
	case "up", "down":
		if !strings.Contains(f.Text, "\n") {
			return false
		}
		f.set(r, vertical(r, pos, msg.String() == "up"))
	case "backspace", "ctrl+h":
		if pos > 0 {
			f.set(append(r[:pos-1:pos-1], r[pos:]...), pos-1)
		}
	case "delete", "ctrl+d":
		if pos < len(r) {
			f.set(append(r[:pos:pos], r[pos+1:]...), pos)
		}
	case "alt+backspace", "ctrl+w":
		to := wordLeft(r, pos)
		f.set(append(r[:to:to], r[pos:]...), to)
	case "alt+d", "alt+delete":
		to := wordRight(r, pos)
		f.set(append(r[:pos:pos], r[to:]...), pos)
	case "ctrl+u":
		from := lineStart(r, pos)
		if from == pos && pos > 0 { // início da linha: junta com a de cima
			from--
		}
		f.set(append(r[:from:from], r[pos:]...), from)
	case "ctrl+k":
		to := lineEnd(r, pos)
		if to == pos && pos < len(r) {
			to++
		}
		f.set(append(r[:pos:pos], r[to:]...), pos)
	default:
		var ins string
		switch {
		case msg.Type == tea.KeySpace:
			ins = " "
		case msg.Type == tea.KeyRunes && (!msg.Alt || msg.Paste):
			ins = Normalize(string(msg.Runes), multiline)
		default:
			return false
		}
		add := []rune(ins)
		out := make([]rune, 0, len(r)+len(add))
		out = append(append(append(out, r[:pos]...), add...), r[pos:]...)
		f.set(out, pos+len(add))
	}
	return true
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

// wordLeft volta até o início da palavra anterior (pulando espaços), como
// Alt+B no bash. Uma quebra de linha conta como palavra.
func wordLeft(r []rune, pos int) int {
	for pos > 0 && r[pos-1] == ' ' {
		pos--
	}
	if pos > 0 && r[pos-1] == '\n' {
		return pos - 1
	}
	for pos > 0 && !unicode.IsSpace(r[pos-1]) {
		pos--
	}
	return pos
}

// wordRight avança até o fim da próxima palavra, como Alt+F no bash.
func wordRight(r []rune, pos int) int {
	for pos < len(r) && r[pos] == ' ' {
		pos++
	}
	if pos < len(r) && r[pos] == '\n' {
		return pos + 1
	}
	for pos < len(r) && !unicode.IsSpace(r[pos]) {
		pos++
	}
	return pos
}

func lineStart(r []rune, pos int) int {
	for pos > 0 && r[pos-1] != '\n' {
		pos--
	}
	return pos
}

func lineEnd(r []rune, pos int) int {
	for pos < len(r) && r[pos] != '\n' {
		pos++
	}
	return pos
}

// vertical vai para a linha de cima/baixo mantendo a coluna (ou o fim da
// linha, se ela for mais curta); na primeira/última linha vai ao início/fim.
func vertical(r []rune, pos int, up bool) int {
	start := lineStart(r, pos)
	col := pos - start
	if up {
		if start == 0 {
			return 0
		}
		prev := lineStart(r, start-1)
		return min(prev+col, start-1)
	}
	end := lineEnd(r, pos)
	if end == len(r) {
		return len(r)
	}
	return min(end+1+col, lineEnd(r, end+1))
}
