package orchestrator

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jangustavo/valete/internal/agent"
	"github.com/jangustavo/valete/internal/state"
)

type permFakeErr struct {
	rules []string
}

func (e permFakeErr) Error() string              { return "permissão negada: " + strings.Join(e.rules, ", ") }
func (e permFakeErr) Permanent() bool            { return true }
func (e permFakeErr) PermissionDenied() bool     { return true }
func (e permFakeErr) AllowSuggestions() []string { return e.rules }

type scriptPermAgent struct {
	name string
	mu   sync.Mutex
	reqs []agent.Request
	fn   func(call int, req agent.Request) <-chan agent.Event
}

func (s *scriptPermAgent) Name() string { return s.name }
func (s *scriptPermAgent) Info(context.Context) (agent.Info, error) {
	return agent.Info{Model: "fake"}, nil
}
func (s *scriptPermAgent) Send(_ context.Context, req agent.Request) (<-chan agent.Event, error) {
	s.mu.Lock()
	idx := len(s.reqs)
	s.reqs = append(s.reqs, req)
	s.mu.Unlock()
	return s.fn(idx, req), nil
}

func TestPermissionGrantResumesDevAndQAOnSameSession(t *testing.T) {
	dev := &scriptPermAgent{
		name: "agy",
		fn: func(call int, req agent.Request) <-chan agent.Event {
			ch := make(chan agent.Event, 5)
			go func() {
				defer close(ch)
				ch <- agent.Event{Kind: agent.EventInit, SessionID: "ses-dev-1"}
				if call == 0 {
					ch <- agent.Event{Kind: agent.EventThinking, Text: "pensando no dev"}
					ch <- agent.Event{Kind: agent.EventError, Err: permFakeErr{rules: []string{"vercel"}}}
					return
				}
				ch <- agent.Event{Kind: agent.EventText, Text: "deploy concluído"}
				ch <- agent.Event{Kind: agent.EventResult, Text: "deploy concluído", Usage: &agent.Usage{Total: 42}}
			}()
			return ch
		},
	}

	f := newFixture(t, dev, nil, 1)
	var qaCalls int
	qaRoot := f.root
	f.o.QA = &scriptPermAgent{
		name: "opencode",
		fn: func(call int, req agent.Request) <-chan agent.Event {
			qaCalls++
			ch := make(chan agent.Event, 4)
			go func() {
				defer close(ch)
				ch <- agent.Event{Kind: agent.EventInit, SessionID: "ses-qa-1"}
				if call == 0 {
					ch <- agent.Event{Kind: agent.EventError, Err: permFakeErr{}}
					return
				}
				_ = writeReport(qaRoot, passedReport)
				ch <- agent.Event{Kind: agent.EventResult, Text: "ok", Usage: &agent.Usage{Total: 15}}
			}()
			return ch
		},
	}

	var granted []string
	f.o.OnPermissionGrant = func(_ context.Context, role string, rules []string, decision PermissionDecision) error {
		granted = append(granted, role+":"+strings.Join(rules, ",")+"="+string(rune('0'+decision)))
		return nil
	}

	eventsCh, err := f.o.Run(context.Background(), "subir deploy")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	var events []Event
	var permRoles []string
	var thinkings []string
	deadline := time.After(3 * time.Second)
loop:
	for {
		select {
		case ev, ok := <-eventsCh:
			if !ok {
				break loop
			}
			events = append(events, ev)
			switch ev.Kind {
			case EventThinking:
				thinkings = append(thinkings, ev.Text)
			case EventPermission:
				permRoles = append(permRoles, ev.Permission.Role)
				if ev.Permission.Role == "dev" {
					ev.Permission.Respond <- PermissionAllowAlways
				} else {
					ev.Permission.Respond <- PermissionAllowAll
				}
			}
		case <-deadline:
			t.Fatal("timeout esperando orquestrador")
		}
	}

	if finalStatus(events) != state.StatusCompleted {
		t.Fatalf("status = %s, quero COMPLETED; events=%+v", finalStatus(events), events)
	}
	if !slices.Equal(permRoles, []string{"dev", "qa"}) {
		t.Fatalf("permRoles = %q, quero [dev qa]", permRoles)
	}
	if len(dev.reqs) != 2 || dev.reqs[1].SessionID != "ses-dev-1" {
		t.Fatalf("dev deveria retomar na mesma sessão: %+v", dev.reqs)
	}
	if !strings.Contains(dev.reqs[1].Prompt, "vercel") {
		t.Fatalf("prompt de continuação sem regra: %q", dev.reqs[1].Prompt)
	}
	if qaCalls != 2 {
		t.Fatalf("qaCalls = %d, quero 2", qaCalls)
	}
	task := onlyTask(t, f.store)
	if task.Attempts != 1 {
		t.Fatalf("Attempts = %d, concessão não deve gastar tentativa", task.Attempts)
	}
	if !slices.Equal(thinkings, []string{"pensando no dev"}) {
		t.Fatalf("EventThinking = %q", thinkings)
	}
	brief := readBrief(t, f.root, task.ID)
	if strings.Contains(brief, "pensando no dev") {
		t.Fatalf("EventThinking não deve vazar para brief.md:\n%s", brief)
	}
	if len(granted) != 2 {
		t.Fatalf("granted = %q", granted)
	}
}

func TestPermissionDenyEndsTaskWithResumeHint(t *testing.T) {
	dev := &scriptPermAgent{
		name: "agy",
		fn: func(int, agent.Request) <-chan agent.Event {
			ch := make(chan agent.Event, 2)
			go func() {
				defer close(ch)
				ch <- agent.Event{Kind: agent.EventInit, SessionID: "s1"}
				ch <- agent.Event{Kind: agent.EventError, Err: permFakeErr{rules: []string{"gh"}}}
			}()
			return ch
		},
	}
	f := newFixture(t, dev, nil, 3)
	f.o.OnPermissionGrant = func(context.Context, string, []string, PermissionDecision) error {
		t.Fatal("OnPermissionGrant não deveria ser chamado em recusa")
		return nil
	}

	eventsCh, err := f.o.Run(context.Background(), "publicar")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	var events []Event
	for ev := range eventsCh {
		events = append(events, ev)
		if ev.Kind == EventPermission {
			ev.Permission.Respond <- PermissionDeny
		}
	}
	if finalStatus(events) != state.StatusFailed {
		t.Fatalf("status = %s, quero FAILED", finalStatus(events))
	}
	var sawResume bool
	for _, ev := range events {
		if ev.Kind == EventError && ev.Err != nil && strings.Contains(ev.Err.Error(), `--allow "gh"`) {
			sawResume = true
		}
	}
	if !sawResume {
		t.Fatalf("erro final sem sugestão de resume: %+v", events)
	}
}
