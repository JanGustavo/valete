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
	"github.com/jangustavo/valete/internal/clipboard"
	"github.com/jangustavo/valete/internal/orchestrator"
	"github.com/jangustavo/valete/internal/state"
)

const (
	roleDev      = "dev"
	roleQA       = "qa"
	maxNotes     = 3
	tickInterval = time.Second
	toastTicks   = 4
)

// Copier copia textos para a área de transferência.
type Copier interface {
	Copy(ctx context.Context, text string) (string, error)
}

// ReportReader lê o conteúdo bruto de report.md de uma tarefa.
type ReportReader interface {
	ReadRawReport(ctx context.Context, taskID string) (string, error)
}

// Config alimenta o painel.
type Config struct {
	DevName      string
	QAName       string
	DevInfo      agent.Info
	QAInfo       agent.Info
	Goal         string
	TaskID       string
	Events       <-chan orchestrator.Event
	Clipboard    Copier
	ReportReader ReportReader
}

// card é uma "carta" de agente no painel.
type card struct {
	name       string
	suit       string
	info       agent.Info
	status     state.Status
	goal       string
	attempts   int
	tokens     agent.Usage
	notes      []string
	lastOutput string
	lastError  string
	expanded   bool
}

// Model é o modelo Bubble Tea do painel.
type Model struct {
	cards        []*card
	cursor       int
	status       state.Status
	taskID       string
	started      time.Time
	now          time.Time
	events       <-chan orchestrator.Event
	lastError    string
	copier       Copier
	reportReader ReportReader
	toast        string
	toastTTL     int
}

// NewModel cria o painel com uma carta para o Dev e outra para o QA.
func NewModel(cfg Config) Model {
	now := time.Now()
	copier := cfg.Clipboard
	if copier == nil {
		copier = clipboard.NewDefault()
	}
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
		status:       state.StatusIdle,
		taskID:       cfg.TaskID,
		started:      now,
		now:          now,
		events:       cfg.Events,
		copier:       copier,
		reportReader: cfg.ReportReader,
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
		case "y":
			return m, m.copySelectedCardCmd()
		case "Y":
			return m, m.copyReportCmd()
		}
		return m, nil
	case eventMsg:
		m.apply(msg.ev)
		return m, waitForEvent(m.events)
	case eventsClosedMsg:
		return m, tea.Quit
	case copyResultMsg:
		if msg.err != nil {
			m.toast = fmt.Sprintf("erro ao copiar %s: %v", msg.label, msg.err)
		} else {
			m.toast = fmt.Sprintf("%s copiado (%s)", msg.label, msg.method)
		}
		m.toastTTL = toastTicks
		return m, nil
	case tickMsg:
		m.now = time.Time(msg)
		if m.toastTTL > 0 {
			m.toastTTL--
			if m.toastTTL == 0 {
				m.toast = ""
			}
		}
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

type copyResultMsg struct {
	label  string
	method string
	err    error
}

func (m Model) copySelectedCardCmd() tea.Cmd {
	payload := m.cards[m.cursor].copyPayload()
	copier := m.copier
	return func() tea.Msg {
		if strings.TrimSpace(payload) == "" {
			return copyResultMsg{label: "carta", err: fmt.Errorf("nada para copiar")}
		}
		method, err := copier.Copy(context.Background(), payload)
		return copyResultMsg{label: "carta", method: method, err: err}
	}
}

func (m Model) copyReportCmd() tea.Cmd {
	taskID := m.taskID
	reader := m.reportReader
	copier := m.copier
	return func() tea.Msg {
		if reader == nil || taskID == "" {
			return copyResultMsg{label: "report.md", err: fmt.Errorf("report ainda indisponível")}
		}
		raw, err := reader.ReadRawReport(context.Background(), taskID)
		if err != nil {
			return copyResultMsg{label: "report.md", err: err}
		}
		method, err := copier.Copy(context.Background(), raw)
		return copyResultMsg{label: "report.md", method: method, err: err}
	}
}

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
	if ev.TaskID != "" {
		m.taskID = ev.TaskID
	}
	switch ev.Kind {
	case orchestrator.EventState:
		m.status = ev.Status
		for _, c := range m.cards {
			c.status = ev.Status
		}
	case orchestrator.EventAttempt:
		for _, c := range m.cards {
			c.attempts = ev.Attempt
			c.lastOutput = ""
			c.note(fmt.Sprintf("tentativa %d", ev.Attempt))
		}
	case orchestrator.EventText:
		if c := m.cardFor(ev.Role); c != nil {
			c.status = state.StatusRunning
			c.lastOutput += ev.Text
			c.note(ev.Text)
		}
	case orchestrator.EventUsage:
		if c := m.cardFor(ev.Role); c != nil && ev.Usage != nil {
			c.tokens.Input += ev.Usage.Input
			c.tokens.Output += ev.Usage.Output
			c.tokens.Thinking += ev.Usage.Thinking
			c.tokens.CacheRead += ev.Usage.CacheRead
			c.tokens.Total += ev.Usage.Total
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

func (c *card) copyPayload() string {
	if strings.TrimSpace(c.lastError) != "" {
		return c.lastError
	}
	if strings.TrimSpace(c.lastOutput) != "" {
		return strings.TrimSpace(c.lastOutput)
	}
	return strings.Join(c.notes, "\n")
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
