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
	"github.com/jangustavo/valete/internal/textedit"
	"github.com/jangustavo/valete/internal/theme"
)

const maxChangesRenderLines = 45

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

type bootstrapDoneMsg struct {
	res InitResult
	err error
}

func (m Model) bootstrapCmd() tea.Cmd {
	boot := m.bootstrapper
	ctx := m.runCtx
	if ctx == nil {
		ctx = context.Background()
	}
	return func() tea.Msg {
		res, err := boot.Bootstrap(ctx)
		return bootstrapDoneMsg{res: res, err: err}
	}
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
	m.pageScroll = 0
	m.pendingPerm = nil
	m.permCursor = 0
	m.inputActive = false
	m.inputText = textedit.Field{}
	for _, c := range m.cards {
		c.status = state.StatusIdle
		c.goal = goal
		c.attempts = 0
		c.tokens = agent.Usage{}
		c.notes = nil
		c.log = nil
		c.live = agent.Usage{}
		c.worked, c.runSince = 0, time.Time{}
		c.lastOutput = ""
		c.lastError = ""
		c.logScroll = 0
		c.logScrolled = false
	}
}

func (m Model) renderChangesBox(totalW int) string {
	innerW := max(20, totalW-2)
	title := lipgloss.NewStyle().
		Foreground(colorCyan).
		Background(colorSurface).
		Bold(true).
		Width(innerW).
		Render("✦ RESULTADO E MUDANÇAS")

	var rawLines []string
	if m.changes != "" {
		rawLines = strings.Split(strings.ReplaceAll(m.changes, "\r\n", "\n"), "\n")
	} else if m.reportSummary != "" {
		rawLines = strings.Split(strings.ReplaceAll(m.reportSummary, "\r\n", "\n"), "\n")
	} else {
		rawLines = []string{"Nenhuma alteração detectada no diretório de trabalho."}
	}

	wrapped := m.resultLines(innerW)
	changesStart := len(wrapped)
	for _, line := range rawLines {
		clean := strings.ReplaceAll(line, "\t", "  ")
		for _, part := range wrapPlainText(clean, innerW) {
			wrapped = append(wrapped, styleDiffLine(part, innerW))
			if len(wrapped)-changesStart >= maxChangesRenderLines {
				break
			}
		}
		if len(wrapped)-changesStart >= maxChangesRenderLines {
			break
		}
	}

	var body strings.Builder
	body.WriteString(title)
	body.WriteByte('\n')
	body.WriteString(strings.Join(wrapped, "\n"))

	return theme.Fill(lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(colorBorder).
		BorderBackground(colorInk).
		Background(colorSurface).
		Foreground(colorCream).
		Padding(0, 1).
		Width(totalW).
		Render(body.String()), 0, colorSurface)
}

func styleDiffLine(line string, width int) string {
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
	return lipgloss.NewStyle().
		Foreground(fg).
		Background(colorSurface).
		Bold(bold).
		Width(width).
		Render(line)
}

func (m Model) renderPromptBox(totalW int) string {
	innerW := max(20, totalW-2)
	borderCol := colorBorder
	title := lipgloss.NewStyle().
		Foreground(colorMuted).
		Background(colorSurface).
		Width(innerW).
		Render(truncate("▸ NOVO PROMPT  (pressione [i] para digitar outro objetivo neste projeto)", innerW))
	content := ""
	if m.inputActive {
		borderCol = colorCyan
		title = lipgloss.NewStyle().
			Foreground(colorCyan).
			Background(colorSurface).
			Bold(true).
			Width(innerW).
			Render(truncate("♦ NOVO PROMPT  (Enter enviar • Esc voltar • ←/→ Home/End mover • PgUp/PgDn rolar)", innerW))
		rows := min(10, max(3, m.height/4))
		st := lipgloss.NewStyle().Foreground(colorCream).Background(colorSurface).Bold(true)
		lines := m.inputText.Box(innerW, rows, st.Render, st.Reverse(true).Render)
		for i, l := range lines {
			if pad := innerW - lipgloss.Width(l); pad > 0 {
				lines[i] = l + st.Render(strings.Repeat(" ", pad))
			}
		}
		content = "\n" + strings.Join(lines, "\n")
	}
	return theme.Fill(lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(borderCol).
		BorderBackground(colorInk).
		Background(colorSurface).
		Foreground(colorCream).
		Padding(0, 1).
		Width(totalW).
		Render(title+content), 0, colorSurface)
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
				out = append(out, chunkRunes(w, width)...)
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
				out = append(out, chunkRunes(w, width)...)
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
