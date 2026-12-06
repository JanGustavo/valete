package theme

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// cardArt é o valete: uma carta pequena com o J, o rosto e o naipe.
// Cada linha tem a mesma largura em células; só usa glifos de 1 célula.
var cardArt = []string{
	"╭─────╮",
	"│J ▁▁ │",
	"│ (••)│",
	"│  ♥ J│",
	"╰─────╯",
}

// cardArtASCII é o fallback para TERM=dumb ou terminais sem Unicode.
var cardArtASCII = []string{
	"+-----+",
	"|J __ |",
	"| (oo)|",
	"|  <3J|",
	"+-----+",
}

// BannerInfo são as linhas exibidas ao lado da carta.
type BannerInfo struct {
	Version string // ex.: "0.9.1"
	Tagline string // ex.: "orquestra Dev ↔ QA"
	Dev     string // resumo do agente Dev
	QA      string // resumo do agente QA
	Dir     string // diretório do projeto
}

// BannerOptions ajusta a renderização.
type BannerOptions struct {
	// Width é a largura total disponível em células. Zero não limita.
	Width int
	// ASCII troca a arte e os naipes por equivalentes ASCII.
	ASCII bool
	// Background pinta o fundo das células (use a cor do contêiner).
	Background lipgloss.TerminalColor
}

// Banner desenha a carta do valete com as informações à direita, no estilo
// do cabeçalho de boas-vindas do Claude Code e do agy: cinco linhas, sem
// letreiro gigante. Em larguras menores que 40 células, mostra só o texto.
func Banner(info BannerInfo, opts BannerOptions) string {
	art := cardArt
	heart, spade, arrow, dot := "♥", "♠", "↔", "·"
	if opts.ASCII {
		art = cardArtASCII
		heart, spade, arrow, dot = "<3", "^", "<->", "-"
	}

	base := lipgloss.NewStyle()
	if opts.Background != nil {
		base = base.Background(opts.Background)
	}
	edge := base.Foreground(FocusBorder)
	face := base.Foreground(Text)
	suit := base.Foreground(Accent).Bold(true)
	title := base.Foreground(Accent).Bold(true)
	label := base.Foreground(Muted)
	value := base.Foreground(Text)

	tagline := info.Tagline
	if tagline == "" {
		tagline = "orquestra Dev " + arrow + " QA"
	}
	text := []string{
		"",
		title.Render("Valete") + label.Render(versionSuffix(info.Version)+taglineSuffix(dot, tagline, opts.Width)),
		label.Render("Dev "+heart+"  ") + value.Render(orDash(info.Dev)),
		label.Render("QA  "+spade+"  ") + value.Render(orDash(info.QA)),
		label.Render(orDash(info.Dir)),
	}

	if opts.Width > 0 && opts.Width < 40 {
		return strings.Join(clip(text[1:], opts.Width), "\n")
	}

	gap := base.Render("   ")
	textW := 0
	if opts.Width > 0 {
		textW = opts.Width - lipgloss.Width(art[0]) - 3
	}
	if textW > 0 {
		text = clip(text, textW)
	}

	lines := make([]string, len(art))
	for i, row := range art {
		lines[i] = styleArtRow(row, edge, face, suit) + gap + text[i]
	}
	return strings.Join(lines, "\n")
}

// styleArtRow pinta a moldura da carta no tom de foco, o naipe no acento e
// o restante do miolo na tinta.
func styleArtRow(row string, edge, face, suit lipgloss.Style) string {
	runes := []rune(row)
	if len(runes) < 3 {
		return edge.Render(row)
	}
	first, last := string(runes[0]), string(runes[len(runes)-1])
	middle := runes[1 : len(runes)-1]
	if strings.Trim(string(middle), "─-") == "" {
		return edge.Render(row)
	}
	var b strings.Builder
	b.WriteString(edge.Render(first))
	for _, r := range middle {
		if r == '♥' {
			b.WriteString(suit.Render(string(r)))
		} else {
			b.WriteString(face.Render(string(r)))
		}
	}
	b.WriteString(edge.Render(last))
	return b.String()
}

func versionSuffix(v string) string {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if v == "" {
		return ""
	}
	return " v" + v
}

func orDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "—"
	}
	return s
}

// clip trunca cada linha (já estilizada) para caber em width células.
func clip(lines []string, width int) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		if lipgloss.Width(l) > width {
			l = lipgloss.NewStyle().MaxWidth(width).Render(l)
		}
		out[i] = l
	}
	return out
}

// taglineSuffix some com o slogan em telas estreitas, onde ele seria cortado.
func taglineSuffix(dot, tagline string, width int) string {
	if width > 0 && width < NarrowWidth {
		return ""
	}
	return " " + dot + " " + tagline
}
