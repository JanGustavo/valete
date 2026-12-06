// Package guide incorpora e renderiza o guia de primeiro uso (FIRST_USE.md)
// com tema escuro (#1A1A1A, #F5F0E6, #C8102E) e delimitação por cores e cartões.
package guide

import (
	_ "embed"
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/jangustavo/valete/internal/theme"
)

//go:embed FIRST_USE.md
var firstUseMarkdown string

var (
	// Paleta suave compartilhada (internal/theme).
	colorRed       = theme.FocusBorder
	colorRedBright = theme.Danger
	colorCream     = theme.Text
	colorInk       = theme.Ink
	colorCard      = theme.Surface
	colorCodeBg    = theme.CodeSurface
	colorQuoteBg   = theme.QuoteSurface
	colorInlineBg  = theme.InlineSurface
	colorBorder    = theme.Hairline
	colorMuted     = theme.Muted
	colorCyan      = theme.Info
	colorGold      = theme.Warning
	colorGreen     = theme.Success

	h1Style = theme.Title()

	sectionTitleStyle = lipgloss.NewStyle().
				Foreground(colorGold).
				Background(colorCard).
				Bold(true)

	h3Style = lipgloss.NewStyle().
		Foreground(colorCyan).
		Background(colorCard).
		Bold(true)

	bodyStyle = lipgloss.NewStyle().
			Foreground(colorCream).
			Background(colorCard)

	boldStyle = lipgloss.NewStyle().
			Foreground(colorCream).
			Background(colorCard).
			Bold(true)

	inlineCodeStyle = lipgloss.NewStyle().
			Foreground(colorCyan).
			Background(colorInlineBg).
			Bold(true)

	quoteBarStyle = lipgloss.NewStyle().
			Foreground(colorGold).
			Background(colorQuoteBg).
			Bold(true)

	quoteBodyStyle = lipgloss.NewStyle().
			Foreground(colorCream).
			Background(colorQuoteBg)

	codeBlockStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorBorder).
			BorderBackground(colorCard).
			Background(colorCodeBg).
			Foreground(colorCream).
			Padding(0, 1)

	sectionCardStyle = lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(colorBorder).
				BorderBackground(colorInk).
				Background(colorCard).
				Foreground(colorCream).
				Padding(0, 1)
)

// Raw devolve o conteúdo Markdown bruto de FIRST_USE.md.
func Raw() string {
	return firstUseMarkdown
}

// Render converte Markdown simples em cartões estilizados adaptados à largura.
func Render(md string, width int) string {
	if width < 20 {
		width = 20
	}

	lines := strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n")
	var (
		titleLine string
		intro     []string
		sections  []sectionBlock
		current   *sectionBlock
	)

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if titleLine == "" && strings.HasPrefix(trimmed, "# ") {
			titleLine = "♦ " + strings.TrimSpace(strings.TrimPrefix(trimmed, "# ")) + " ♣"
			continue
		}
		if strings.HasPrefix(trimmed, "## ") {
			sec := sectionBlock{title: strings.TrimSpace(strings.TrimPrefix(trimmed, "## "))}
			sections = append(sections, sec)
			current = &sections[len(sections)-1]
			continue
		}
		if current != nil {
			current.lines = append(current.lines, line)
		} else {
			intro = append(intro, line)
		}
	}

	var blocks []string
	if titleLine != "" {
		blocks = append(blocks, h1Style.Width(width).Render(titleLine))
	}
	if introBody := strings.TrimSpace(renderSectionLines(intro, width-4, colorInk)); introBody != "" {
		blocks = append(blocks, introBody)
	}
	for _, sec := range sections {
		blocks = append(blocks, renderSectionCard(sec, width))
	}
	return strings.Join(blocks, "\n\n")
}

type sectionBlock struct {
	title string
	lines []string
}

func renderSectionCard(sec sectionBlock, totalW int) string {
	innerW := max(16, totalW-4)
	header := sectionTitleStyle.Render("◆ " + renderInlinePlain(sec.title))
	rule := lipgloss.NewStyle().
		Foreground(colorRed).
		Background(colorCard).
		Render(strings.Repeat("─", min(innerW, lipgloss.Width(sec.title)+4)))
	body := strings.TrimSpace(renderSectionLines(sec.lines, innerW, colorCard))
	content := header + "\n" + rule
	if body != "" {
		content += "\n" + body
	}
	return theme.Fill(sectionCardStyle.Width(totalW).Render(content), 0, colorCard)
}

func renderSectionLines(lines []string, innerW int, bg lipgloss.TerminalColor) string {
	var out []string
	var inCode bool
	var codeLang string
	var codeBuf []string

	localBody := bodyStyle.Background(bg)

	flushCode := func() {
		if len(codeBuf) == 0 {
			return
		}
		var header string
		if codeLang != "" {
			header = lipgloss.NewStyle().
				Foreground(colorCyan).
				Background(colorCodeBg).
				Bold(true).
				Render("["+codeLang+"]") + "\n"
		}
		styledLines := make([]string, len(codeBuf))
		for i, cl := range codeBuf {
			// O destaque de sintaxe fecha cada palavra com reset, que apaga
			// também o fundo do bloco: Fill devolve o fundo depois de cada um.
			styledLines[i] = theme.Fill(colorizeCodeLine(cl, codeLang), 0, colorCodeBg)
		}
		block := codeBlockStyle.
			BorderBackground(bg).
			Width(innerW).
			Render(header + strings.Join(styledLines, "\n"))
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
			if len(out) > 0 && out[len(out)-1] != "" {
				out = append(out, "")
			}
		case strings.HasPrefix(trimmed, "### "):
			heading := strings.TrimSpace(strings.TrimPrefix(trimmed, "### "))
			out = append(out, h3Style.Background(bg).Width(innerW).Render(renderInlineWithStyle(heading, h3Style.Background(bg), bg)))
		case strings.HasPrefix(trimmed, "> "):
			text := renderInlineWithStyle(strings.TrimSpace(strings.TrimPrefix(trimmed, "> ")), quoteBodyStyle, colorQuoteBg)
			for _, w := range wrapStyledLine(text, innerW-3, colorQuoteBg) {
				out = append(out, quoteBarStyle.Render("┃ ")+quoteBodyStyle.Width(innerW-2).Render(w))
			}
		case strings.HasPrefix(trimmed, "- "), strings.HasPrefix(trimmed, "* "):
			item := renderInlineWithStyle(strings.TrimSpace(trimmed[2:]), localBody, bg)
			bullet := lipgloss.NewStyle().Foreground(colorRedBright).Background(bg).Bold(true).Render("  • ")
			for i, w := range wrapStyledLine(item, innerW-4, bg) {
				prefix := bullet
				if i > 0 {
					prefix = localBody.Render("    ")
				}
				out = append(out, prefix+localBody.Width(innerW-4).Render(w))
			}
		default:
			styled := renderInlineWithStyle(trimmed, localBody, bg)
			for _, w := range wrapStyledLine(styled, innerW, bg) {
				out = append(out, localBody.Width(innerW).Render(w))
			}
		}
	}
	if inCode {
		flushCode()
	}
	return strings.Trim(strings.Join(out, "\n"), "\n")
}

func colorizeCodeLine(line, lang string) string {
	base := lipgloss.NewStyle().Foreground(colorCream).Background(colorCodeBg)
	if lang == "sh" || lang == "bash" {
		if idx := strings.Index(line, "#"); idx != -1 && (idx == 0 || line[idx-1] == ' ') {
			cmdPart := lipgloss.NewStyle().Foreground(colorGreen).Background(colorCodeBg).Render(line[:idx])
			comment := lipgloss.NewStyle().Foreground(colorMuted).Background(colorCodeBg).Italic(true).Render(line[idx:])
			return cmdPart + comment
		}
		if strings.TrimSpace(line) != "" && !strings.HasPrefix(strings.TrimSpace(line), "\\") {
			return lipgloss.NewStyle().Foreground(colorGreen).Background(colorCodeBg).Render(line)
		}
	}
	if lang == "text" {
		s := line
		s = strings.ReplaceAll(s, "DEV", lipgloss.NewStyle().Foreground(colorRedBright).Background(colorCodeBg).Bold(true).Render("DEV"))
		s = strings.ReplaceAll(s, "QA", lipgloss.NewStyle().Foreground(colorCyan).Background(colorCodeBg).Bold(true).Render("QA"))
		s = strings.ReplaceAll(s, "COMPLETED", lipgloss.NewStyle().Foreground(colorGreen).Background(colorCodeBg).Bold(true).Render("COMPLETED"))
		s = strings.ReplaceAll(s, "failed", lipgloss.NewStyle().Foreground(colorRedBright).Background(colorCodeBg).Render("failed"))
		s = strings.ReplaceAll(s, "passed", lipgloss.NewStyle().Foreground(colorGreen).Background(colorCodeBg).Render("passed"))
		return base.Render(s)
	}
	return base.Render(line)
}

func renderInlinePlain(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '`' {
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func renderInlineWithStyle(s string, base lipgloss.Style, bg lipgloss.TerminalColor) string {
	bStyle := boldStyle.Background(bg)
	var b strings.Builder
	for i := 0; i < len(s); {
		if strings.HasPrefix(s[i:], "**") {
			if end := strings.Index(s[i+2:], "**"); end != -1 {
				b.WriteString(renderInlineWithStyle(s[i+2:i+2+end], bStyle, bg))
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

func wrapStyledLine(s string, width int, bg lipgloss.TerminalColor) []string {
	if width <= 10 || lipgloss.Width(s) <= width {
		return []string{s}
	}
	return strings.Split(lipgloss.NewStyle().Width(width).Background(bg).Render(s), "\n")
}
