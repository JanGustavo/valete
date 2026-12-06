package tui

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/jangustavo/valete/internal/agent"
	"github.com/jangustavo/valete/internal/orchestrator"
	"github.com/jangustavo/valete/internal/state"
)

func newTestModel() Model {
	return NewModel(Config{
		DevName: "fake-dev",
		QAName:  "fake-qa",
		DevInfo: agent.Info{
			Model:  "modelo-dev",
			Effort: "alto",
			Quota:  []agent.QuotaLine{{Group: "dev", Window: "5h", RemainingPct: 42}},
		},
		QAInfo: agent.Info{Model: "modelo-qa", Effort: "baixo"},
		Goal:   "criar parser",
		Events: make(chan orchestrator.Event),
	})
}

func update(t *testing.T, m Model, msg tea.Msg) (Model, tea.Cmd) {
	t.Helper()
	next, cmd := m.Update(msg)
	got, ok := next.(Model)
	if !ok {
		t.Fatalf("Update devolveu %T, quer Model", next)
	}
	return got, cmd
}

func TestInitialView(t *testing.T) {
	m := newTestModel()
	view := m.View()

	for _, want := range []string{
		"VALETE", "♥ DEV · FAKE-DEV", "♠ QA · FAKE-QA", "estado: IDLE",
		"criar parser", "00:00", "▸ detalhes",
	} {
		if !strings.Contains(view, want) {
			t.Fatalf("View sem %q:\n%s", want, view)
		}
	}
	if m.Init() == nil {
		t.Fatal("Init devolveu cmd nil")
	}
}

func TestApplyEvents(t *testing.T) {
	m := newTestModel()

	m, _ = update(t, m, eventMsg{ev: orchestrator.Event{
		Kind: orchestrator.EventState, Status: state.StatusRunning,
	}})
	m, _ = update(t, m, eventMsg{ev: orchestrator.Event{
		Kind: orchestrator.EventAttempt, Attempt: 1,
	}})
	m, _ = update(t, m, eventMsg{ev: orchestrator.Event{
		Kind: orchestrator.EventText, Role: "dev", Text: "implementei o parser",
	}})
	m, _ = update(t, m, eventMsg{ev: orchestrator.Event{
		Kind: orchestrator.EventUsage, Role: "dev", Usage: &agent.Usage{Total: 30},
	}})
	m, _ = update(t, m, eventMsg{ev: orchestrator.Event{
		Kind: orchestrator.EventState, Status: state.StatusCompleted,
	}})

	if got := m.cards[0].status; got != state.StatusCompleted {
		t.Fatalf("status do dev = %q, quer %q", got, state.StatusCompleted)
	}
	if got := m.cards[0].attempts; got != 1 {
		t.Fatalf("tentativas do dev = %d, quer 1", got)
	}
	if got := m.cards[0].tokens.Total; got != 30 {
		t.Fatalf("tokens do dev = %d, quer 30", got)
	}
	if got := m.FinalStatus(); got != state.StatusCompleted {
		t.Fatalf("FinalStatus = %q, quer %q", got, state.StatusCompleted)
	}
	if view := m.View(); !strings.Contains(view, "estado: COMPLETED") {
		t.Fatalf("View sem estado final:\n%s", view)
	}
}

func TestTextMarksRoleActive(t *testing.T) {
	m := newTestModel()
	m, _ = update(t, m, eventMsg{ev: orchestrator.Event{
		Kind: orchestrator.EventText, Role: "qa", Text: "validando",
	}})

	if got := m.cards[1].status; got != state.StatusRunning {
		t.Fatalf("status do qa = %q, quer %q", got, state.StatusRunning)
	}
	view := m.View()
	if !strings.Contains(view, "estado: RUNNING") {
		t.Fatalf("View sem RUNNING:\n%s", view)
	}
}

func TestEnterExpandsAndCollapses(t *testing.T) {
	m := newTestModel()

	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if !m.cards[0].expanded {
		t.Fatal("dev deveria estar expandido")
	}
	view := m.View()
	for _, want := range []string{
		"▾ detalhes", "modelo: modelo-dev", "esforço: alto",
		"cota: dev 5h 42%", "tokens: 0", "tentativas: 0", "últimos:",
	} {
		if !strings.Contains(view, want) {
			t.Fatalf("View expandida sem %q:\n%s", want, view)
		}
	}

	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.cards[0].expanded {
		t.Fatal("dev deveria estar recolhido")
	}
	if view := m.View(); strings.Contains(view, "modelo: modelo-dev") {
		t.Fatal("detalhes continuam visíveis após recolher")
	}
}

func TestCursorSelectsCard(t *testing.T) {
	m := newTestModel()

	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyRight})
	if m.cursor != 1 {
		t.Fatalf("cursor = %d, quer 1", m.cursor)
	}

	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if !m.cards[1].expanded {
		t.Fatal("qa deveria estar expandido")
	}
	if view := m.View(); !strings.Contains(view, "modelo: modelo-qa") {
		t.Fatalf("View sem detalhes do qa:\n%s", view)
	}

	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyLeft})
	if m.cursor != 0 {
		t.Fatalf("cursor = %d, quer 0", m.cursor)
	}
}

func TestTickUpdatesElapsedTime(t *testing.T) {
	m := newTestModel()
	m, _ = update(t, m, tickMsg(m.started.Add(65*time.Second)))

	if view := m.View(); !strings.Contains(view, "01:05") {
		t.Fatalf("View sem tempo 01:05:\n%s", view)
	}
}

func TestQuitKeys(t *testing.T) {
	m := newTestModel()
	_, cmd := update(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	if cmd == nil {
		t.Fatal("q deveria encerrar o programa")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatal("cmd de q não devolveu tea.QuitMsg")
	}
}

func TestClosedChannelStaysOpenAndLoadsChanges(t *testing.T) {
	m := NewModel(Config{
		DevName:       "dev",
		QAName:        "qa",
		Goal:          "criar soma",
		Events:        make(chan orchestrator.Event),
		ChangesReader: fakeChangesReader{text: "== Arquivos ==\n?? soma.go\n+func Soma(a, b int) int"},
	})
	m, cmd := update(t, m, eventsClosedMsg{})
	if !m.finished {
		t.Fatal("canal fechado deveria marcar m.finished = true")
	}
	if cmd == nil {
		t.Fatal("esperava cmd para carregar mudanças/report")
	}
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		for _, c := range batch {
			if c == nil {
				continue
			}
			sub := c()
			if _, isQuit := sub.(tea.QuitMsg); isQuit {
				t.Fatal("canal fechado não deveria emitir tea.QuitMsg")
			}
			m, _ = update(t, m, sub)
		}
	} else {
		if _, isQuit := msg.(tea.QuitMsg); isQuit {
			t.Fatal("canal fechado não deveria emitir tea.QuitMsg")
		}
		m, _ = update(t, m, msg)
	}
	if view := m.View(); !strings.Contains(view, "MUDANÇAS") || !strings.Contains(view, "soma.go") {
		t.Fatalf("View sem seção de mudanças:\n%s", view)
	}
}

func TestErrorBecomesNote(t *testing.T) {
	m := newTestModel()
	m, _ = update(t, m, eventMsg{ev: orchestrator.Event{
		Kind: orchestrator.EventError, Err: errFake{},
	}})
	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyEnter})

	if view := m.View(); !strings.Contains(view, "erro: falha simulada") {
		t.Fatalf("View sem nota de erro:\n%s", view)
	}
}

type errFake struct{}

func (errFake) Error() string { return "falha simulada" }

func TestErrorGoesToFailingCard(t *testing.T) {
	m := newTestModel()
	m, _ = update(t, m, eventMsg{ev: orchestrator.Event{
		Kind: orchestrator.EventError, Role: "qa", Err: errors.New("falha do qa"),
	}})

	if m.cards[0].lastError != "" {
		t.Fatalf("dev não falhou, mas lastError = %q", m.cards[0].lastError)
	}
	if !strings.Contains(m.cards[1].lastError, "falha do qa") {
		t.Fatalf("qa lastError = %q", m.cards[1].lastError)
	}

	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyRight})
	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if view := m.View(); !strings.Contains(view, "erro: falha do qa") {
		t.Fatalf("detalhes do qa sem o erro:\n%s", view)
	}
}

func TestLastErrorReplacesPrevious(t *testing.T) {
	m := newTestModel()
	for _, msg := range []string{"primeiro erro", "último erro"} {
		m, _ = update(t, m, eventMsg{ev: orchestrator.Event{
			Kind: orchestrator.EventError, Role: "dev", Err: errors.New(msg),
		}})
	}

	if got := m.cards[0].lastError; got != "último erro" {
		t.Fatalf("lastError = %q, quer %q", got, "último erro")
	}
	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if view := m.View(); !strings.Contains(view, "erro: último erro") {
		t.Fatalf("detalhes sem o último erro:\n%s", view)
	}
}

func TestNewAttemptClearsPreviousError(t *testing.T) {
	m := newTestModel()
	m, _ = update(t, m, eventMsg{ev: orchestrator.Event{
		Kind: orchestrator.EventError, Role: "dev", Err: errors.New("timeout tentativa 1"),
	}})
	if m.lastError == "" || m.cards[0].lastError == "" {
		t.Fatal("esperava erro registrado antes da tentativa 2")
	}

	m, _ = update(t, m, eventMsg{ev: orchestrator.Event{
		Kind: orchestrator.EventAttempt, Attempt: 2,
	}})
	if m.lastError != "" || m.cards[0].lastError != "" {
		t.Fatalf("tentativa 2 deveria limpar erro anterior: model=%q dev=%q", m.lastError, m.cards[0].lastError)
	}
}

func TestFailureErrorCarriesCause(t *testing.T) {
	m := newTestModel()
	if err := m.failureError(); err != nil {
		t.Fatalf("failureError sem falha = %v, quer nil", err)
	}

	m, _ = update(t, m, eventMsg{ev: orchestrator.Event{
		Kind: orchestrator.EventError, Role: "dev", Err: errors.New("boom"),
	}})
	m, _ = update(t, m, eventMsg{ev: orchestrator.Event{
		Kind: orchestrator.EventState, Status: state.StatusFailed,
	}})

	err := m.failureError()
	if err == nil {
		t.Fatal("failureError em FAILED = nil")
	}
	for _, want := range []string{"FAILED", "boom"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("failureError %q sem %q", err, want)
		}
	}
}

type fakeCopier struct {
	copied string
	method string
	err    error
}

func (f *fakeCopier) Copy(_ context.Context, text string) (string, error) {
	f.copied = text
	return f.method, f.err
}

type fakeReportReader struct {
	raw string
	err error
}

func (f fakeReportReader) ReadRawReport(_ context.Context, _ string) (string, error) {
	return f.raw, f.err
}

func TestCopySelectedCardWithY(t *testing.T) {
	cp := &fakeCopier{method: "wl-copy"}
	m := NewModel(Config{
		DevName:   "dev",
		QAName:    "qa",
		Goal:      "testar copia",
		Events:    make(chan orchestrator.Event),
		Clipboard: cp,
	})
	m, _ = update(t, m, eventMsg{ev: orchestrator.Event{Kind: orchestrator.EventText, Role: "dev", Text: "parte 1 "}})
	m, _ = update(t, m, eventMsg{ev: orchestrator.Event{Kind: orchestrator.EventText, Role: "dev", Text: "parte 2"}})

	m, cmd := update(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}})
	if cmd == nil {
		t.Fatal("y deveria retornar tea.Cmd")
	}
	m, _ = update(t, m, cmd())
	if cp.copied != "parte 1 parte 2" {
		t.Fatalf("copiado = %q, quer %q", cp.copied, "parte 1 parte 2")
	}
	if !strings.Contains(m.View(), "carta copiado (wl-copy)") {
		t.Fatalf("View sem toast de cópia:\n%s", m.View())
	}

	// Em caso de erro na carta, y copia o erro completo.
	m, _ = update(t, m, eventMsg{ev: orchestrator.Event{Kind: orchestrator.EventError, Role: "dev", Err: errors.New("erro completo bem longo")}})
	_, cmd = update(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}})
	m, _ = update(t, m, cmd())
	if cp.copied != "erro completo bem longo" {
		t.Fatalf("copiado erro = %q", cp.copied)
	}
}

func TestCopyReportWithShiftYAndToastExpires(t *testing.T) {
	cp := &fakeCopier{method: "osc52"}
	m := NewModel(Config{
		DevName:      "dev",
		QAName:       "qa",
		Goal:         "report",
		Events:       make(chan orchestrator.Event),
		Clipboard:    cp,
		ReportReader: fakeReportReader{raw: "---\nstatus: passed\n---\n"},
	})
	m, _ = update(t, m, eventMsg{ev: orchestrator.Event{Kind: orchestrator.EventState, TaskID: "task-1", Status: state.StatusCompleted}})

	m, cmd := update(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'Y'}})
	m, _ = update(t, m, cmd())
	if cp.copied != "---\nstatus: passed\n---\n" {
		t.Fatalf("report copiado = %q", cp.copied)
	}
	if !strings.Contains(m.View(), "report.md copiado (osc52)") {
		t.Fatalf("View sem toast do report:\n%s", m.View())
	}

	for i := 0; i < toastTicks; i++ {
		m, _ = update(t, m, tickMsg(m.started.Add(time.Duration(i+1)*time.Second)))
	}
	if strings.Contains(m.View(), "report.md copiado") {
		t.Fatalf("toast deveria ter expirado após %d ticks", toastTicks)
	}
}

func TestUsageAccumulatesAndShowsCacheRead(t *testing.T) {
	m := newTestModel()
	m, _ = update(t, m, eventMsg{ev: orchestrator.Event{
		Kind: orchestrator.EventUsage, Role: "dev", Usage: &agent.Usage{Total: 100, CacheRead: 40},
	}})
	m, _ = update(t, m, eventMsg{ev: orchestrator.Event{
		Kind: orchestrator.EventUsage, Role: "dev", Usage: &agent.Usage{Total: 50, CacheRead: 20},
	}})
	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyEnter})

	view := m.View()
	if !strings.Contains(view, "tokens: 150 (cache 60)") {
		t.Fatalf("View sem uso acumulado e cache:\n%s", view)
	}
}

func TestCopyEmptyCardAndNoSessionShowToast(t *testing.T) {
	cp := &fakeCopier{err: errors.New("sem clipboard")}
	m := NewModel(Config{
		DevName:   "dev",
		QAName:    "qa",
		Goal:      "vazio",
		Events:    make(chan orchestrator.Event),
		Clipboard: cp,
	})

	// y em carta vazia não chama Copier e avisa no rodapé.
	m, cmd := update(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}})
	m, _ = update(t, m, cmd())
	if !strings.Contains(m.View(), "nada para copiar") {
		t.Fatalf("View sem aviso de carta vazia:\n%s", m.View())
	}

	// Y sem sessão/taskID avisa no rodapé.
	m, cmd = update(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'Y'}})
	m, _ = update(t, m, cmd())
	if !strings.Contains(m.View(), "report ainda indisponível") {
		t.Fatalf("View sem aviso de report indisponível:\n%s", m.View())
	}

	// Erro do Copier aparece no toast sem quebrar a TUI.
	m, _ = update(t, m, eventMsg{ev: orchestrator.Event{Kind: orchestrator.EventText, Role: "dev", Text: "algo"}})
	m, cmd = update(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}})
	m, _ = update(t, m, cmd())
	if !strings.Contains(m.View(), "erro ao copiar carta: sem clipboard") {
		t.Fatalf("View sem toast de erro:\n%s", m.View())
	}
}

func TestStreamingDeltasGroupedIntoCoherentLines(t *testing.T) {
	m := newTestModel()
	for _, chunk := range []string{"hello.", "go: `Tes", "tGreeting` passou\n", "- `go run hello.go`: ok\n"} {
		m, _ = update(t, m, eventMsg{ev: orchestrator.Event{Kind: orchestrator.EventText, Role: "dev", Text: chunk}})
	}
	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	view := m.View()
	if !strings.Contains(view, "hello.go: `TestGreeting` passou") {
		t.Fatalf("deltas fragmentados em vez de linha completa:\n%s", view)
	}
	if !strings.Contains(view, "- `go run hello.go`: ok") {
		t.Fatalf("segunda linha ausente:\n%s", view)
	}
}

func TestErrorBoxVisibleEvenCollapsedAndToggleAll(t *testing.T) {
	m := newTestModel()
	m, _ = update(t, m, tea.WindowSizeMsg{Width: 100, Height: 30})
	longErr := "agy: permissão negada no modo headless: comando negado: go build && rm -f hello; para retomar: valete resume task-1 --allow \"rm -f hello\""
	m, _ = update(t, m, eventMsg{ev: orchestrator.Event{Kind: orchestrator.EventError, Role: "qa", Err: errors.New(longErr)}})

	// Sem expandir nenhuma carta, a caixa ERRO exibe o comando completo e o resume.
	view := m.View()
	for _, want := range []string{"✕ ERRO", "rm -f hello", "valete resume task-1"} {
		if !strings.Contains(view, want) {
			t.Fatalf("View sem %q na caixa de erro:\n%s", want, view)
		}
	}

	// Tecla 'a' expande e recolhe todas as cartas.
	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}})
	if !m.cards[0].expanded || !m.cards[1].expanded {
		t.Fatal("tecla 'a' deveria expandir ambas as cartas")
	}
	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}})
	if m.cards[0].expanded || m.cards[1].expanded {
		t.Fatal("segunda tecla 'a' deveria recolher ambas as cartas")
	}
}

func TestResponsiveLayoutNarrowAndWide(t *testing.T) {
	m := newTestModel()

	// Terminal estreito (< 82 cols) empilha as cartas verticalmente sem estourar.
	m, _ = update(t, m, tea.WindowSizeMsg{Width: 60, Height: 24})
	outerW, totalW, cardW, stacked := m.layoutWidths()
	if !stacked || outerW != 60 || cardW != 56 || totalW != 56 {
		t.Fatalf("estreito = (%d,%d,%d,%v)", outerW, totalW, cardW, stacked)
	}
	if view := m.View(); !strings.Contains(view, "DEV") || !strings.Contains(view, "QA") {
		t.Fatalf("view estreita sem cartas:\n%s", view)
	}

	// Terminal largo (200 cols) expande para 2 colunas amplas.
	m, _ = update(t, m, tea.WindowSizeMsg{Width: 200, Height: 40})
	outerW, totalW, cardW, stacked = m.layoutWidths()
	if stacked || outerW != 200 || totalW <= 120 || cardW < 80 {
		t.Fatalf("largo = (%d,%d,%d,%v)", outerW, totalW, cardW, stacked)
	}
}

type fakeChangesReader struct {
	text string
	err  error
}

func (f fakeChangesReader) ReadChanges(_ context.Context) (string, error) {
	return f.text, f.err
}

type fakeStarter struct {
	started []string
	nextCh  <-chan orchestrator.Event
}

func (f *fakeStarter) Start(_ context.Context, goal string) (<-chan orchestrator.Event, error) {
	f.started = append(f.started, goal)
	return f.nextCh, nil
}

func lipglossWidth(s string) int { return lipgloss.Width(s) }

func TestExpandedDetailsDoNotBreakLinesOrHeight(t *testing.T) {
	m := NewModel(Config{
		DevName: "agy",
		QAName:  "agy",
		DevInfo: agent.Info{
			Model:  "gemini-4-hydrogen-medium",
			Effort: "medium",
			Quota: []agent.QuotaLine{
				{Group: "Gemini Models", Window: "5h", RemainingPct: 97},
				{Group: "Gemini Models", Window: "weekly", RemainingPct: 90},
			},
		},
		QAInfo: agent.Info{
			Model:  "claude-sonnet-5-5-low",
			Effort: "low",
			Quota: []agent.QuotaLine{
				{Group: "Claude and GPT models", Window: "5h", RemainingPct: 99},
				{Group: "Claude and GPT models", Window: "weekly", RemainingPct: 100},
			},
		},
		Goal:   "implemente uma função Soma(a, b int) int em soma.go e testes completos",
		Events: make(chan orchestrator.Event),
	})
	m, _ = update(t, m, tea.WindowSizeMsg{Width: 84, Height: 30})
	m, _ = update(t, m, eventMsg{ev: orchestrator.Event{Kind: orchestrator.EventUsage, Role: "dev", Usage: &agent.Usage{Total: 15000, CacheRead: 12000}}})
	m, _ = update(t, m, eventMsg{ev: orchestrator.Event{Kind: orchestrator.EventText, Role: "dev", Text: "implementado com sucesso e validado com go test ./... sem falhas"}})
	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}})

	_, _, cardW, _ := m.layoutWidths()
	innerW := cardW - 2
	for idx, c := range m.cards {
		body := m.renderCardBody(c, idx == m.cursor, innerW)
		for lineNo, line := range strings.Split(body, "\n") {
			if w := lipglossWidth(line); w > innerW {
				t.Fatalf("carta %d linha %d excedeu innerW=%d (got %d): %q", idx, lineNo, innerW, w, line)
			}
		}
	}
	if view := m.View(); !strings.Contains(view, "Claude/GPT") || !strings.Contains(view, "tokens: 15000") {
		t.Fatalf("View expandida inesperada:\n%s", view)
	}
}

func TestPromptFollowUpStartsNewCycle(t *testing.T) {
	ch2 := make(chan orchestrator.Event, 2)
	ch2 <- orchestrator.Event{Kind: orchestrator.EventState, TaskID: "task-2", Status: state.StatusRunning}
	starter := &fakeStarter{nextCh: ch2}

	m := NewModel(Config{
		DevName: "agy",
		QAName:  "agy",
		Goal:    "primeira tarefa",
		Events:  make(chan orchestrator.Event),
		Starter: starter,
	})
	m, _ = update(t, m, eventsClosedMsg{})
	if view := m.View(); !strings.Contains(view, "NOVO PROMPT") {
		t.Fatalf("View final sem caixa de novo prompt:\n%s", view)
	}

	// 'i' ativa entrada de novo prompt; 'q' dentro do input digita 'q' sem sair.
	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'i'}})
	if !m.inputActive {
		t.Fatal("i deveria ativar inputActive")
	}
	for _, r := range "qualidade e bench" {
		m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	// 'q' agora entra no input em vez de sair.
	if m.inputText.Text != "qualidade e bench" {
		t.Fatalf("inputText = %q", m.inputText.Text)
	}

	m, cmd := update(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("Enter no prompt deveria iniciar nova tarefa")
	}
	msg := cmd()
	m, cmd2 := update(t, m, msg)
	if len(starter.started) != 1 || starter.started[0] != "qualidade e bench" {
		t.Fatalf("started = %#v", starter.started)
	}
	if m.finished || m.status != state.StatusRunning {
		t.Fatalf("estado não reiniciou para novo ciclo: finished=%v status=%s", m.finished, m.status)
	}
	if cmd2 == nil {
		t.Fatal("deveria retornar cmd para aguardar eventos do novo canal")
	}
}

func TestGlobalPageScrollKeepsHeaderAndPromptReachable(t *testing.T) {
	var diffLines strings.Builder
	for i := 0; i < 30; i++ {
		diffLines.WriteString("+ linha alterada número exemplo\n")
	}
	starter := &fakeStarter{nextCh: make(chan orchestrator.Event)}
	m := NewModel(Config{
		DevName: "agy",
		QAName:  "agy",
		Goal:    "testar scroll global",
		Events:  make(chan orchestrator.Event),
		Starter: starter,
	})
	m, _ = update(t, m, tea.WindowSizeMsg{Width: 96, Height: 22})
	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}})
	m, _ = update(t, m, eventsClosedMsg{})
	m, _ = update(t, m, changesLoadedMsg{text: diffLines.String()})

	// Cabeçalho deve permanecer sempre no topo mesmo com conteúdo maior que Height=22.
	if view := m.View(); !strings.Contains(view, "♦ VALETE ♣") || !strings.Contains(view, "↕ ") {
		t.Fatalf("esperava cabeçalho fixo e indicador de scroll:\n%s", view)
	}
	if m.maxPageScroll() == 0 {
		t.Fatal("esperava maxPageScroll > 0 em tela baixa")
	}

	// Pressionar 'i' foca novo prompt e rola até deixá-lo visível na janela.
	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'i'}})
	if view := m.View(); !strings.Contains(view, "NOVO PROMPT") {
		t.Fatalf("esperava caixa NOVO PROMPT visível após 'i':\n%s", view)
	}
	// Roda do mouse para cima e tecla 'up' dentro do input rolam para cima.
	before := m.pageScroll
	m, _ = update(t, m, tea.MouseMsg{Button: tea.MouseButtonWheelUp})
	if m.pageScroll >= before {
		t.Fatalf("scroll com mouse wheel up não diminuiu: before=%d after=%d", before, m.pageScroll)
	}
}

type fakeBootstrapper struct {
	res InitResult
	err error
}

func (f fakeBootstrapper) Bootstrap(_ context.Context) (InitResult, error) {
	return f.res, f.err
}

func TestBootstrapperOpensImmediatelyAndStartsRun(t *testing.T) {
	ch := make(chan orchestrator.Event, 1)
	m := NewModel(Config{
		DevName: "agy",
		QAName:  "agy",
		Goal:    "tarefa rápida",
		Bootstrapper: fakeBootstrapper{res: InitResult{
			DevName: "agy",
			QAName:  "agy",
			DevInfo: agent.Info{Model: "gemini-4-hydrogen-medium", Effort: "medium"},
			Events:  ch,
		}},
	})
	if !m.booting {
		t.Fatal("esperava m.booting = true inicialmente")
	}
	if view := m.View(); !strings.Contains(view, "PREPARANDO") || !strings.Contains(view, "Inicializando modelos") {
		t.Fatalf("esperava estado inicial PREPARANDO:\n%s", view)
	}
	batch, ok := m.Init()().(tea.BatchMsg)
	if !ok || len(batch) == 0 {
		t.Fatalf("Init() = %T", m.Init()())
	}
	m, nextCmd := update(t, m, batch[0]())
	if m.booting {
		t.Fatal("m.booting deveria ser false após bootstrapDoneMsg")
	}
	if m.cards[0].info.Model != "gemini-4-hydrogen-medium" || nextCmd == nil {
		t.Fatalf("info ou próximo comando não configurados: %+v", m.cards[0].info)
	}
}
