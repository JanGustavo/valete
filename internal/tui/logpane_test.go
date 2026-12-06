package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/jangustavo/valete/internal/agent"
	"github.com/jangustavo/valete/internal/orchestrator"
	"github.com/jangustavo/valete/internal/theme"
)

// Um turno real: tentativa, raciocínio (atualizado no lugar), ações, texto
// em pedaços e fim. Cada carta tem o próprio terminal.
func TestMiniTerminalFollowsEachAgent(t *testing.T) {
	m := newTestModel()
	m, _ = update(t, m, tea.WindowSizeMsg{Width: 140, Height: 40})
	dev, qa := m.cards[0], m.cards[1]

	m.apply(orchestrator.Event{Kind: orchestrator.EventAttempt, Attempt: 1})
	m.apply(orchestrator.Event{Kind: orchestrator.EventTurn, Role: "dev"})
	for _, d := range []int{9000, 10350} {
		m.apply(orchestrator.Event{Kind: orchestrator.EventProgress, Role: "dev", Usage: &agent.Usage{Thinking: d, Total: d}})
	}
	m.apply(orchestrator.Event{Kind: orchestrator.EventTool, Role: "dev", Text: "$ go test ./..."})
	m.apply(orchestrator.Event{Kind: orchestrator.EventText, Role: "dev", Text: "Criei 86 nom"})
	m.apply(orchestrator.Event{Kind: orchestrator.EventText, Role: "dev", Text: "es.\nFinalistas: Naipe"})
	m.apply(orchestrator.Event{Kind: orchestrator.EventUsage, Role: "dev", Usage: &agent.Usage{Total: 82907}})

	got := make([]string, len(dev.log))
	for i, l := range dev.log {
		got[i] = l.text
	}
	want := []string{"── tentativa 1 ──", "· pensando · ~19.4k", "$ go test ./...", "Criei 86 nomes.", "Finalistas: Naipe", "✓ turno concluído · 82.9k tokens"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("log do Dev =\n%q\nquer\n%q", got, want)
	}
	if len(qa.log) != 1 || qa.log[0].kind != logMark {
		t.Fatalf("log do QA = %+v, quer só o marco da tentativa", qa.log)
	}

	view := m.View()
	for _, w := range []string{"$ go test ./...", "Finalistas: Naipe", "· pensando · ~19.4k", "✓ turno concluído"} {
		if !strings.Contains(view, w) {
			t.Fatalf("painel sem %q:\n%s", w, view)
		}
	}
}

func TestMiniTerminalShowsTailWrapsAndPads(t *testing.T) {
	c := &card{role: "DEV"}
	for i := 0; i < 50; i++ {
		c.logTool("$ comando " + strings.Repeat("x", i%3))
	}
	c.logText(strings.Repeat("palavra ", 20))
	out := strings.Split(c.renderLog(30, 6, ""), "\n")
	if len(out) != 6 {
		t.Fatalf("%d linhas, quer 6", len(out))
	}
	if !strings.Contains(out[len(out)-1], "palavra") {
		t.Fatalf("última linha do log não aparece:\n%s", strings.Join(out, "\n"))
	}
	empty := (&card{role: "QA"}).renderLog(40, 3, logEmptyHint("QA"))
	if !strings.Contains(empty, "espera o Dev") || strings.Count(empty, "\n") != 2 {
		t.Fatalf("terminal vazio sem dica ou sem altura fixa:\n%s", empty)
	}
	for i := 0; i < maxLogLines+20; i++ {
		c.logTool("x")
	}
	if len(c.log) != maxLogLines {
		t.Fatalf("histórico com %d linhas, quer limite %d", len(c.log), maxLogLines)
	}
}

func TestMiniTerminalToggleAndPainted(t *testing.T) {
	defer theme.ForceTrueColor()()
	m := newTestModel()
	m, _ = update(t, m, tea.WindowSizeMsg{Width: 120, Height: 34})
	m.apply(orchestrator.Event{Kind: orchestrator.EventTool, Role: "dev", Text: "$ ls"})
	if err := theme.CheckPainted(m.View()); err != nil {
		t.Fatalf("terminal com buracos: %v", err)
	}
	if m.logRows() < 3 {
		t.Fatalf("logRows = %d em 120x34, quer espaço para o terminal", m.logRows())
	}
	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'t'}})
	if m.logRows() != 0 || strings.Contains(m.View(), "$ ls") {
		t.Fatal("tecla t deveria esconder os terminais")
	}
	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'t'}})
	if !strings.Contains(m.View(), "$ ls") {
		t.Fatal("tecla t de novo deveria mostrar os terminais")
	}
}

func TestPlainMarkdownForMiniTerminal(t *testing.T) {
	for in, want := range map[string]struct {
		text   string
		strong bool
	}{
		"**Pontos para o humano revisar:**":   {"Pontos para o humano revisar:", true},
		"## Resultado":                        {"Resultado", true},
		"3. **Cerne:** é a melhor `metáfora`": {"3. Cerne: é a melhor metáfora", false},
		"  - item":                            {"  • item", false},
	} {
		got, strong := plainMarkdown(in)
		if got != want.text || strong != want.strong {
			t.Fatalf("plainMarkdown(%q) = %q,%v; quer %q,%v", in, got, strong, want.text, want.strong)
		}
	}
	if g := goalTitle("# ESTRATEGISTA DE NAMING  ## SUA MISSÃO Você é"); g != "ESTRATEGISTA DE NAMING" {
		t.Fatalf("goalTitle achatado = %q", g)
	}
	if g := goalTitle("# TÍTULO\r\rVocê é"); g != "TÍTULO" {
		t.Fatalf("goalTitle com \\r = %q", g)
	}
}

// Colar um prompt enorme no campo "novo prompt" mantém a tela no lugar.
func TestPastedPromptStaysInsideTheBox(t *testing.T) {
	defer theme.ForceTrueColor()()
	m := newTestModel()
	m, _ = update(t, m, tea.WindowSizeMsg{Width: 100, Height: 30})
	m.finished, m.inputActive = true, true
	big := strings.Repeat("Você é um especialista sênior em naming e branding.\r", 80)
	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyRunes, Paste: true, Runes: []rune(big)})
	if strings.Contains(m.inputText.Text, "\r") || strings.Count(m.inputText.Text, "\n") != 80 {
		t.Fatalf("texto colado não normalizado: %d quebras", strings.Count(m.inputText.Text, "\n"))
	}
	view := m.View()
	if strings.Contains(view, "\r") {
		t.Fatal("view com \\r")
	}
	if n := strings.Count(view, "\n") + 1; n != 30 {
		t.Fatalf("view com %d linhas, quer 30", n)
	}
	if err := theme.CheckPainted(view); err != nil {
		t.Fatalf("buracos: %v", err)
	}
	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyBackspace, Alt: true})
	if strings.HasSuffix(m.inputText.Text, "branding.\n") {
		t.Fatal("alt+backspace não apagou")
	}
}

// No campo "novo prompt", setas, Home/End e Delete editam no cursor.
func TestPromptFieldMovesCursor(t *testing.T) {
	m := newTestModel()
	m, _ = update(t, m, tea.WindowSizeMsg{Width: 100, Height: 30})
	m.finished, m.inputActive = true, true
	for _, k := range []tea.KeyMsg{
		{Type: tea.KeyRunes, Runes: []rune("ac")},
		{Type: tea.KeyLeft},
		{Type: tea.KeyRunes, Runes: []rune("b")},
		{Type: tea.KeyHome},
		{Type: tea.KeyRunes, Runes: []rune(">")},
		{Type: tea.KeyEnd},
		{Type: tea.KeyRunes, Runes: []rune("!")},
		{Type: tea.KeyHome},
		{Type: tea.KeyDelete},
	} {
		m, _ = update(t, m, k)
	}
	if m.inputText.Text != "abc!" || m.inputText.Pos() != 0 {
		t.Fatalf("campo = %q cursor %d, quer \"abc!\" no início", m.inputText.Text, m.inputText.Pos())
	}
}

func TestCardInternalScrollAndThinkingAcrossStates(t *testing.T) {
	m := newTestModel()
	m, _ = update(t, m, tea.WindowSizeMsg{Width: 120, Height: 34})
	m.apply(orchestrator.Event{Kind: orchestrator.EventAttempt, Attempt: 1})
	m.apply(orchestrator.Event{Kind: orchestrator.EventTurn, Role: "dev"})

	// Emite pensamento longo no início seguido de várias ações/linhas enquanto RUNNING.
	m.apply(orchestrator.Event{Kind: orchestrator.EventThinking, Role: "dev", Text: "RACIOCINIO_INICIAL_TOPO\nsegunda linha de raciocinio"})
	for i := 0; i < 40; i++ {
		m.apply(orchestrator.Event{Kind: orchestrator.EventTool, Role: "dev", Text: "$ passo " + strings.Repeat("x", i%5)})
	}
	if strings.Contains(m.View(), "RACIOCINIO_INICIAL_TOPO") {
		t.Fatal("com auto-follow no fim, topo do pensamento não deveria estar visível antes de rolar")
	}

	// Rola para o topo do card DEV ainda com estado RUNNING.
	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyHome})
	if !m.cards[0].logScrolled {
		t.Fatal("Home deveria travar scroll no topo do card DEV")
	}
	viewTop := m.View()
	if !strings.Contains(viewTop, "RACIOCINIO_INICIAL_TOPO") || !strings.Contains(viewTop, "↑ 1-") {
		t.Fatalf("após Home em RUNNING deveria mostrar pensamento do topo e indicador ↑:\n%s", viewTop)
	}

	// Chegam novas linhas e o Dev muda para WAITING (turno vai para QA): posição do scroll no DEV continua congelada.
	m.apply(orchestrator.Event{Kind: orchestrator.EventText, Role: "dev", Text: "linha nova no fim"})
	m.apply(orchestrator.Event{Kind: orchestrator.EventTurn, Role: "qa"})
	if !m.cards[0].logScrolled || !strings.Contains(m.View(), "RACIOCINIO_INICIAL_TOPO") {
		t.Fatal("scroll do card DEV em WAITING deveria permanecer congelado no topo")
	}

	// Sobe/desce no card QA também (seleciona carta direita) e volta para DEV + End retoma auto-follow.
	for i := 0; i < 30; i++ {
		m.apply(orchestrator.Event{Kind: orchestrator.EventThinking, Role: "qa", Text: "QA_PENSA_TOPO\n"})
		m.apply(orchestrator.Event{Kind: orchestrator.EventTool, Role: "qa", Text: "$ go test"})
	}
	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyRight})
	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyHome})
	if !m.cards[1].logScrolled || !strings.Contains(m.View(), "QA_PENSA_TOPO") {
		t.Fatal("deveria conseguir rolar o card do QA até o topo")
	}

	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyLeft})
	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyEnd})
	if m.cards[0].logScrolled {
		t.Fatal("End no card DEV deveria retomar auto-follow")
	}
	if !strings.Contains(m.View(), "linha nova no fim") {
		t.Fatal("após End deveria mostrar última linha do DEV")
	}

	// Mesmo após COMPLETED, ↑/Home continua rolando o card.
	m.apply(orchestrator.Event{Kind: orchestrator.EventState, Status: "COMPLETED"})
	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyHome})
	if !strings.Contains(m.View(), "RACIOCINIO_INICIAL_TOPO") {
		t.Fatal("em COMPLETED deveria continuar rolando até o pensamento do topo")
	}
}
