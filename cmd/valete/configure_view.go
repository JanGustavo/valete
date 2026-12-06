package main

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/jangustavo/valete/internal/agent/agy"
	"github.com/jangustavo/valete/internal/textedit"
	"github.com/jangustavo/valete/internal/theme"
)

var (
	// Paleta suave compartilhada (internal/theme). cfgRed é a borda de foco;
	// o vermelho puro da marca não é usado como fundo de faixa.
	cfgRed     = theme.FocusBorder
	cfgRedSoft = theme.Danger
	cfgAccent  = theme.Accent
	cfgCream   = theme.Text
	cfgInk     = theme.Ink
	cfgCard    = theme.Surface
	cfgBorder  = theme.Hairline
	cfgMuted   = theme.Muted
	cfgCyan    = theme.Info
	cfgGold    = theme.Warning
	cfgGreen   = theme.Success
)

func (m configureModel) View() string {
	outerW := m.width
	if outerW <= 0 {
		outerW = 92
	}
	cardW, padX, innerW := theme.CardLayout(outerW, 100)

	left := "♦ VALETE — CONFIGURAÇÃO DE PERFIL ♣"
	if outerW < theme.NarrowWidth {
		left = "♦ configurar perfil"
	}
	header := theme.Bar(outerW, left, m.stepProgressLabel(), lipgloss.NewStyle().Background(cfgCard).Foreground(cfgAccent).Bold(true))

	body := m.renderStepBody(innerW)
	if m.errMsg != "" {
		body += "\n\n" + lipgloss.NewStyle().Foreground(cfgRedSoft).Background(cfgCard).Bold(true).Render("✕ "+m.errMsg)
	}

	card := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(cfgRed).
		BorderBackground(cfgInk).
		Background(cfgCard).
		Foreground(cfgCream).
		Padding(1, padX).
		Width(cardW).
		Render(body)
	card = theme.Fill(card, 0, cfgCard)

	centered := lipgloss.PlaceHorizontal(outerW, lipgloss.Center, card, lipgloss.WithWhitespaceBackground(cfgInk))
	footer := theme.Bar(outerW, theme.Hint(outerW,
		"↑/↓ selecionar • Enter confirmar • Ctrl+B voltar • Esc cancelar",
		"↑↓ • Enter • Ctrl+B voltar • Esc"), "", lipgloss.NewStyle().Background(cfgCard).Foreground(cfgMuted))

	return theme.Frame(m.width, m.height, header, centered, footer, cfgInk)
}

func (m configureModel) renderStepBody(innerW int) string {
	titleSt := lipgloss.NewStyle().Foreground(cfgGold).Background(cfgCard).Bold(true)
	hintSt := lipgloss.NewStyle().Foreground(cfgMuted).Background(cfgCard)
	valSt := lipgloss.NewStyle().Foreground(cfgCyan).Background(cfgCard).Bold(true)

	switch m.step {
	case stepProfileAction:
		var savedLines []string
		for _, name := range m.existing.PresetNames() {
			p := m.existing.Presets[name]
			mark := "  "
			if m.existing.DefaultPreset == name {
				mark = "* "
			}
			savedLines = append(savedLines, hintSt.Render(fmt.Sprintf("%s%s  (dev: %s | qa: %s)", mark, name, formatRoleSummary(p.Dev), formatRoleSummary(p.QA))))
		}
		opts := []string{
			"+ Criar novo perfil (mantém todos os perfis existentes salvos)",
			"★ Alternar perfil ativo (escolher qual perfil existente manter ativo)",
			"✎ Editar um perfil existente",
		}
		return strings.Join(append([]string{
			titleSt.Render("Perfis já salvos neste projeto"),
			strings.Join(savedLines, "\n"),
			"",
			titleSt.Render("O que deseja fazer?"),
		}, renderChoiceList(opts, m.cursor, innerW)), "\n")
	case stepSelectExisting:
		names := m.existing.PresetNames()
		labels := make([]string, len(names))
		for i, name := range names {
			p := m.existing.Presets[name]
			activeTag := ""
			if m.existing.DefaultPreset == name {
				activeTag = " [ativo]"
			}
			labels[i] = fmt.Sprintf("%s%s — dev: %s | qa: %s", name, activeTag, formatRoleSummary(p.Dev), formatRoleSummary(p.QA))
		}
		heading := "Escolha qual perfil ativar como padrão"
		if m.actionMode == modeEdit {
			heading = "Escolha qual perfil existente deseja editar"
		}
		return titleSt.Render(heading) + "\n\n" + renderScrollableChoiceList(labels, m.cursor, innerW, 8)
	case stepProfileName:
		return strings.Join([]string{
			titleSt.Render("Nome do novo perfil"),
			hintSt.Render("Perfis existentes são preservados. Use nomes como 'economico', 'desempenho' ou 'rapido'."),
			"",
			inputBox(textedit.Field{Text: m.textInput, After: m.textAfter}, innerW, 2, valSt),
		}, "\n")
	case stepDevAgent:
		return titleSt.Render("Agente para DEV (♥)") + "\n\n" +
			renderChoiceList(agentChoiceLabels, m.cursor, innerW)
	case stepQAAgent:
		return titleSt.Render("Agente para QA (♠)") + "\n\n" +
			renderChoiceList(agentChoiceLabels, m.cursor, innerW)
	case stepDevModel, stepQAModel:
		isQA := m.step == stepQAModel
		role := "DEV (♥)"
		if isQA {
			role = "QA (♠)"
		}
		if m.loadingCatalog {
			return strings.Join([]string{
				titleSt.Render("Modelo para " + role),
				hintSt.Render("Carregando catálogo de modelos..."),
			}, "\n")
		}
		isOC := m.modelAgent(isQA) == "opencode"
		if !m.hasModelCatalog(isQA) {
			hint := "Catálogo de modelos indisponível; digite o ID manualmente (ex.: gemini-4-hydrogen-low)."
			if isOC {
				hint = "Catálogo do OpenCode indisponível; deixe vazio para o padrão do opencode.json ou digite provider/model."
			}
			return strings.Join([]string{
				titleSt.Render("Modelo para " + role),
				hintSt.Render(hint),
				"",
				inputBox(textedit.Field{Text: m.textInput, After: m.textAfter}, innerW, 2, valSt),
			}, "\n")
		}
		items := m.modelOptions(isQA)
		labels := make([]string, len(items))
		for i, it := range items {
			labels[i] = it.label
		}
		filterHint := "Digite para filtrar (ex.: low, high, opus, neon): "
		if isOC {
			filterHint = "Digite para filtrar (ex.: deepseek, free, gpt, ollama): "
		}
		return strings.Join([]string{
			titleSt.Render("Modelo para " + role),
			hintSt.Render(filterHint) + valSt.Render(m.filter),
			"",
			renderScrollableChoiceList(labels, m.cursor, innerW, 10),
		}, "\n")
	case stepDevEffort, stepQAEffort:
		role := "DEV (♥)"
		if m.step == stepQAEffort {
			role = "QA (♠)"
		}
		opts := []string{
			"(padrão embutido no modelo)",
			"low", "medium", "high", "xhigh", "max",
		}
		return titleSt.Render("Esforço para "+role) + "\n\n" + renderChoiceList(opts, m.cursor, innerW)
	case stepActivate:
		keepMsg := "Não — apenas salvar na lista para alternar depois com `valete profile use`"
		if m.existing.DefaultPreset != "" && m.existing.DefaultPreset != m.profileName {
			keepMsg = fmt.Sprintf("Manter %q como ativo (apenas salvar %q na lista de perfis)", m.existing.DefaultPreset, m.profileName)
		}
		opts := []string{
			fmt.Sprintf("Ativar %q como perfil padrão agora (demais perfis continuam salvos)", m.profileName),
			keepMsg,
		}
		return titleSt.Render("Qual perfil deixar ativo?") + "\n\n" + renderChoiceList(opts, m.cursor, innerW)
	case stepConfirm:
		profileLabel := m.profileName
		if profileLabel == "" {
			profileLabel = "(raiz dev/qa)"
		}
		activeStr := "não"
		if m.activate && m.profileName != "" {
			activeStr = "sim (default_preset)"
		}
		greenSt := lipgloss.NewStyle().Foreground(cfgGreen).Background(cfgCard).Bold(true)
		return strings.Join([]string{
			titleSt.Render("Confirmar configuração"),
			hintSt.Render("Arquivo: ") + valSt.Render(m.targetPath),
			"",
			fmt.Sprintf("%s %s", hintSt.Render("Perfil:"), valSt.Render(profileLabel)),
			fmt.Sprintf("%s %s / %s / %s", hintSt.Render("Dev (♥):"), valSt.Render(m.devAgent), valSt.Render(emptyDash(m.devModel)), valSt.Render(formatConfigureEffort(m.devModel, m.devEffort))),
			fmt.Sprintf("%s %s / %s / %s", hintSt.Render("QA  (♠):"), valSt.Render(m.qaAgent), valSt.Render(emptyDash(m.qaModel)), valSt.Render(formatConfigureEffort(m.qaModel, m.qaEffort))),
			fmt.Sprintf("%s %s", hintSt.Render("Ativar:"), valSt.Render(activeStr)),
			"",
			greenSt.Render("Pressione Enter para salvar"),
		}, "\n")
	}
	return ""
}

func (m configureModel) stepProgressLabel() string {
	switch m.step {
	case stepProfileAction:
		return "perfis"
	case stepSelectExisting:
		return "selecionar"
	case stepConfirm:
		return "confirmar"
	default:
		return fmt.Sprintf("etapa %d", int(m.step)-int(stepProfileName)+1)
	}
}

func renderChoiceList(options []string, cursor, innerW int) string {
	return renderScrollableChoiceList(options, cursor, innerW, len(options))
}

func renderScrollableChoiceList(options []string, cursor, innerW, maxVisible int) string {
	if len(options) == 0 {
		return lipgloss.NewStyle().Foreground(cfgMuted).Background(cfgCard).Render("  (nenhuma opção)")
	}
	start := 0
	if len(options) > maxVisible {
		if cursor >= maxVisible {
			start = cursor - maxVisible + 1
		}
	}
	end := min(len(options), start+maxVisible)

	var lines []string
	for i := start; i < end; i++ {
		prefix := "  "
		st := lipgloss.NewStyle().Foreground(cfgCream).Background(cfgCard)
		if i == cursor {
			prefix = "▸ "
			st = lipgloss.NewStyle().Foreground(cfgGold).Background(cfgCard).Bold(true)
		}
		lines = append(lines, st.Render(truncateText(prefix+options[i], innerW)))
	}
	return strings.Join(lines, "\n")
}

// agentChoiceLabels segue a ordem de agentChoices em configure_tui.go.
var agentChoiceLabels = []string{
	"agy — Antigravity CLI (modelos reais)",
	"fake — Simulado local (sem cota)",
	"claude — Claude Code CLI (modelo padrão; ajuste com --dev-model/--qa-model)",
	"opencode — OpenCode CLI v1/v2 (modelos via opencode models)",
}

func formatConfigureEffort(model, effort string) string {
	if strings.TrimSpace(effort) != "" {
		return effort
	}
	if inferred := agy.ModelEffort(model); inferred != "" {
		return inferred + " (modelo)"
	}
	return "—"
}

func emptyDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "—"
	}
	return s
}

func truncateText(s string, limit int) string {
	r := []rune(s)
	if len(r) <= limit || limit <= 1 {
		return s
	}
	return string(r[:limit-1]) + "…"
}
