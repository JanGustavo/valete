package textedit

import (
	"fmt"
	"strings"
)

// row é uma linha visual: runas [start,end) do texto; last marca a última
// linha visual de uma linha lógica (o cursor no \n fica nela).
type row struct {
	start, end int
	first      bool // primeira linha visual do texto (recebe "> ")
	last       bool
}

// Style é a forma de lipgloss.Style.Render.
type Style = func(...string) string

// Box devolve as linhas para mostrar o campo em width colunas e no máximo
// rows linhas, com o cursor desenhado por cursor() sobre a letra em que
// está (ou um espaço no fim). text() estiliza o resto. Se o texto não
// couber, a primeira linha diz quanto ficou acima/abaixo; a linha do
// cursor fica sempre visível.
func (f Field) Box(width, rows int, text, cursor Style) []string {
	if text == nil {
		text = func(s ...string) string { return strings.Join(s, "") }
	}
	if cursor == nil {
		cursor = func(...string) string { return "█" }
	}
	width, rows = max(6, width), max(1, rows)
	r := []rune(f.Text)
	pos := f.Pos()
	vis := layout(r, width-3) // "> " + espaço para o cursor no fim

	cur := len(vis) - 1
	for i, v := range vis {
		if pos >= v.start && (pos < v.end || (pos == v.end && v.last)) {
			cur = i
			break
		}
	}

	from, to := 0, len(vis)
	if len(vis) > rows {
		keep := max(1, rows-1)
		from = min(max(cur-keep+1, 0), len(vis)-keep)
		to = from + keep
	}

	var out []string
	if from > 0 || to < len(vis) {
		var parts []string
		if from > 0 {
			parts = append(parts, fmt.Sprintf("↑ %d acima", from))
		}
		if to < len(vis) {
			parts = append(parts, fmt.Sprintf("↓ %d abaixo", len(vis)-to))
		}
		parts = append(parts, fmt.Sprintf("%d linhas, %d caracteres", strings.Count(f.Text, "\n")+1, len(r)))
		head := strings.Join(parts, " · ")
		if rows == 1 {
			from, to = cur, cur+1
		} else {
			out = append(out, text(cut(head, width)))
		}
	}
	for i := from; i < to; i++ {
		v := vis[i]
		prefix := "  "
		if v.first {
			prefix = "> "
		}
		if i != cur {
			out = append(out, text(prefix+string(r[v.start:v.end])))
			continue
		}
		under, after := " ", ""
		if pos < v.end {
			under, after = string(r[pos]), string(r[pos+1:v.end])
		}
		out = append(out, text(prefix+string(r[v.start:pos]))+cursor(under)+text(after))
	}
	return out
}

// layout quebra o texto em linhas visuais de até width runas, preferindo
// quebrar depois de um espaço.
func layout(r []rune, width int) []row {
	width = max(2, width)
	var out []row
	start := 0
	for i := 0; i <= len(r); i++ {
		if i < len(r) && r[i] != '\n' {
			continue
		}
		s := start
		for i-s > width {
			at := s + width
			for j := s + width; j > s+width/2; j-- {
				if r[j-1] == ' ' {
					at = j
					break
				}
			}
			out = append(out, row{start: s, end: at})
			s = at
		}
		out = append(out, row{start: s, end: i, last: true})
		start = i + 1
	}
	out[0].first = true
	return out
}

func cut(s string, width int) string {
	r := []rune(s)
	if len(r) <= width {
		return s
	}
	return string(r[:width-1]) + "…"
}
