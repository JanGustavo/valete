package orchestrator

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jangustavo/valete/internal/agent"
	"github.com/jangustavo/valete/internal/agent/fake"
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
