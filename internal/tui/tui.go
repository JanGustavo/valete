// Package tui apresenta o painel do Valete com tema de baralho. Ela apenas
// exibe os eventos emitidos pelo orquestrador: nenhuma lógica de negócio
// mora aqui.
package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/jangustavo/valete/internal/agent"
	"github.com/jangustavo/valete/internal/orchestrator"
	"github.com/jangustavo/valete/internal/state"
)

const (
	roleDev      = "dev"
	roleQA       = "qa"
	maxNotes     = 3
	tickInterval = time.Second
)

// Config alimenta o painel.
type Config struct {
	DevName string
	QAName  string
	DevInfo agent.Info
	QAInfo  agent.Info
	Goal    string
	Events  <-chan orchestrator.Event
}

// card é uma "carta" de agente no painel.
type card struct {
	name      string
	suit      string
	info      agent.Info
	status    state.Status
	goal      string
	attempts  int
	tokens    agent.Usage
	notes     []string
	lastError string
	expanded  bool
}

// Model é o modelo Bubble Tea do painel.
type Model struct {
	cards     []*card
	cursor    int
	status    state.Status
	started   time.Time
	now       time.Time
	events    <-chan orchestrator.Event
	lastError string
}

// NewModel cria o painel com uma carta para o Dev e outra para o QA.
func NewModel(cfg Config) Model {
	now := time.Now()
	return Model{
		cards: []*card{
			{
				name:   cfg.DevName,
				suit:   "♥",
				info:   cfg.DevInfo,
				status: state.StatusIdle,
				goal:   cfg.Goal,
			},
			{
				name:   cfg.QAName,
				suit:   "♠",
				info:   cfg.QAInfo,
				status: state.StatusIdle,
				goal:   cfg.Goal,
			},
		},
		status:  state.StatusIdle,
		started: now,
		now:     now,
		events:  cfg.Events,
	}
}

// FinalStatus devolve o último estado conhecido da tarefa.
func (m Model) FinalStatus() state.Status { return m.status }

// Init inicia a escuta de eventos e o relógio do painel.
func (m Model) Init() tea.Cmd {
	return tea.Batch(waitForEvent(m.events), tick())
}

// Update trata teclas e eventos do orquestrador.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "q", "esc":
			return m, tea.Quit
		case "left", "h", "shift+tab":
			m.cursor = (m.cursor + len(m.cards) - 1) % len(m.cards)
		case "right", "l", "tab":
			m.cursor = (m.cursor + 1) % len(m.cards)
		case "enter":
			m.cards[m.cursor].expanded = !m.cards[m.cursor].expanded
		}
		return m, nil
	case eventMsg:
		m.apply(msg.ev)
		return m, waitForEvent(m.events)
	case eventsClosedMsg:
		return m, tea.Quit
	case tickMsg:
		m.now = time.Time(msg)
		return m, tick()
	}
	return m, nil
}

// Run executa o painel até o canal fechar ou o usuário sair.
func Run(ctx context.Context, cfg Config) error {
	program := tea.NewProgram(NewModel(cfg), tea.WithContext(ctx))
	final, err := program.Run()
	if err != nil {
		return fmt.Errorf("tui: executar painel: %w", err)
	}
	if model, ok := final.(Model); ok {
		return model.failureError()
	}
	return nil
}

// failureError devolve a causa completa quando a tarefa terminou em FAILED.
// O cmd imprime esse erro no stderr depois que a TUI sai.
func (m Model) failureError() error {
	if m.status != state.StatusFailed {
		return nil
	}
	if m.lastError != "" {
		return fmt.Errorf("tui: tarefa terminou em %s: %s", state.StatusFailed, m.lastError)
	}
	return fmt.Errorf("tui: tarefa terminou em %s", state.StatusFailed)
}

type eventMsg struct{ ev orchestrator.Event }

type eventsClosedMsg struct{}

type tickMsg time.Time

func waitForEvent(events <-chan orchestrator.Event) tea.Cmd {
	return func() tea.Msg {
		ev, ok := <-events
		if !ok {
			return eventsClosedMsg{}
		}
		return eventMsg{ev: ev}
	}
}

func tick() tea.Cmd {
	return tea.Tick(tickInterval, func(at time.Time) tea.Msg {
		return tickMsg(at)
	})
}

func (m *Model) apply(ev orchestrator.Event) {
	switch ev.Kind {
	case orchestrator.EventState:
		m.status = ev.Status
		for _, c := range m.cards {
			c.status = ev.Status
		}
	case orchestrator.EventAttempt:
		for _, c := range m.cards {
			c.attempts = ev.Attempt
			c.note(fmt.Sprintf("tentativa %d", ev.Attempt))
		}
	case orchestrator.EventText:
		if c := m.cardFor(ev.Role); c != nil {
			c.status = state.StatusRunning
			c.note(ev.Text)
		}
	case orchestrator.EventUsage:
		if c := m.cardFor(ev.Role); c != nil && ev.Usage != nil {
			c.tokens = *ev.Usage
		}
	case orchestrator.EventError:
		if ev.Err != nil {
			m.applyError(ev)
		}
	}
}

// applyError guarda a última falha na carta do papel que falhou. Erros sem
// papel (timeout da tarefa, por exemplo) atualizam as cartas já marcadas; se
// nenhuma estiver marcada, atingem as duas.
func (m *Model) applyError(ev orchestrator.Event) {
	msg := ev.Err.Error()
	m.lastError = msg

	if c := m.cardFor(ev.Role); c != nil {
		c.fail(msg)
		return
	}

	targets := make([]*card, 0, len(m.cards))
	for _, c := range m.cards {
		if c.lastError != "" {
			targets = append(targets, c)
		}
	}
	if len(targets) == 0 {
		targets = m.cards
	}
	for _, c := range targets {
		c.fail(msg)
	}
}

func (m *Model) cardFor(role string) *card {
	switch role {
	case roleDev:
		return m.cards[0]
	case roleQA:
		return m.cards[1]
	default:
		return nil
	}
}

func (c *card) fail(msg string) {
	c.status = state.StatusFailed
	c.lastError = msg
	c.note("erro: " + msg)
}

func (c *card) note(text string) {
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	c.notes = append(c.notes, text)
	if len(c.notes) > maxNotes {
		c.notes = c.notes[len(c.notes)-maxNotes:]
	}
}
