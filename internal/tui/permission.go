package tui

import (
	"strings"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/jangustavo/valete/internal/orchestrator"
	"github.com/jangustavo/valete/internal/theme"
)

type permButton struct {
	label    string
	decision orchestrator.PermissionDecision
}

type permButtonRect struct {
	y        int
	x0       int
	x1       int // exclusivo
	decision orchestrator.PermissionDecision
}

type permButtonSpan struct {
	row      int
	x0       int
	x1       int
	decision orchestrator.PermissionDecision
	label    string
	selected bool
}

func permissionButtons(req *orchestrator.PermissionRequest) []permButton {
	if req != nil && len(req.Rules) > 0 {
		return []permButton{
			{label: "1 · Permitir nesta tarefa", decision: orchestrator.PermissionAllowOnce},
			{label: "2 · Permitir sempre", decision: orchestrator.PermissionAllowAlways},
			{label: "3 · Recusar", decision: orchestrator.PermissionDeny},
		}
	}
	return []permButton{
		{label: "1 · Permitir tudo nesta tarefa", decision: orchestrator.PermissionAllowAll},
		{label: "2 · Recusar", decision: orchestrator.PermissionDeny},
	}
}

func (m Model) permissionLayout(innerW int) (descLines []string, buttonRows [][]permButtonSpan) {
	req := m.pendingPerm
	if req == nil {
		return nil, nil
	}

	measure := min(72, max(20, innerW))
	var rawDesc string
	if len(req.Rules) > 0 {
		rawDesc = "Regras sugeridas: " + strings.Join(req.Rules, ", ")
		if req.Summary != "" {
			rawDesc += " — " + normalizeSingleLine(req.Summary)
		}
	} else {
		rawDesc = normalizeSingleLine(req.Summary)
		if rawDesc == "" {
			rawDesc = "O agente solicitou permissão para executar uma ação bloqueada no modo headless."
		}
	}
	descLines = wrapPlainText(rawDesc, measure)
	const maxDescLines = 3
	if len(descLines) > maxDescLines {
		descLines = descLines[:maxDescLines]
		last := []rune(descLines[maxDescLines-1])
		if len(last) > 1 {
			descLines[maxDescLines-1] = string(last[:len(last)-1]) + "…"
		}
	}

	btns := permissionButtons(req)
	cursor := min(max(0, m.permCursor), len(btns)-1)

	var curRow []permButtonSpan
	curX := 0
	rowIdx := 0
	for i, b := range btns {
		marker := "  "
		if i == cursor {
			marker = "▸ "
		}
		text := "[ " + marker + b.label + " ]"
		w := utf8.RuneCountInString(text)
		gap := 0
		if len(curRow) > 0 {
			gap = 2
		}
		if len(curRow) > 0 && curX+gap+w > innerW {
			buttonRows = append(buttonRows, curRow)
			curRow = nil
			curX = 0
			rowIdx++
			gap = 0
		}
		x0 := curX + gap
		x1 := x0 + w
		curRow = append(curRow, permButtonSpan{
			row:      rowIdx,
			x0:       x0,
			x1:       x1,
			decision: b.decision,
			label:    text,
			selected: i == cursor,
		})
		curX = x1
	}
	if len(curRow) > 0 {
		buttonRows = append(buttonRows, curRow)
	}
	return descLines, buttonRows
}

func (m Model) permissionBoxHeight(totalW int) int {
	if m.pendingPerm == nil {
		return 0
	}
	innerW := max(20, totalW-2)
	descLines, buttonRows := m.permissionLayout(innerW)
	// borda sup (1) + título (1) + descLines + linha vazia (1) + buttonRows + borda inf (1)
	return 4 + len(descLines) + len(buttonRows)
}

func (m Model) renderPermissionBox(totalW int) string {
	req := m.pendingPerm
	if req == nil {
		return ""
	}
	innerW := max(20, totalW-2)
	descLines, buttonRows := m.permissionLayout(innerW)

	roleLabel := strings.ToUpper(strings.TrimSpace(req.Role))
	if roleLabel == "" {
		roleLabel = "AGENTE"
	}
	agentLabel := strings.ToUpper(strings.TrimSpace(req.AgentName))
	heading := "! PERMISSÃO SOLICITADA · " + roleLabel
	if agentLabel != "" {
		heading += " (" + agentLabel + ")"
	}

	titleSt := lipgloss.NewStyle().
		Foreground(colorAmber).
		Background(colorSurface).
		Bold(true).
		Width(innerW)
	descSt := lipgloss.NewStyle().
		Foreground(colorCream).
		Background(colorSurface).
		Width(innerW)

	lines := []string{titleSt.Render(truncate(heading, innerW))}
	for _, dl := range descLines {
		lines = append(lines, descSt.Render(dl))
	}
	lines = append(lines, surfPad(innerW))

	activeBtnSt := lipgloss.NewStyle().
		Foreground(colorInk).
		Background(colorAmber).
		Bold(true)
	idleBtnSt := lipgloss.NewStyle().
		Foreground(colorCream).
		Background(theme.CodeSurface)

	for _, row := range buttonRows {
		var rowBuf strings.Builder
		used := 0
		for i, sp := range row {
			if i > 0 {
				gap := sp.x0 - row[i-1].x1
				rowBuf.WriteString(surfPad(gap))
				used += gap
			}
			st := idleBtnSt
			if sp.selected {
				st = activeBtnSt
			}
			rowBuf.WriteString(st.Render(sp.label))
			used += sp.x1 - sp.x0
		}
		if rem := innerW - used; rem > 0 {
			rowBuf.WriteString(surfPad(rem))
		}
		lines = append(lines, rowBuf.String())
	}

	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(colorAmber).
		BorderBackground(colorInk).
		Background(colorSurface).
		Foreground(colorCream).
		Padding(0, 1).
		Width(totalW).
		Render(strings.Join(lines, "\n"))
	return theme.Fill(box, 0, colorSurface)
}

func (m Model) permissionButtonRects() []permButtonRect {
	if m.pendingPerm == nil {
		return nil
	}
	outerW, totalW, cardW, stacked := m.layoutWidths()
	innerW := max(20, totalW-2)
	descLines, buttonRows := m.permissionLayout(innerW)

	contentW := (cardW+2)*2 + 2
	if stacked {
		contentW = cardW + 2
	}
	leftMargin := max(0, (outerW-contentW)/2)

	// Y: header (1) + respiro do Frame (1) + borda superior (1) + título (1) + desc + linha vazia (1)
	// descontando o eventual pageScroll.
	baseY := 2 - m.pageScroll + 2 + len(descLines) + 1
	// X: leftMargin + borda esquerda (1) + padding esquerdo (1)
	baseX := leftMargin + 2

	var rects []permButtonRect
	for _, row := range buttonRows {
		for _, sp := range row {
			rects = append(rects, permButtonRect{
				y:        baseY + sp.row,
				x0:       baseX + sp.x0,
				x1:       baseX + sp.x1,
				decision: sp.decision,
			})
		}
	}
	return rects
}

func (m *Model) handlePermissionKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	btns := permissionButtons(m.pendingPerm)
	switch msg.String() {
	case "ctrl+c", "q":
		m.sendPermissionDecision(orchestrator.PermissionDeny)
		m.pendingPerm = nil
		return *m, tea.Sequence(tea.DisableMouse, tea.Quit)
	case "esc", "n":
		return *m, m.resolvePermission(orchestrator.PermissionDeny)
	case "left", "h", "shift+tab":
		if len(btns) > 0 {
			m.permCursor = (m.permCursor + len(btns) - 1) % len(btns)
		}
	case "right", "l", "tab":
		if len(btns) > 0 {
			m.permCursor = (m.permCursor + 1) % len(btns)
		}
	case "enter", " ":
		if len(btns) > 0 {
			idx := min(max(0, m.permCursor), len(btns)-1)
			return *m, m.resolvePermission(btns[idx].decision)
		}
	case "1", "p", "y":
		if len(btns) > 0 {
			return *m, m.resolvePermission(btns[0].decision)
		}
	case "2", "s":
		if len(btns) >= 2 {
			if msg.String() == "s" && btns[1].decision == orchestrator.PermissionDeny {
				return *m, nil
			}
			return *m, m.resolvePermission(btns[1].decision)
		}
	case "3":
		if len(btns) >= 3 {
			return *m, m.resolvePermission(btns[2].decision)
		}
	case "up", "k", "[":
		m.scrollSelectedCard(-1)
	case "down", "j", "]":
		m.scrollSelectedCard(1)
	case "pgup":
		m.scrollSelectedCard(-max(1, m.logRows()-1))
	case "pgdown":
		m.scrollSelectedCard(max(1, m.logRows()-1))
	case "home":
		m.scrollSelectedCardTop()
	case "end":
		m.scrollSelectedCardBottom()
	}
	return *m, nil
}

func (m *Model) handlePermissionMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	switch msg.Button {
	case tea.MouseButtonWheelUp:
		m.scrollSelectedCard(-3)
		return *m, nil
	case tea.MouseButtonWheelDown:
		m.scrollSelectedCard(3)
		return *m, nil
	case tea.MouseButtonLeft:
		if msg.Action != tea.MouseActionPress {
			return *m, nil
		}
		for _, r := range m.permissionButtonRects() {
			if msg.Y == r.y && msg.X >= r.x0 && msg.X < r.x1 {
				return *m, m.resolvePermission(r.decision)
			}
		}
	}
	return *m, nil
}

func (m *Model) sendPermissionDecision(decision orchestrator.PermissionDecision) {
	if m.pendingPerm == nil || m.pendingPerm.Respond == nil {
		return
	}
	select {
	case m.pendingPerm.Respond <- decision:
	default:
	}
}

func (m *Model) resolvePermission(decision orchestrator.PermissionDecision) tea.Cmd {
	req := m.pendingPerm
	if req == nil {
		return nil
	}
	m.sendPermissionDecision(decision)

	if c := m.cardFor(req.Role); c != nil {
		switch decision {
		case orchestrator.PermissionAllowOnce:
			c.logMark("✓ permissão concedida nesta tarefa (" + strings.Join(req.Rules, ", ") + ")")
		case orchestrator.PermissionAllowAlways:
			c.logMark("✓ permissão salva para sempre (" + strings.Join(req.Rules, ", ") + ")")
		case orchestrator.PermissionAllowAll:
			c.logMark("✓ acesso amplo concedido nesta tarefa")
		default:
			c.logMark("✗ permissão recusada pelo usuário")
		}
	}
	switch decision {
	case orchestrator.PermissionAllowOnce:
		m.toast = "permissão concedida nesta tarefa"
	case orchestrator.PermissionAllowAlways:
		m.toast = "permissão concedida e salva em .valete/config.json"
	case orchestrator.PermissionAllowAll:
		m.toast = "permissão ampla concedida nesta tarefa"
	default:
		m.toast = "permissão recusada"
	}
	m.toastTTL = toastTicks
	m.pendingPerm = nil
	m.permCursor = 0
	return tea.DisableMouse
}
