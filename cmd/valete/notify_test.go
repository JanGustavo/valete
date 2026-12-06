package main

import (
	"context"
	"strings"
	"sync"
	"testing"

	"github.com/jangustavo/valete/internal/agent/fake"
	"github.com/jangustavo/valete/internal/handoff"
	"github.com/jangustavo/valete/internal/notify"
	"github.com/jangustavo/valete/internal/orchestrator"
	"github.com/jangustavo/valete/internal/state"
)

type recordingNotifier struct {
	mu   sync.Mutex
	sent []notify.Notification
}

func (r *recordingNotifier) Notify(_ context.Context, n notify.Notification) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sent = append(r.sent, n)
	return nil
}

func TestNotifierHonorsFlagAndTestDeps(t *testing.T) {
	r := &recordingNotifier{}
	deps := cliDeps{newNotifier: func() notify.Notifier { return r }}
	if deps.notifier(execOptions{}) != notify.Notifier(r) {
		t.Fatal("sem --no-notify deveria usar o notifier das deps")
	}
	if _, ok := deps.notifier(execOptions{noNotify: true}).(notify.Nop); !ok {
		t.Fatal("--no-notify deveria desligar")
	}
	if _, ok := (cliDeps{}).notifier(execOptions{}).(notify.Nop); !ok {
		t.Fatal("deps de teste sem newNotifier nunca devem abrir notificação real")
	}
}

// Tarefa nova aberta pela TUI (tecla i) também avisa ao concluir.
func TestTUITaskStarterNotifiesOnCompletion(t *testing.T) {
	dir := t.TempDir()
	o := &orchestrator.Orchestrator{
		Dev:     fake.New(fake.Config{Replies: []fake.Reply{{Text: "ok"}}}),
		QA:      &fakeQA{Agent: fake.New(fake.Config{Replies: []fake.Reply{{Text: "ok"}}}), root: dir},
		Store:   state.NewFileStore(dir),
		Handoff: handoff.New(dir),
	}
	r := &recordingNotifier{}
	starter := &tuiTaskStarter{o: o, notify: r}
	ch, err := starter.Start(context.Background(), "# Somar dois números")
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	for range ch {
	}
	starter.drainAll(nil)
	if len(r.sent) != 1 || !strings.Contains(r.sent[0].Title, "concluída") || !strings.Contains(r.sent[0].Body, "Somar dois números") {
		t.Fatalf("notificações = %+v", r.sent)
	}
}
