package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/jangustavo/valete/internal/agent"
	"github.com/jangustavo/valete/internal/state"
)

// applyState atualiza o estado da tarefa. RUNNING/WAITING são da tarefa
// inteira ("um agente está trabalhando"), não de cada carta: quem trabalha
// é decidido por EventTurn. Estados finais valem para as duas cartas.
func (m *Model) applyState(s state.Status) {
	m.status = s
	switch s {
	case state.StatusCompleted, state.StatusFailed, state.StatusIdle:
		for _, c := range m.cards {
			c.status = s
			c.live = agent.Usage{}
		}
	}
}

// applyTurn marca a carta do papel como RUNNING e a outra como WAITING.
func (m *Model) applyTurn(role string) {
	active := m.cardFor(role)
	if active == nil {
		return
	}
	for _, c := range m.cards {
		if c == active {
			c.status = state.StatusRunning
			c.live = agent.Usage{}
		} else {
			c.status = state.StatusWaiting
		}
	}
}

// addUsage soma o uso parcial de um passo à prévia do turno.
func addUsage(a, b agent.Usage) agent.Usage {
	a.Input += b.Input
	a.Output += b.Output
	a.Thinking += b.Thinking
	a.CacheRead += b.CacheRead
	a.Total += b.Total
	return a
}

// mergeInfo aplica o Info pós-turno sem apagar o que ele não traz (ex.: o
// esforço configurado, que o agente pode não reportar).
func mergeInfo(cur, next agent.Info) agent.Info {
	if next.Model != "" {
		cur.Model = next.Model
	}
	if next.Effort != "" {
		cur.Effort = next.Effort
	}
	if len(next.Quota) > 0 {
		cur.Quota = append([]agent.QuotaLine(nil), next.Quota...)
	}
	return cur
}

// liveLabel resume o turno em andamento para a linha de estado da carta:
// "pensando · ~19k" enquanto só há raciocínio, "~23k tokens" depois.
func (c *card) liveLabel() string {
	if c.status != state.StatusRunning || (c.live.Total == 0 && c.live.Thinking == 0) {
		return ""
	}
	n := c.live.Total
	if n == 0 {
		n = c.live.Thinking
	}
	if c.live.Output == 0 && c.live.Thinking > 0 {
		return "pensando · ~" + compactCount(n)
	}
	return "~" + compactCount(n) + " tokens"
}

// compactCount escreve contagens grandes de forma curta: 950, 19.3k, 1.2M.
func compactCount(n int) string {
	switch {
	case n < 1000:
		return fmt.Sprintf("%d", n)
	case n < 1_000_000:
		return trimZero(fmt.Sprintf("%.1f", float64(n)/1000)) + "k"
	default:
		return trimZero(fmt.Sprintf("%.1f", float64(n)/1_000_000)) + "M"
	}
}

func trimZero(s string) string {
	if len(s) > 2 && s[len(s)-2:] == ".0" {
		return s[:len(s)-2]
	}
	return s
}

// goalTitle extrai o título de um objetivo para caber na carta: a primeira
// linha com texto, sem marcação Markdown (#, >, -, *, **). Objetivos longos
// em Markdown viravam "# TÍTULO ## SEÇÃO Você…" ao serem achatados.
func goalTitle(goal string) string {
	goal = strings.ReplaceAll(strings.ReplaceAll(goal, "\r\n", "\n"), "\r", "\n")
	for _, line := range strings.Split(goal, "\n") {
		t := strings.TrimSpace(line)
		// Objetivo colado antes sem quebras: "# TÍTULO ## SEÇÃO ..." fica só o título.
		if i := strings.Index(t, " ##"); i > 0 {
			t = t[:i]
		}
		t = strings.TrimLeft(t, "#>*-+ \t")
		t = strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(t, "**", ""), "__", ""))
		if t != "" {
			return t
		}
	}
	return strings.TrimSpace(goal)
}

// activeCard devolve a carta em turno (RUNNING), se houver.
func (m Model) activeCard() *card {
	for _, c := range m.cards {
		if c.status == state.StatusRunning {
			return c
		}
	}
	return nil
}

func (m *Model) nowTime() time.Time {
	if m.clock != nil {
		return m.clock()
	}
	return time.Now()
}

// syncClocks liga o cronômetro da carta que entrou em RUNNING e desliga (somando
// o turno) o da que saiu. Cada agente conta só o próprio tempo de trabalho;
// o total da tarefa fica no cabeçalho.
func (m *Model) syncClocks() {
	now := m.nowTime()
	if !m.finished && now.After(m.now) {
		m.now = now
	}
	for _, c := range m.cards {
		running := c.status == state.StatusRunning
		switch {
		case running && c.runSince.IsZero():
			c.runSince = now
		case !running && !c.runSince.IsZero():
			if d := now.Sub(c.runSince); d > 0 {
				c.worked += d
			}
			c.runSince = time.Time{}
		}
	}
}

// cardElapsed é o tempo de trabalho do agente: turnos encerrados mais o
// turno em andamento até o último tick.
func (m Model) cardElapsed(c *card) time.Duration {
	d := c.worked
	if !c.runSince.IsZero() {
		if cur := m.now.Sub(c.runSince); cur > 0 {
			d += cur
		}
	}
	return d
}
