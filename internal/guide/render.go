// Package guide incorpora e renderiza o guia de primeiro uso (FIRST_USE.md)
// com o tema de baralho do Valete, usando apenas stdlib e Lipgloss/Bubble Tea.
package guide

import (
	_ "embed"
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

//go:embed FIRST_USE.md
var firstUseMarkdown string

var (
	colorRed    = lipgloss.Color("#C8102E")
	colorCream  = lipgloss.Color("#F5F0E6")
	colorInk    = lipgloss.Color("#1A1A1A")
	colorMuted  = lipgloss.Color("#5A5449")
	colorCodeBg = lipgloss.Color("#EAE2D3")

	h1Style = lipgloss.NewStyle().
		Background(colorRed).
		Foreground(colorCream).
		Bold(true).
		Padding(0, 1)

	h2Style = lipgloss.NewStyle().
		Foreground(colorRed).
		Background(colorCream).
		Bold(true)

	h3Style = lipgloss.NewStyle().
		Foreground(colorInk).
		Background(colorCream).
		Bold(true)

	bodyStyle = lipgloss.NewStyle().
			Foreground(colorInk).
			Background(colorCream)

	boldStyle = lipgloss.NewStyle().
			Foreground(colorInk).
			Background(colorCream).
			Bold(true)

	inlineCodeStyle = lipgloss.NewStyle().
			Foreground(colorRed).
			Background(colorCodeBg).
			Bold(true)

	quoteBarStyle = lipgloss.NewStyle().
			Foreground(colorRed).
			Background(colorCream).
			Bold(true)

	codeBlockStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorMuted).
			BorderBackground(colorCream).
			Background(colorCodeBg).
			Foreground(colorInk).
			Padding(0, 1)
)

// Raw devolve o conteúdo Markdown bruto de FIRST_USE.md.
func Raw() string {
	return firstUseMarkdown
}

// Render converte Markdown simples em texto estilizado para a largura dada.
func Render(md string, width int) string {
	if width < 40 {
		width = 40
	}
	if width > 100 {
		width = 100
	}

	lines := strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n")
	var out []string
	var inCode bool
	var codeLang string
	var codeBuf []string

	flushCode := func() {
		if len(codeBuf) == 0 {
			return
		}
		header := ""
		if codeLang != "" {
			header = lipgloss.NewStyle().
				Foreground(colorMuted).
				Background(colorCodeBg).
				Italic(true).
				Render(codeLang) + "\n"
		}
		block := codeBlockStyle.Width(width - 2).Render(header + strings.Join(codeBuf, "\n"))
		out = append(out, block)
		codeBuf = nil
		codeLang = ""
	}

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)

		if strings.HasPrefix(trimmed, "```") {
			if inCode {
				inCode = false
				flushCode()
			} else {
				inCode = true
				codeLang = strings.TrimSpace(strings.TrimPrefix(trimmed, "```"))
			}
			continue
		}
		if inCode {
			codeBuf = append(codeBuf, line)
			continue
		}

		switch {
		case trimmed == "":
			out = append(out, "")
		case strings.HasPrefix(trimmed, "# "):
			title := "♦ " + strings.TrimSpace(strings.TrimPrefix(trimmed, "# ")) + " ♣"
			out = append(out, h1Style.Width(width).Render(title))
		case strings.HasPrefix(trimmed, "## "):
			heading := strings.TrimSpace(strings.TrimPrefix(trimmed, "## "))
			rule := lipgloss.NewStyle().Foreground(colorMuted).Background(colorCream).Render(strings.Repeat("─", min(width, lipgloss.Width(heading)+6)))
			out = append(out, h2Style.Width(width).Render(heading), rule)
		case strings.HasPrefix(trimmed, "### "):
			heading := strings.TrimSpace(strings.TrimPrefix(trimmed, "### "))
			out = append(out, h3Style.Width(width).Render(heading))
		case strings.HasPrefix(trimmed, "> "):
			text := renderInline(strings.TrimSpace(strings.TrimPrefix(trimmed, "> ")))
			wrapped := wrapStyledLine(text, width-3)
			for _, w := range wrapped {
				out = append(out, quoteBarStyle.Render("│ ")+bodyStyle.Width(width-2).Render(w))
			}
		case strings.HasPrefix(trimmed, "- "), strings.HasPrefix(trimmed, "* "):
			item := renderInline(strings.TrimSpace(trimmed[2:]))
			for i, w := range wrapStyledLine(item, width-4) {
				prefix := "  • "
				if i > 0 {
					prefix = "    "
				}
				out = append(out, bodyStyle.Width(width).Render(prefix+w))
			}
		default:
			styled := renderInline(trimmed)
			for _, w := range wrapStyledLine(styled, width) {
				out = append(out, bodyStyle.Width(width).Render(w))
			}
		}
	}
	if inCode {
		flushCode()
	}
	return strings.Join(out, "\n")
}

func renderInline(s string) string {
	return renderInlineWithStyle(s, bodyStyle)
}

func renderInlineWithStyle(s string, base lipgloss.Style) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		if strings.HasPrefix(s[i:], "**") {
			if end := strings.Index(s[i+2:], "**"); end != -1 {
				b.WriteString(renderInlineWithStyle(s[i+2:i+2+end], boldStyle))
				i += 4 + end
				continue
			}
		}
		if s[i] == '`' {
			if end := strings.IndexByte(s[i+1:], '`'); end != -1 {
				b.WriteString(inlineCodeStyle.Render(fmt.Sprintf(" %s ", s[i+1:i+1+end])))
				i += 2 + end
				continue
			}
		}
		next := len(s)
		if idx := strings.Index(s[i+1:], "**"); idx != -1 && i+1+idx < next {
			next = i + 1 + idx
		}
		if idx := strings.IndexByte(s[i+1:], '`'); idx != -1 && i+1+idx < next {
			next = i + 1 + idx
		}
		b.WriteString(base.Render(s[i:next]))
		i = next
	}
	return b.String()
}

func wrapStyledLine(s string, width int) []string {
	if width <= 10 || lipgloss.Width(s) <= width {
		return []string{s}
	}
	return strings.Split(lipgloss.NewStyle().Width(width).Background(colorCream).Render(s), "\n")
}
