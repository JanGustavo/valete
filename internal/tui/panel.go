package tui

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/jangustavo/valete/internal/agent"
	"github.com/jangustavo/valete/internal/orchestrator"
	"github.com/jangustavo/valete/internal/state"
)

type changesLoadedMsg struct {
	text string
	err  error
}

type reportLoadedMsg struct {
	text string
	err  error
}

type taskStartedMsg struct {
	goal   string
	events <-chan orchestrator.Event
	err    error
}

func (m Model) loadChangesCmd() tea.Cmd {
	reader := m.changesReader
	if reader == nil {
		return nil
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		txt, err := reader.ReadChanges(ctx)
		return changesLoadedMsg{text: strings.TrimSpace(txt), err: err}
	}
}

func (m Model) loadReportCmd() tea.Cmd {
	reader := m.reportReader
	taskID := m.taskID
	if reader == nil || taskID == "" {
		return nil
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		txt, err := reader.ReadRawReport(ctx, taskID)
		return reportLoadedMsg{text: strings.TrimSpace(txt), err: err}
	}
}

func (m Model) startTaskCmd(goal string) tea.Cmd {
	starter := m.starter
	ctx := m.runCtx
	if ctx == nil {
		ctx = context.Background()
	}
	return func() tea.Msg {
		if starter == nil {
			return taskStartedMsg{goal: goal, err: fmt.Errorf("início de nova tarefa indisponível")}
		}
		events, err := starter.Start(ctx, goal)
		return taskStartedMsg{goal: goal, events: events, err: err}
	}
}

func (m *Model) resetForNewGoal(goal string, events <-chan orchestrator.Event) {
	now := time.Now()
	m.events = events
	m.status = state.StatusRunning
	m.taskID = ""
	m.attempt = 0
	m.started = now
	m.now = now
	m.lastError = ""
	m.finished = false
	m.changes = ""
	m.reportSummary = ""
	m.changesScroll = 0
	m.inputActive = false
	m.inputText = ""
	for _, c := range m.cards {
		c.status = state.StatusIdle
		c.goal = goal
		c.attempts = 0
		c.tokens = agent.Usage{}
		c.notes = nil
		c.lastOutput = ""
		c.lastError = ""
	}
}

func (m Model) renderChangesBox(totalW int) string {
	innerW := max(20, totalW-4)
	title := lipgloss.NewStyle().
		Foreground(colorCyan).
		Background(colorSurface).
		Bold(true).
		Render("✦ MUDANÇAS E RESULTADO")

	var rawLines []string
	if m.changes != "" {
		rawLines = append(rawLines, strings.Split(strings.ReplaceAll(m.changes, "\r\n", "\n"), "\n")...)
	} else if m.reportSummary != "" {
		rawLines = append(rawLines, strings.Split(strings.ReplaceAll(m.reportSummary, "\r\n", "\n"), "\n")...)
	} else {
		rawLines = append(rawLines, "Nenhuma alteração detectada no diretório de trabalho.")
	}

	wrapped := make([]string, 0, len(rawLines))
	for _, line := range rawLines {
		clean := strings.ReplaceAll(line, "\t", "  ")
		for _, part := range wrapPlainText(clean, innerW) {
			wrapped = append(wrapped, styleDiffLine(part))
		}
	}

	maxRows := m.changesMaxRows()
	start := min(m.changesScroll, max(0, len(wrapped)-maxRows))
	end := min(len(wrapped), start+maxRows)
	visible := wrapped[start:end]

	var body strings.Builder
	body.WriteString(title)
	if len(wrapped) > maxRows {
		scrollInfo := labelStyle.Render(fmt.Sprintf("  (%d-%d de %d • ↑/↓)", start+1, end, len(wrapped)))
		body.WriteString(scrollInfo)
	}
	body.WriteString("\n")
	body.WriteString(strings.Join(visible, "\n"))

	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(colorBorder).
		BorderBackground(colorInk).
		Background(colorSurface).
		Foreground(colorCream).
		Padding(0, 1).
		Width(totalW).
		Render(body.String())
}

func (m Model) changesMaxRows() int {
	if m.height <= 0 {
		return 8
	}
	avail := m.height - 18
	if avail < 5 {
		return 5
	}
	if avail > 14 {
		return 14
	}
	return avail
}

func (m Model) maxChangesScroll(totalW int) int {
	text := m.changes
	if text == "" {
		text = m.reportSummary
	}
	if text == "" {
		return 0
	}
	innerW := max(20, totalW-4)
	count := 0
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		count += len(wrapPlainText(strings.ReplaceAll(line, "\t", "  "), innerW))
	}
	return max(0, count-m.changesMaxRows())
}

func styleDiffLine(line string) string {
	fg := colorCream
	bold := false
	switch {
	case strings.HasPrefix(line, "+++") || strings.HasPrefix(line, "---") || strings.HasPrefix(line, "@@"):
		fg = colorCyan
	case strings.HasPrefix(line, "+") || strings.HasPrefix(line, "A ") || strings.HasPrefix(line, "?? "):
		fg = colorGreen
	case strings.HasPrefix(line, "-") || strings.HasPrefix(line, "D "):
		fg = colorRedBright
	case strings.HasPrefix(line, " M ") || strings.HasPrefix(line, "M "):
		fg = colorAmber
	case strings.HasPrefix(line, "== "):
		fg = colorAmber
		bold = true
	}
	return lipgloss.NewStyle().Foreground(fg).Background(colorSurface).Bold(bold).Render(line)
}

func (m Model) renderPromptBox(totalW int) string {
	innerW := max(20, totalW-4)
	borderCol := colorBorder
	title := lipgloss.NewStyle().Foreground(colorMuted).Background(colorSurface).Render("▸ NOVO PROMPT  (pressione [i] para digitar outro objetivo neste projeto)")
	content := ""
	if m.inputActive {
		borderCol = colorCyan
		title = lipgloss.NewStyle().Foreground(colorCyan).Background(colorSurface).Bold(true).Render("♦ NOVO PROMPT  (Enter enviar • Esc voltar)")
		display := trimLeftRunes(m.inputText, max(10, innerW-4))
		content = "\n" + lipgloss.NewStyle().Foreground(colorCream).Background(colorSurface).Bold(true).Render("> "+display+"█")
	}
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(borderCol).
		BorderBackground(colorInk).
		Background(colorSurface).
		Foreground(colorCream).
		Padding(0, 1).
		Width(totalW).
		Render(title + content)
}

func wrapPlainText(s string, width int) []string {
	if width <= 4 {
		return []string{truncate(s, width)}
	}
	if s == "" {
		return []string{""}
	}
	var out []string
	words := strings.Split(s, " ")
	var cur strings.Builder
	curW := 0
	for _, w := range words {
		wLen := utf8.RuneCountInString(w)
		if curW == 0 {
			if wLen <= width {
				cur.WriteString(w)
				curW = wLen
			} else {
				for _, chunk := range chunkRunes(w, width) {
					out = append(out, chunk)
				}
			}
			continue
		}
		if curW+1+wLen <= width {
			cur.WriteByte(' ')
			cur.WriteString(w)
			curW += 1 + wLen
		} else {
			out = append(out, cur.String())
			cur.Reset()
			curW = 0
			if wLen <= width {
				cur.WriteString(w)
				curW = wLen
			} else {
				for _, chunk := range chunkRunes(w, width) {
					out = append(out, chunk)
				}
			}
		}
	}
	if curW > 0 {
		out = append(out, cur.String())
	}
	if len(out) == 0 {
		return []string{""}
	}
	return out
}

func chunkRunes(s string, width int) []string {
	r := []rune(s)
	var out []string
	for len(r) > width {
		out = append(out, string(r[:width]))
		r = r[width:]
	}
	if len(r) > 0 {
		out = append(out, string(r))
	}
	return out
}

func trimLeftRunes(s string, limit int) string {
	r := []rune(s)
	if len(r) <= limit || limit <= 1 {
		return s
	}
	return "…" + string(r[len(r)-(limit-1):])
}

func trimLastRune(s string) string {
	r := []rune(s)
	if len(r) == 0 {
		return ""
	}
	return string(r[:len(r)-1])
}
