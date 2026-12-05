package orchestrator

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jangustavo/valete/internal/agent"
	"github.com/jangustavo/valete/internal/agent/fake"
	"github.com/jangustavo/valete/internal/handoff"
	"github.com/jangustavo/valete/internal/state"
)

func TestRunApprovesFirstAttempt(t *testing.T) {
	dev := &devAgent{Agent: fake.New(fake.Config{
		Replies: []fake.Reply{{Text: "implementado", Usage: &agent.Usage{Total: 10}}},
	})}
	f := newFixture(t, dev, []string{passedReport}, 3)

	ch, err := f.o.Run(context.Background(), "implementar X")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	events := drain(t, ch)

	if got := finalStatus(events); got != state.StatusCompleted {
		t.Fatalf("status final = %q, quer %q", got, state.StatusCompleted)
	}
	if n := countKind(events, EventAttempt); n != 1 {
		t.Fatalf("eventos attempt = %d, quer 1", n)
	}
	if n := countKind(events, EventUsage); n != 1 {
		t.Fatalf("eventos usage = %d, quer 1", n)
	}

	task := onlyTask(t, f.store)
	if task.Status != state.StatusCompleted {
		t.Fatalf("task.Status = %q, quer %q", task.Status, state.StatusCompleted)
	}
	if task.Attempts != 1 {
		t.Fatalf("task.Attempts = %d, quer 1", task.Attempts)
	}
	if task.DevSession == "" || task.QASession == "" {
		t.Fatalf("sessões vazias: dev=%q qa=%q", task.DevSession, task.QASession)
	}
	if brief := readBrief(t, f.root, task.ID); !strings.Contains(brief, "implementado") {
		t.Fatalf("brief sem o texto do Dev: %q", brief)
	}
	if dev.calls() != 1 || f.qa.callCount() != 1 {
		t.Fatalf("chamadas dev=%d qa=%d, quer 1 e 1", dev.calls(), f.qa.callCount())
	}
}

func TestRunFailsThenPasses(t *testing.T) {
	dev := &devAgent{Agent: fake.New(fake.Config{
		Replies: []fake.Reply{{Text: "v1"}, {Text: "v2 corrigido"}},
	})}
	f := newFixture(t, dev, []string{failedReport, passedReport}, 3)

	ch, err := f.o.Run(context.Background(), "corrigir parser")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	events := drain(t, ch)

	if got := finalStatus(events); got != state.StatusCompleted {
		t.Fatalf("status final = %q, quer %q", got, state.StatusCompleted)
	}
	task := onlyTask(t, f.store)
	if task.Attempts != 2 {
		t.Fatalf("task.Attempts = %d, quer 2", task.Attempts)
	}
	if dev.calls() != 2 {
		t.Fatalf("chamadas dev = %d, quer 2", dev.calls())
	}
	if f.qa.callCount() != 2 {
		t.Fatalf("chamadas qa = %d, quer 2", f.qa.callCount())
	}
	if p := dev.promptAt(1); !strings.Contains(p, "bug no parser") {
		t.Fatalf("segundo prompt do Dev sem o problema do QA: %q", p)
	}
	if brief := readBrief(t, f.root, task.ID); !strings.Contains(brief, "v2 corrigido") {
		t.Fatalf("brief final = %q", brief)
	}
}

func TestRunExhaustsAttempts(t *testing.T) {
	dev := &devAgent{Agent: fake.New(fake.Config{Replies: []fake.Reply{{Text: "tentativa"}}})}
	f := newFixture(t, dev, []string{failedReport}, 2)

	ch, err := f.o.Run(context.Background(), "nunca passa")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	events := drain(t, ch)

	if got := finalStatus(events); got != state.StatusFailed {
		t.Fatalf("status final = %q, quer %q", got, state.StatusFailed)
	}
	if n := countKind(events, EventAttempt); n != 2 {
		t.Fatalf("eventos attempt = %d, quer 2", n)
	}
	hasFailure := false
	for _, ev := range events {
		if ev.Kind == EventError && ev.Err != nil {
			hasFailure = true
			break
		}
	}
	if !hasFailure {
		t.Fatal("nenhum evento error emitido")
	}

	task := onlyTask(t, f.store)
	if task.Status != state.StatusFailed {
		t.Fatalf("task.Status = %q, quer %q", task.Status, state.StatusFailed)
	}
	if task.Attempts != 2 {
		t.Fatalf("task.Attempts = %d, quer 2", task.Attempts)
	}
}

func TestRunTimeout(t *testing.T) {
	dev := &devAgent{Agent: fake.New(fake.Config{
		Replies: []fake.Reply{{Text: "tarde demais"}},
		Delay:   200 * time.Millisecond,
	})}
	f := newFixture(t, dev, []string{passedReport}, 3)
	f.o.Timeout = 50 * time.Millisecond

	start := time.Now()
	ch, err := f.o.Run(context.Background(), "demorada")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	events := drain(t, ch)
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("Run levou %s, quer encerrar no timeout", elapsed)
	}

	if got := finalStatus(events); got != state.StatusFailed {
		t.Fatalf("status final = %q, quer %q", got, state.StatusFailed)
	}
	if !hasError(events, context.DeadlineExceeded) {
		t.Fatalf("erro final não é deadline: %+v", events)
	}
	if task := onlyTask(t, f.store); task.Status != state.StatusFailed {
		t.Fatalf("task.Status = %q, quer %q", task.Status, state.StatusFailed)
	}
}

func TestRunCanceled(t *testing.T) {
	dev := &devAgent{Agent: fake.New(fake.Config{
		Replies: []fake.Reply{{Text: "não termina"}},
		Delay:   200 * time.Millisecond,
	})}
	f := newFixture(t, dev, []string{passedReport}, 3)

	ctx, cancel := context.WithCancel(context.Background())
	ch, err := f.o.Run(ctx, "cancelar")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	select {
	case <-ch:
	case <-time.After(time.Second):
		t.Fatal("nenhum evento antes do cancelamento")
	}
	cancel()

	events := drain(t, ch)
	if !hasError(events, context.Canceled) {
		t.Fatalf("erro final não é cancelamento: %+v", events)
	}
	if task := onlyTask(t, f.store); task.Status != state.StatusFailed {
		t.Fatalf("task.Status = %q, quer %q", task.Status, state.StatusFailed)
	}
}

func TestRunValidation(t *testing.T) {
	o := &Orchestrator{}
	if _, err := o.Run(context.Background(), "x"); err == nil {
		t.Fatal("Run sem configuração: erro esperado")
	}
}

func TestRunCompletesWithinTaskTimeout(t *testing.T) {
	dev := &devAgent{Agent: fake.New(fake.Config{
		Replies: []fake.Reply{{Text: "implementado"}},
		Delay:   time.Second,
	})}
	f := newFixture(t, dev, []string{passedReport}, 1)
	f.o.Timeout = 5 * time.Second

	start := time.Now()
	ch, err := f.o.Run(context.Background(), "cabe no timeout")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	events := drain(t, ch)
	elapsed := time.Since(start)

	if elapsed >= 5*time.Second {
		t.Fatalf("Run levou %s, deveria completar antes do timeout de 5s", elapsed)
	}
	if got := finalStatus(events); got != state.StatusCompleted {
		t.Fatalf("status final = %q, quer %q (eventos: %+v)", got, state.StatusCompleted, events)
	}
	if task := onlyTask(t, f.store); task.Status != state.StatusCompleted {
		t.Fatalf("task.Status = %q, quer %q", task.Status, state.StatusCompleted)
	}
}

func TestRunTimeoutCauseIsVisible(t *testing.T) {
	dev := &devAgent{Agent: fake.New(fake.Config{
		Replies: []fake.Reply{{Text: "tarde demais"}},
		Delay:   time.Second,
	})}
	f := newFixture(t, dev, []string{passedReport}, 1)
	f.o.Timeout = 500 * time.Millisecond

	start := time.Now()
	ch, err := f.o.Run(context.Background(), "estoura o timeout")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	events := drain(t, ch)
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("Run levou %s, quer encerrar no timeout de 500ms", elapsed)
	}

	if got := finalStatus(events); got != state.StatusFailed {
		t.Fatalf("status final = %q, quer %q", got, state.StatusFailed)
	}

	found := false
	for _, ev := range events {
		if ev.Kind == EventError && ev.Err != nil &&
			errors.Is(ev.Err, context.DeadlineExceeded) &&
			strings.Contains(ev.Err.Error(), "timeout") {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("causa timeout não visível nos eventos: %+v", events)
	}
	if task := onlyTask(t, f.store); task.Status != state.StatusFailed {
		t.Fatalf("task.Status = %q, quer %q", task.Status, state.StatusFailed)
	}
}

func TestRunDevFailureShowsCause(t *testing.T) {
	dev := &devAgent{Agent: fake.New(fake.Config{
		Replies: []fake.Reply{{Text: "não deveria responder"}},
		FailAt:  1,
	})}
	f := newFixture(t, dev, []string{passedReport}, 1)

	ch, err := f.o.Run(context.Background(), "dev falha")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	events := drain(t, ch)

	if got := finalStatus(events); got != state.StatusFailed {
		t.Fatalf("status final = %q, quer %q", got, state.StatusFailed)
	}
	if !hasError(events, fake.ErrFailure) {
		t.Fatalf("nenhum evento com a causa do FakeAgent: %+v", events)
	}

	last := lastErrorEvent(t, events)
	msg := last.Err.Error()
	for _, want := range []string{"dev falhou na tentativa 1", "fake: chamada 1"} {
		if !strings.Contains(msg, want) {
			t.Fatalf("causa final %q sem %q", msg, want)
		}
	}

	roleErr := errorEventForRole(t, events, "dev")
	for _, want := range []string{"dev", "tentativa 1", "fake: chamada 1"} {
		if !strings.Contains(roleErr.Err.Error(), want) {
			t.Fatalf("causa do dev %q sem %q", roleErr.Err, want)
		}
	}
	if roleErr.Attempt != 1 {
		t.Fatalf("attempt = %d, quer 1", roleErr.Attempt)
	}

	final := lastStateEvent(t, events)
	if final.Err == nil || !strings.Contains(final.Err.Error(), "dev falhou na tentativa 1") {
		t.Fatalf("estado final sem a causa do dev: %+v", final)
	}
}

func TestRunQAFailureShowsCause(t *testing.T) {
	root := t.TempDir()
	qa := &qaAgent{
		Agent:   fake.New(fake.Config{Replies: []fake.Reply{{Text: "x"}}, FailAt: 1}),
		root:    root,
		reports: []string{passedReport},
	}
	store := state.NewFileStore(root)
	o := &Orchestrator{
		Dev:         fake.New(fake.Config{Replies: []fake.Reply{{Text: "implementado"}}}),
		QA:          qa,
		Store:       store,
		Handoff:     handoff.New(root),
		MaxAttempts: 1,
	}

	ch, err := o.Run(context.Background(), "qa falha")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	events := drain(t, ch)

	if got := finalStatus(events); got != state.StatusFailed {
		t.Fatalf("status final = %q, quer %q", got, state.StatusFailed)
	}
	if !hasError(events, fake.ErrFailure) {
		t.Fatalf("nenhum evento com a causa do FakeAgent: %+v", events)
	}

	roleErr := errorEventForRole(t, events, "qa")
	for _, want := range []string{"qa", "tentativa 1", "fake: chamada 1"} {
		if !strings.Contains(roleErr.Err.Error(), want) {
			t.Fatalf("causa do qa %q sem %q", roleErr.Err, want)
		}
	}
	if roleErr.Attempt != 1 {
		t.Fatalf("attempt = %d, quer 1", roleErr.Attempt)
	}

	last := lastErrorEvent(t, events)
	if !strings.Contains(last.Err.Error(), "qa falhou na tentativa 1") {
		t.Fatalf("causa final %q sem a falha do qa", last.Err)
	}
}

func lastErrorEvent(t *testing.T, events []Event) Event {
	t.Helper()
	for i := len(events) - 1; i >= 0; i-- {
		if events[i].Kind == EventError {
			return events[i]
		}
	}
	t.Fatalf("nenhum EventError em %+v", events)
	return Event{}
}

func errorEventForRole(t *testing.T, events []Event, role string) Event {
	t.Helper()
	for _, ev := range events {
		if ev.Kind == EventError && ev.Role == role {
			return ev
		}
	}
	t.Fatalf("nenhum EventError do papel %q em %+v", role, events)
	return Event{}
}

func lastStateEvent(t *testing.T, events []Event) Event {
	t.Helper()
	var last Event
	for _, ev := range events {
		if ev.Kind == EventState {
			last = ev
		}
	}
	return last
}

func TestQAPromptAsksToInspectAndTest(t *testing.T) {
	prompt := qaPrompt(state.Task{ID: "t1", Goal: "implementar X"})
	for _, want := range []string{
		"Verifique usando somente: go build, go vet, go test, gofmt -l, ls, cat.",
		"Rode comandos simples, um por vez.",
		"Se um comando for negado, diga no report qual foi e use status: failed.",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("prompt do QA sem %q:\n%s", want, prompt)
		}
	}
}

func TestDevPromptGuidance(t *testing.T) {
	prompt := devPrompt("implementar X", 1, 3, nil, "")
	want := "Comece pelo código. Não explore o ambiente com comandos desnecessários. Se não existir go.mod, crie com `go mod init`."
	if !strings.Contains(prompt, want) {
		t.Fatalf("prompt do Dev sem %q:\n%s", want, prompt)
	}
}

// newReportlessFixture monta um orquestrador cujo QA nunca grava report.md.
func newReportlessFixture(t *testing.T, qa agent.Agent) *Orchestrator {
	t.Helper()
	root := t.TempDir()
	return &Orchestrator{
		Dev: fake.New(fake.Config{
			Replies: []fake.Reply{{Text: "implementado"}},
		}),
		QA:          qa,
		Store:       state.NewFileStore(root),
		Handoff:     handoff.New(root),
		MaxAttempts: 1,
		LogDir:      filepath.Join(root, ".valete", "logs"),
	}
}

func TestRunQAWithoutReportExplainsCause(t *testing.T) {
	qa := fake.New(fake.Config{Replies: []fake.Reply{{Text: "validado"}}})
	o := newReportlessFixture(t, qa)

	ch, err := o.Run(context.Background(), "sem report")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	events := drain(t, ch)

	if got := finalStatus(events); got != state.StatusFailed {
		t.Fatalf("status final = %q, quer %q", got, state.StatusFailed)
	}

	last := lastErrorEvent(t, events)
	msg := last.Err.Error()
	for _, want := range []string{
		"o QA terminou sem gravar report.md",
		".valete/logs",
	} {
		if !strings.Contains(msg, want) {
			t.Fatalf("causa %q sem %q", msg, want)
		}
	}
}

func TestRunQAErrorWithoutReportIncludesBothCauses(t *testing.T) {
	qa := fake.New(fake.Config{
		Replies: []fake.Reply{{Text: "não deveria responder"}},
		FailAt:  1,
	})
	o := newReportlessFixture(t, qa)

	ch, err := o.Run(context.Background(), "qa falha sem report")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	events := drain(t, ch)

	last := lastErrorEvent(t, events)
	msg := last.Err.Error()
	for _, want := range []string{
		"o QA terminou sem gravar report.md",
		"fake: chamada 1",
		"qa falhou na tentativa 1",
		".valete/logs",
	} {
		if !strings.Contains(msg, want) {
			t.Fatalf("causa %q sem %q", msg, want)
		}
	}
	if !errors.Is(errorEventForRole(t, events, "qa").Err, fake.ErrFailure) {
		t.Fatalf("evento do qa perdeu a causa fake.ErrFailure")
	}
}
