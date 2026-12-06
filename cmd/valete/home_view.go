package main

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/jangustavo/valete/internal/handoff"
	"github.com/jangustavo/valete/internal/theme"
)

func (m homeModel) View() string {
	outerW := m.width
	if outerW <= 0 {
		outerW = 96
	}
	cardW := min(104, max(48, outerW-6))
	innerW := max(24, cardW-4)

	// O nome e a versão já aparecem na carta do valete; a faixa só situa a tela.
	left := "♦ central do projeto"
	right := "♣"
	gap := max(2, outerW-2-lipgloss.Width(left)-lipgloss.Width(right))
	header := lipgloss.NewStyle().
		Background(cfgCard).
		Foreground(cfgAccent).
		Bold(true).
		Padding(0, 1).
		Width(outerW).
		Render(left + strings.Repeat(" ", gap) + right)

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
		Padding(m.cardPadY(), 2).
		Width(cardW).
		Render(body)

	centered := lipgloss.PlaceHorizontal(outerW, lipgloss.Center, card, lipgloss.WithWhitespaceBackground(cfgInk))
	footer := lipgloss.NewStyle().
		Background(cfgCard).
		Foreground(cfgMuted).
		Padding(0, 1).
		Width(outerW).
		Render(truncateText(m.footerHint(), max(20, outerW-2)))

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
	lines = append(lines,
		lblSt.Render("Perfil ativo:")+sp+valSt.Render(m.snap.profileLabel)+sp+lblSt.Render("(salvos: "+truncateText(m.snap.profilesLine, max(16, innerW-36))+")"),
		lblSt.Render("Memória QA:")+sp+lipgloss.NewStyle().Foreground(cfgGreen).Background(cfgCard).Render(m.snap.qaSession),
		lblSt.Render("Tarefas:")+sp+lipgloss.NewStyle().Foreground(cfgCream).Background(cfgCard).Render(fmt.Sprintf("%d registrada(s)", m.snap.totalTasks)),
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
	actions := lipgloss.NewStyle().Foreground(cfgGold).Background(cfgCard).Render("[a] adicionar regra   [r] refatorar/adicionar com IA   [e] abrir no $EDITOR   [x] resetar sessão QA")

	return strings.Join([]string{
		tabBar,
		pathLine,
		lipgloss.NewStyle().Foreground(cfgBorder).Background(cfgCard).Render(strings.Repeat("─", innerW)),
		strings.Join(bodyLines, "\n"),
		lipgloss.NewStyle().Foreground(cfgBorder).Background(cfgCard).Render(strings.Repeat("─", innerW)),
		truncateText(actions, innerW),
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
		inSt.Render("> " + m.input + "█"),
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

func (m homeModel) footerHint() string {
	switch m.screen {
	case hubScreenContext:
		return "←/→ ou Tab alternar aba (Projeto/Dev/QA) • ↑/↓ rolar • a adicionar • r IA refatorar • e editor • Esc voltar"
	case hubScreenProfiles:
		return "↑/↓ navegar • Enter ativar perfil selecionado • n assistente de novo perfil • d remover • Esc voltar"
	case hubScreenGoalInput, hubScreenContextAdd, hubScreenContextAI:
		return "Enter confirmar • Esc cancelar"
	default:
		return "↑/↓ navegar • Enter selecionar • n nova tarefa • p perfis • c contextos • q sair"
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

func trimLastRuneHub(s string) string {
	r := []rune(s)
	if len(r) == 0 {
		return ""
	}
	return string(r[:len(r)-1])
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
