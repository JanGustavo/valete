package main

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/jangustavo/valete/internal/handoff"
	"github.com/jangustavo/valete/internal/textedit"
	"github.com/jangustavo/valete/internal/theme"
)

func (m homeModel) View() string {
	outerW := m.width
	if outerW <= 0 {
		outerW = 96
	}
	cardW, padX, innerW := theme.CardLayout(outerW, 104)

	// O nome e a versão já aparecem na carta do valete; a faixa só situa a tela.
	left := "♦ central do projeto"
	right := "♣"
	header := theme.Bar(outerW, left, right, lipgloss.NewStyle().Background(cfgCard).Foreground(cfgAccent).Bold(true))

	var body string
	switch m.screen {
	case hubScreenMenu:
		body = m.renderMenuBody(innerW)
	case hubScreenGoalInput:
		body = m.renderPromptModal("▶ NOVA TAREFA (Dev ♥ ↔ QA ♠)", "Descreva o objetivo que o Dev deve implementar e o QA validar:", innerW)
	case hubScreenContext:
		body = m.renderContextBody(innerW)
	case hubScreenContextAdd:
		sc := contextTabScopes[m.tab]
		body = m.renderPromptModal(fmt.Sprintf("+ ADICIONAR REGRA AO CONTEXTO (%s)", strings.ToUpper(sc)), "Digite a regra ou restrição para anexar ao arquivo:", innerW)
	case hubScreenContextAI:
		sc := contextTabScopes[m.tab]
		body = m.renderPromptModal(fmt.Sprintf("✦ REFATORAR / ATUALIZAR CONTEXTO VIA IA (%s)", strings.ToUpper(sc)), "Peça o que o agente deve adicionar, organizar ou refatorar neste contexto:", innerW)
	case hubScreenProfiles:
		body = m.renderProfilesBody(innerW)
	}

	if m.statusMsg != "" {
		col := cfgGreen
		if strings.HasPrefix(m.statusMsg, "erro") {
			col = cfgRedSoft
		} else if m.busy {
			col = cfgGold
		}
		body += "\n\n" + lipgloss.NewStyle().Foreground(col).Background(cfgCard).Bold(true).Render("● "+m.statusMsg)
	}

	card := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(cfgRed).
		BorderBackground(cfgInk).
		Background(cfgCard).
		Foreground(cfgCream).
		Padding(m.cardPadY(), padX).
		Width(cardW).
		Render(body)
	card = theme.Fill(card, 0, cfgCard)

	centered := lipgloss.PlaceHorizontal(outerW, lipgloss.Center, card, lipgloss.WithWhitespaceBackground(cfgInk))
	footer := theme.Bar(outerW, theme.Hint(outerW, m.footerHints()...), "", lipgloss.NewStyle().Background(cfgCard).Foreground(cfgMuted))

	return theme.Frame(m.width, m.height, header, centered, footer, cfgInk)
}

func (m homeModel) renderMenuBody(innerW int) string {
	titleSt := lipgloss.NewStyle().Foreground(cfgGold).Background(cfgCard).Bold(true)
	lblSt := lipgloss.NewStyle().Foreground(cfgMuted).Background(cfgCard)
	valSt := lipgloss.NewStyle().Foreground(cfgCyan).Background(cfgCard).Bold(true)
	sp := lipgloss.NewStyle().Background(cfgCard).Render(" ")

	banner := theme.Banner(theme.BannerInfo{
		Version: version,
		Dev:     m.snap.devSummary,
		QA:      m.snap.qaSummary,
		Dir:     m.snap.dir,
	}, theme.BannerOptions{Width: innerW, ASCII: m.asciiArt, Background: cfgCard})

	var lines []string
	if !m.compact() {
		lines = append(lines, banner, "")
	}
	// Cada linha de estado ocupa uma linha só: em telas estreitas (Termux) o
	// excesso é cortado em vez de quebrar e empurrar o menu para fora.
	oneLine := lipgloss.NewStyle().MaxWidth(innerW)
	saved := ""
	if innerW >= theme.NarrowWidth {
		saved = sp + lblSt.Render("(salvos: "+truncateText(m.snap.profilesLine, max(16, innerW-36))+")")
	}
	lines = append(lines,
		oneLine.Render(lblSt.Render("Perfil ativo:")+sp+valSt.Render(m.snap.profileLabel)+saved),
		oneLine.Render(lblSt.Render("Memória QA:")+sp+lipgloss.NewStyle().Foreground(cfgGreen).Background(cfgCard).Render(truncateText(m.snap.qaSession, max(4, innerW-12)))),
		oneLine.Render(lblSt.Render("Tarefas:")+sp+lipgloss.NewStyle().Foreground(cfgCream).Background(cfgCard).Render(fmt.Sprintf("%d registrada(s)", m.snap.totalTasks))),
		"",
		titleSt.Render("O que deseja fazer?"),
	)

	items := m.menuItems()
	labels := make([]string, len(items))
	for i, it := range items {
		labels[i] = it.label
	}
	lines = append(lines, renderChoiceList(labels, m.cursor, innerW))
	return strings.Join(lines, "\n")
}

func (m homeModel) renderContextBody(innerW int) string {
	tabLabels := []struct {
		scope string
		title string
	}{
		{handoff.ContextProject, "✦ Projeto (context.md)"},
		{handoff.ContextDev, "♥ Dev (dev-context.md)"},
		{handoff.ContextQA, "♠ QA (qa-context.md)"},
	}
	narrow := innerW < 64
	if narrow {
		// O nome do arquivo já aparece na linha "Arquivo:" logo abaixo.
		tabLabels[0].title, tabLabels[1].title, tabLabels[2].title = "✦ Projeto", "♥ Dev", "♠ QA"
	}

	var tabs []string
	for i, t := range tabLabels {
		st := lipgloss.NewStyle().Foreground(cfgMuted).Background(cfgCard).Padding(0, 1)
		if i == m.tab {
			st = lipgloss.NewStyle().Foreground(cfgInk).Background(cfgGold).Bold(true).Padding(0, 1)
		}
		tabs = append(tabs, st.Render(t.title))
	}
	sp := lipgloss.NewStyle().Background(cfgCard).Render("  ")
	tabBar := strings.Join(tabs, sp)

	sc := contextTabScopes[m.tab]
	path := m.snap.contextPaths[sc]
	raw := strings.TrimRight(m.snap.contexts[sc], "\n")
	if strings.TrimSpace(raw) == "" {
		raw = "(vazio)"
	}
	contentLines := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
	maxRows := 12
	if m.height > 26 {
		maxRows = min(20, m.height-16)
	}
	start := min(m.scroll, max(0, len(contentLines)-maxRows))
	end := min(len(contentLines), start+maxRows)

	var bodyLines []string
	for _, ln := range contentLines[start:end] {
		fg := cfgCream
		if strings.HasPrefix(strings.TrimSpace(ln), "#") {
			fg = cfgCyan
		} else if strings.HasPrefix(strings.TrimSpace(ln), "<!--") {
			fg = cfgMuted
		}
		bodyLines = append(bodyLines, lipgloss.NewStyle().Foreground(fg).Background(cfgCard).Width(innerW).Render(truncateText(ln, innerW)))
	}

	pathLine := lipgloss.NewStyle().Foreground(cfgMuted).Background(cfgCard).Render("Arquivo: " + truncateText(path, max(20, innerW-10)))
	actionText := "[a] adicionar regra   [r] refatorar/adicionar com IA   [e] abrir no $EDITOR   [x] resetar sessão QA"
	if narrow {
		actionText = "a regra · r IA · e editor · x zerar QA"
	}
	actions := lipgloss.NewStyle().Foreground(cfgGold).Background(cfgCard).Render(truncateText(actionText, innerW))

	return strings.Join([]string{
		tabBar,
		pathLine,
		lipgloss.NewStyle().Foreground(cfgBorder).Background(cfgCard).Render(strings.Repeat("─", innerW)),
		strings.Join(bodyLines, "\n"),
		lipgloss.NewStyle().Foreground(cfgBorder).Background(cfgCard).Render(strings.Repeat("─", innerW)),
		actions,
	}, "\n")
}

func (m homeModel) renderPromptModal(title, subtitle string, innerW int) string {
	titleSt := lipgloss.NewStyle().Foreground(cfgGold).Background(cfgCard).Bold(true)
	subSt := lipgloss.NewStyle().Foreground(cfgMuted).Background(cfgCard)
	inSt := lipgloss.NewStyle().Foreground(cfgCyan).Background(cfgCard).Bold(true)
	return strings.Join([]string{
		titleSt.Render(title),
		subSt.Render(subtitle),
		"",
		inputBox(m.input, innerW, m.promptRows(), inSt),
	}, "\n")
}

func (m homeModel) renderProfilesBody(innerW int) string {
	titleSt := lipgloss.NewStyle().Foreground(cfgGold).Background(cfgCard).Bold(true)
	subSt := lipgloss.NewStyle().Foreground(cfgMuted).Background(cfgCard)

	var options []string
	for _, p := range m.snap.profiles {
		tag := ""
		if p.active {
			tag = " [ATIVO]"
		}
		options = append(options, fmt.Sprintf("%s%s  —  dev: %s | qa: %s", p.name, tag, p.dev, p.qa))
	}
	options = append(options, "+ Criar novo perfil / editar existente (abre assistente configure)")

	return strings.Join([]string{
		titleSt.Render("Perfis Salvos em .valete/config.json"),
		subSt.Render("Selecione um perfil existente com Enter para ativá-lo sem sobrescrever os demais."),
		"",
		renderScrollableChoiceList(options, m.cursor, innerW, 10),
	}, "\n")
}

// footerHints devolve a dica de teclas de cada tela da mais completa para a
// mais curta; theme.Hint escolhe a que cabe (a curta é para o Termux).
func (m homeModel) footerHints() []string {
	switch m.screen {
	case hubScreenContext:
		return []string{
			"←/→ ou Tab alternar aba (Projeto/Dev/QA) • ↑/↓ rolar • a adicionar • r IA refatorar • e editor • Esc voltar",
			"←/→ aba • ↑/↓ rolar • a adicionar • r IA • e editor • Esc voltar",
			"←→ aba • ↑↓ rolar • a r e • Esc",
		}
	case hubScreenProfiles:
		return []string{
			"↑/↓ navegar • Enter ativar perfil selecionado • n assistente de novo perfil • d remover • Esc voltar",
			"↑/↓ navegar • Enter ativar • n novo perfil • d remover • Esc voltar",
			"↑↓ • Enter ativar • n novo • d • Esc",
		}
	case hubScreenGoalInput, hubScreenContextAdd, hubScreenContextAI:
		return []string{
			"Enter confirmar • ←/→ ↑/↓ Home/End mover • Alt+←/→ palavra • Ctrl+Shift+V colar • Alt+⌫ apagar palavra • Esc cancelar",
			"Enter confirmar • ←/→ Home/End mover • Alt+⌫ apagar palavra • Esc cancelar",
			"Enter confirmar • Esc cancelar",
		}
	default:
		return []string{
			"↑/↓ navegar • Enter selecionar • n nova tarefa • p perfis • c contextos • q sair",
			"↑/↓ navegar • Enter abrir • n nova • p perfis • c contextos • q sair",
			"↑↓ • Enter • n nova • p • c • q sair",
		}
	}
}

func truncateID(s string) string {
	if len(s) <= 12 {
		return s
	}
	return s[:12] + "…"
}

func truncateRunes(s string, limit int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= limit || limit <= 1 {
		return string(r)
	}
	return string(r[:limit-1]) + "…"
}

// compactHeight é a altura abaixo da qual a central esconde a carta do
// valete e o respiro interno do cartão para o menu inteiro caber.
const compactHeight = 26

func (m homeModel) compact() bool {
	return m.height > 0 && m.height < compactHeight
}

func (m homeModel) cardPadY() int {
	if m.compact() {
		return 0
	}
	return 1
}

// promptRows é quantas linhas a caixa de texto ocupa: o que sobra da tela
// (cabeçalho, rodapé, borda e títulos), entre 3 e 20.
func (m homeModel) promptRows() int {
	if m.height <= 0 {
		return 8
	}
	return min(20, max(3, m.height-12))
}

// inputBox desenha um campo de texto com o cursor em vídeo reverso, cada
// linha com a largura toda e o fundo do estilo.
func inputBox(f textedit.Field, width, rows int, st lipgloss.Style) string {
	cur := st.Reverse(true)
	lines := f.Box(width, rows, st.Render, cur.Render)
	for i, l := range lines {
		if pad := width - lipgloss.Width(l); pad > 0 {
			lines[i] = l + st.Render(strings.Repeat(" ", pad))
		}
	}
	return strings.Join(lines, "\n")
}
