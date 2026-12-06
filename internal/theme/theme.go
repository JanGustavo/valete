// Package theme concentra a paleta e a arte do Valete, compartilhadas pelo
// painel (internal/tui), pelo guia (internal/guide) e pela central/assistentes
// de cmd/valete.
//
// A paleta é escura e de baixa saturação, pensada para longas sessões: o
// texto fica acima de 4.5:1 de contraste (WCAG AA) sem chegar ao branco puro,
// e os acentos semânticos são dessaturados para não "vibrar" no fundo escuro.
// O vermelho da marca (#C8102E) aparece só como fundo de destaque raro; em
// bordas e textos usamos variações mais claras e suaves dele.
package theme

import "github.com/charmbracelet/lipgloss"

// Marca e superfícies.
var (
	// Brand é o vermelho do baralho, reservado a pequenas marcas.
	Brand = lipgloss.Color("#C8102E")
	// Ink é o fundo do painel.
	Ink = lipgloss.Color("#1B1A1E")
	// Surface é o fundo de cartas e caixas.
	Surface = lipgloss.Color("#232127")
	// ErrorSurface é o fundo da caixa de erro.
	ErrorSurface = lipgloss.Color("#2A1F23")
	// CodeSurface é o fundo de blocos de código no guia.
	CodeSurface = lipgloss.Color("#1E1D22")
	// QuoteSurface é o fundo de citações no guia.
	QuoteSurface = lipgloss.Color("#28241F")
	// InlineSurface é o fundo de código inline no guia.
	InlineSurface = lipgloss.Color("#262A31")
	// Hairline é a cor de divisórias e bordas sem foco.
	Hairline = lipgloss.Color("#3A3640")
	// FocusBorder é a borda do elemento em foco (>= 3:1 sobre Ink).
	FocusBorder = lipgloss.Color("#C9505C")
)

// Texto e acentos (todos >= 4.5:1 sobre Ink e Surface).
var (
	// Text é a tinta principal: creme suave, nunca branco puro.
	Text = lipgloss.Color("#E4DED3")
	// Muted é o texto secundário: rótulos, dicas, IDs.
	Muted = lipgloss.Color("#9C9489")
	// Accent é o acento da marca para títulos e o naipe de copas.
	Accent = lipgloss.Color("#E08A93")
	// Success indica conclusão (sálvia).
	Success = lipgloss.Color("#8DBA91")
	// Warning indica atenção ou trabalho em andamento (ocre).
	Warning = lipgloss.Color("#D6AE62")
	// Info indica informação neutra e o naipe de espadas (azul-ardósia).
	Info = lipgloss.Color("#8EAFCC")
	// Danger indica erro.
	Danger = lipgloss.Color("#E5868F")
)

// Title devolve o estilo das barras de título: fundo de superfície e texto
// no acento, em vez de uma faixa vermelha sólida.
func Title() lipgloss.Style {
	return lipgloss.NewStyle().
		Background(Surface).
		Foreground(Accent).
		Bold(true).
		Padding(0, 1)
}
