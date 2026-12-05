package tui

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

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

func TestClosedChannelQuits(t *testing.T) {
	m := newTestModel()
	_, cmd := update(t, m, eventsClosedMsg{})
	if cmd == nil {
		t.Fatal("canal fechado deveria encerrar o programa")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatal("cmd não devolveu tea.QuitMsg")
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
