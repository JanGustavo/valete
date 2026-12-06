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
	"github.com/jangustavo/valete/internal/textedit"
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

// ChangesReader lê o resumo das alterações no diretório de trabalho.
type ChangesReader interface {
	ReadChanges(ctx context.Context) (string, error)
}

// TaskStarter inicia um novo ciclo Dev↔QA para o próximo objetivo digitado na TUI.
type TaskStarter interface {
	Start(ctx context.Context, goal string) (<-chan orchestrator.Event, error)
}

// InitResult contém os dados carregados ao inicializar o painel em background.
type InitResult struct {
	DevName  string
	QAName   string
	DevInfo  agent.Info
	QAInfo   agent.Info
	Events   <-chan orchestrator.Event
	Starter  TaskStarter
	Warnings []string
}

// Bootstrapper prepara os agentes e inicia o ciclo após a abertura imediata da TUI.
type Bootstrapper interface {
	Bootstrap(ctx context.Context) (InitResult, error)
}

// Config alimenta o painel.
type Config struct {
	DevName       string
	QAName        string
	DevInfo       agent.Info
	QAInfo        agent.Info
	Goal          string
	TaskID        string
	Events        <-chan orchestrator.Event
	Clipboard     Copier
	ReportReader  ReportReader
	ChangesReader ChangesReader
	Starter       TaskStarter
	Bootstrapper  Bootstrapper
	RunCtx        context.Context
}

// Result resume o estado final quando o painel encerra.
type Result struct {
	TaskID string
	Status state.Status
}

// card é uma "carta" de agente no painel.
type card struct {
	role        string
	name        string
	suit        string
	info        agent.Info
	status      state.Status
	goal        string
	attempts    int
	tokens      agent.Usage
	live        agent.Usage   // prévia do turno em andamento (EventProgress)
	log         []logLine     // mini terminal: texto, ações e marcos do agente
	worked      time.Duration // tempo somado dos turnos já encerrados
	runSince    time.Time     // início do turno em andamento (zero: parado)
	notes       []string
	lastOutput  string
	lastError   string
	expanded    bool
	logScroll   int
	logScrolled bool
}

// Model é o modelo Bubble Tea do painel.
type Model struct {
	cards         []*card
	cursor        int
	status        state.Status
	taskID        string
	attempt       int
	started       time.Time
	now           time.Time
	width         int
	height        int
	events        <-chan orchestrator.Event
	lastError     string
	copier        Copier
	reportReader  ReportReader
	changesReader ChangesReader
	starter       TaskStarter
	bootstrapper  Bootstrapper
	runCtx        context.Context
	booting       bool
	bootErr       error
	finished      bool
	hideLogs      bool // tecla t: esconde os mini terminais das cartas
	changes       string
	reportSummary string
	pageScroll    int
	pendingPerm   *orchestrator.PermissionRequest
	permCursor    int
	inputActive   bool
	inputText     textedit.Field
	toast         string
	toastTTL      int
	clock         func() time.Time // nil: time.Now (injetável nos testes)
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
				role:   "DEV",
				name:   cfg.DevName,
				suit:   "♥",
				info:   cfg.DevInfo,
				status: state.StatusIdle,
				goal:   cfg.Goal,
			},
			{
				role:   "QA",
				name:   cfg.QAName,
				suit:   "♠",
				info:   cfg.QAInfo,
				status: state.StatusIdle,
				goal:   cfg.Goal,
			},
		},
		status:        state.StatusIdle,
		taskID:        cfg.TaskID,
		started:       now,
		now:           now,
		width:         96,
		height:        28,
		events:        cfg.Events,
		copier:        copier,
		reportReader:  cfg.ReportReader,
		changesReader: cfg.ChangesReader,
		starter:       cfg.Starter,
		bootstrapper:  cfg.Bootstrapper,
		runCtx:        cfg.RunCtx,
		booting:       cfg.Bootstrapper != nil && cfg.Events == nil,
	}
}

// FinalStatus devolve o último estado conhecido da tarefa.
func (m Model) FinalStatus() state.Status { return m.status }

// TaskID devolve o ID capturado da tarefa corrente.
func (m Model) TaskID() string { return m.taskID }

// Init inicia a escuta de eventos (ou bootstrap assíncrono) e o relógio do painel.
func (m Model) Init() tea.Cmd {
	if m.bootstrapper != nil && m.events == nil {
		return tea.Batch(m.bootstrapCmd(), tick())
	}
	return tea.Batch(waitForEvent(m.events), tick())
}

// Update trata teclas, mouse, redimensionamento e eventos do orquestrador.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.scrollBy(0)
		return m, nil
	case tea.MouseMsg:
		if m.pendingPerm != nil {
			return m.handlePermissionMouse(msg)
		}
		switch msg.Button {
		case tea.MouseButtonWheelUp:
			if m.pageScroll > 0 {
				m.scrollBy(-3)
			} else {
				m.scrollSelectedCard(-3)
			}
		case tea.MouseButtonWheelDown:
			if m.pageScroll == 0 && m.cards[m.cursor].logScrolled {
				m.scrollSelectedCard(3)
			} else {
				m.scrollBy(3)
			}
		}
		return m, nil
	case tea.KeyMsg:
		if m.pendingPerm != nil {
			return m.handlePermissionKey(msg)
		}
		if m.inputActive {
			return m.handlePromptKey(msg)
		}
		switch msg.String() {
		case "ctrl+c", "q", "esc":
			return m, tea.Quit
		case "left", "h", "shift+tab":
			m.cursor = (m.cursor + len(m.cards) - 1) % len(m.cards)
		case "right", "l", "tab":
			m.cursor = (m.cursor + 1) % len(m.cards)
		case "up", "k":
			if m.pageScroll > 0 {
				m.scrollBy(-1)
			} else {
				m.scrollSelectedCard(-1)
			}
		case "down", "j":
			if m.pageScroll == 0 && m.cards[m.cursor].logScrolled {
				m.scrollSelectedCard(1)
			} else {
				m.scrollBy(1)
			}
		case "pgup", "ctrl+u":
			if m.pageScroll > 0 {
				m.scrollBy(-m.viewportStep())
			} else {
				m.scrollSelectedCard(-max(1, m.logRows()-1))
			}
		case "pgdown", "ctrl+d":
			if m.pageScroll == 0 && m.cards[m.cursor].logScrolled {
				m.scrollSelectedCard(max(1, m.logRows()-1))
			} else {
				m.scrollBy(m.viewportStep())
			}
		case "home", "g":
			if m.pageScroll > 0 {
				m.pageScroll = 0
			} else {
				m.scrollSelectedCardTop()
			}
		case "end", "G":
			if m.pageScroll == 0 && m.cards[m.cursor].logScrolled {
				m.scrollSelectedCardBottom()
			} else {
				m.scrollToBottom()
			}
		case "[", "ctrl+up":
			m.scrollSelectedCard(-3)
		case "]", "ctrl+down":
			m.scrollSelectedCard(3)
		case "shift+up":
			m.scrollBy(-3)
		case "shift+down":
			m.scrollBy(3)
		case "enter":
			m.cards[m.cursor].expanded = !m.cards[m.cursor].expanded
			m.scrollBy(0)
		case "a", "e":
			expand := !m.allExpanded()
			for _, c := range m.cards {
				c.expanded = expand
			}
			m.scrollBy(0)
		case "t":
			m.hideLogs = !m.hideLogs
			m.scrollBy(0)
		case "i", "n", "/":
			if m.finished && m.starter != nil {
				m.inputActive = true
				m.inputText = textedit.Field{}
				m.scrollToBottom()
			}
		case "y":
			return m, m.copySelectedCardCmd()
		case "Y":
			return m, m.copyReportCmd()
		}
		return m, nil
	case bootstrapDoneMsg:
		m.booting = false
		if msg.err != nil {
			m.bootErr = msg.err
			return m, tea.Quit
		}
		if msg.res.DevName != "" {
			m.cards[0].name = msg.res.DevName
		}
		if msg.res.QAName != "" {
			m.cards[1].name = msg.res.QAName
		}
		m.cards[0].info = msg.res.DevInfo
		m.cards[1].info = msg.res.QAInfo
		m.events = msg.res.Events
		if msg.res.Starter != nil {
			m.starter = msg.res.Starter
		}
		if len(msg.res.Warnings) > 0 {
			m.toast = msg.res.Warnings[0]
			m.toastTTL = toastTicks
		}
		if m.events == nil {
			m.finished = true
			return m, nil
		}
		return m, waitForEvent(m.events)
	case eventMsg:
		m.apply(msg.ev)
		if msg.ev.Kind == orchestrator.EventPermission && msg.ev.Permission != nil {
			return m, tea.Batch(tea.EnableMouseCellMotion, waitForEvent(m.events))
		}
		return m, waitForEvent(m.events)
	case eventsClosedMsg:
		m.finished = true
		return m, tea.Batch(m.loadChangesCmd(), m.loadReportCmd())
	case changesLoadedMsg:
		if msg.err != nil {
			m.changes = fmt.Sprintf("aviso ao ler mudanças: %v", msg.err)
		} else {
			m.changes = msg.text
		}
		m.scrollBy(0)
		return m, nil
	case reportLoadedMsg:
		if msg.err == nil {
			m.reportSummary = msg.text
		}
		m.scrollBy(0)
		return m, nil
	case taskStartedMsg:
		if msg.err != nil {
			m.toast = fmt.Sprintf("erro ao iniciar prompt: %v", msg.err)
			m.toastTTL = toastTicks
			return m, nil
		}
		m.resetForNewGoal(msg.goal, msg.events)
		return m, waitForEvent(m.events)
	case copyResultMsg:
		if msg.err != nil {
			m.toast = fmt.Sprintf("erro ao copiar %s: %v", msg.label, msg.err)
		} else {
			m.toast = fmt.Sprintf("%s copiado (%s)", msg.label, msg.method)
		}
		m.toastTTL = toastTicks
		return m, nil
	case tickMsg:
		if !m.finished {
			m.now = time.Time(msg)
		}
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

func (m Model) handlePromptKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc":
		m.inputActive = false
		return m, nil
	case "up", "down":
		// Com várias linhas, ↑/↓ movem o cursor; com uma só, rolam a tela.
		if !m.inputText.Apply(msg, true) {
			m.scrollBy(map[string]int{"up": -3, "down": 3}[msg.String()])
		}
		return m, nil
	case "pgup":
		m.scrollBy(-m.viewportStep())
		return m, nil
	case "pgdown":
		m.scrollBy(m.viewportStep())
		return m, nil
	case "enter":
		goal := strings.TrimSpace(m.inputText.Text)
		if goal == "" {
			m.toast = "digite um objetivo antes de enviar"
			m.toastTTL = toastTicks
			return m, nil
		}
		m.inputActive = false
		return m, m.startTaskCmd(goal)
	default:
		m.inputText.Apply(msg, true)
		return m, nil
	}
}

func (m Model) allExpanded() bool {
	for _, c := range m.cards {
		if !c.expanded {
			return false
		}
	}
	return len(m.cards) > 0
}

// Run executa o painel em tela alternativa até o usuário encerrar.
func Run(ctx context.Context, cfg Config) (Result, error) {
	if cfg.RunCtx == nil {
		cfg.RunCtx = ctx
	}
	program := tea.NewProgram(
		NewModel(cfg),
		tea.WithContext(ctx),
		tea.WithAltScreen(),
	)
	final, err := program.Run()
	if err != nil {
		return Result{}, fmt.Errorf("tui: executar painel: %w", err)
	}
	if model, ok := final.(Model); ok {
		if model.bootErr != nil {
			return Result{}, model.bootErr
		}
		return Result{TaskID: model.taskID, Status: model.status}, model.failureError()
	}
	return Result{}, nil
}

// failureError devolve a causa completa quando a tarefa terminou em FAILED.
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
	defer m.syncClocks()
	if ev.TaskID != "" {
		m.taskID = ev.TaskID
	}
	switch ev.Kind {
	case orchestrator.EventState:
		m.applyState(ev.Status)
	case orchestrator.EventTurn:
		m.applyTurn(ev.Role)
	case orchestrator.EventProgress:
		if c := m.cardFor(ev.Role); c != nil && ev.Usage != nil {
			c.live = addUsage(c.live, *ev.Usage)
			if c.live.Output == 0 && c.live.Thinking > 0 {
				c.logThinking(c.live.Thinking)
			}
		}
	case orchestrator.EventTool:
		if c := m.cardFor(ev.Role); c != nil {
			c.logTool(ev.Text)
		}
	case orchestrator.EventThinking:
		if c := m.cardFor(ev.Role); c != nil {
			c.status = state.StatusRunning
			c.logThinkingText(ev.Text)
		}
	case orchestrator.EventInfo:
		if c := m.cardFor(ev.Role); c != nil && ev.Info != nil {
			c.info = mergeInfo(c.info, *ev.Info)
		}
	case orchestrator.EventAttempt:
		m.attempt = ev.Attempt
		m.lastError = ""
		for _, c := range m.cards {
			c.attempts = ev.Attempt
			c.lastOutput = ""
			c.lastError = ""
			c.note(fmt.Sprintf("tentativa %d", ev.Attempt))
			c.logMark(fmt.Sprintf("── tentativa %d ──", ev.Attempt))
		}
	case orchestrator.EventText:
		if c := m.cardFor(ev.Role); c != nil {
			c.status = state.StatusRunning
			c.lastOutput += ev.Text
			c.logText(ev.Text)
		}
	case orchestrator.EventUsage:
		if c := m.cardFor(ev.Role); c != nil && ev.Usage != nil {
			c.tokens.Input += ev.Usage.Input
			c.tokens.Output += ev.Usage.Output
			c.tokens.Thinking += ev.Usage.Thinking
			c.tokens.CacheRead += ev.Usage.CacheRead
			c.tokens.Total += ev.Usage.Total
			c.live = agent.Usage{} // o total oficial do turno substitui a prévia
			c.logMark("✓ turno concluído · " + compactCount(ev.Usage.Total) + " tokens")
		}
	case orchestrator.EventError:
		if ev.Err != nil {
			m.applyError(ev)
		}
	case orchestrator.EventPermission:
		if ev.Permission != nil {
			m.pendingPerm = ev.Permission
			m.permCursor = 0
			m.pageScroll = 0
			if c := m.cardFor(ev.Role); c != nil {
				c.logMark("! aguardando permissão do usuário…")
			}
		}
	}
}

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
	c.logErr(msg)
}

func (c *card) note(text string) {
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	if len(c.notes) > 0 && c.notes[len(c.notes)-1] == text {
		return
	}
	c.notes = append(c.notes, text)
	if len(c.notes) > maxNotes {
		c.notes = c.notes[len(c.notes)-maxNotes:]
	}
}

// recentNotes combina notas de evento e as últimas linhas completas da saída
// textual, evitando exibir fragmentos soltos de tokens em streaming.
func (c *card) recentNotes() []string {
	var out []string
	out = append(out, c.notes...)
	for _, line := range strings.Split(strings.ReplaceAll(c.lastOutput, "\r\n", "\n"), "\n") {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	if len(out) > maxNotes {
		out = out[len(out)-maxNotes:]
	}
	return out
}
