package orchestrator

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/jangustavo/valete/internal/agent"
	"github.com/jangustavo/valete/internal/agent/fake"
	"github.com/jangustavo/valete/internal/handoff"
	"github.com/jangustavo/valete/internal/state"
)

const (
	passedReport = "---\nstatus: passed\n---\nTudo certo.\n"
	failedReport = "---\nstatus: failed\n---\n- bug no parser\n"
)

// devAgent é um FakeAgent que registra os prompts recebidos.
type devAgent struct {
	*fake.Agent

	mu      sync.Mutex
	prompts []string
}

func (d *devAgent) Send(ctx context.Context, req agent.Request) (<-chan agent.Event, error) {
	d.mu.Lock()
	d.prompts = append(d.prompts, req.Prompt)
	d.mu.Unlock()
	return d.Agent.Send(ctx, req)
}

func (d *devAgent) promptAt(i int) string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.prompts[i]
}

func (d *devAgent) calls() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return len(d.prompts)
}

// qaAgent é um FakeAgent que grava report.md na tarefa antes de responder,
// simulando o QA real escrevendo o arquivo de handoff.
type qaAgent struct {
	*fake.Agent

	root    string
	reports []string

	mu    sync.Mutex
	calls int
}

func (q *qaAgent) Send(ctx context.Context, req agent.Request) (<-chan agent.Event, error) {
	q.mu.Lock()
	idx := q.calls
	q.calls++
	q.mu.Unlock()

	if err := writeReport(q.root, q.reportAt(idx)); err != nil {
		return nil, err
	}
	return q.Agent.Send(ctx, req)
}

func (q *qaAgent) reportAt(idx int) string {
	if len(q.reports) == 0 {
		return passedReport
	}
	if idx >= len(q.reports) {
		idx = len(q.reports) - 1
	}
	return q.reports[idx]
}

func (q *qaAgent) callCount() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.calls
}

func writeReport(root, content string) error {
	matches, err := filepath.Glob(filepath.Join(root, ".valete", "tasks", "*"))
	if err != nil {
		return err
	}
	if len(matches) == 0 {
		return errors.New("nenhum diretório de tarefa para gravar report.md")
	}
	return os.WriteFile(filepath.Join(matches[0], "report.md"), []byte(content), 0o644)
}

type fixture struct {
	o     *Orchestrator
	store *state.FileStore
	root  string
	qa    *qaAgent
}

func newFixture(t *testing.T, dev agent.Agent, reports []string, maxAttempts int) *fixture {
	t.Helper()
	root := t.TempDir()
	store := state.NewFileStore(root)
	qa := &qaAgent{
		Agent:   fake.New(fake.Config{Replies: []fake.Reply{{Text: "validado"}}}),
		root:    root,
		reports: reports,
	}
	return &fixture{
		o: &Orchestrator{
			Dev:         dev,
			QA:          qa,
			Store:       store,
			Handoff:     handoff.New(root),
			MaxAttempts: maxAttempts,
		},
		store: store,
		root:  root,
		qa:    qa,
	}
}

func drain(t *testing.T, ch <-chan Event) []Event {
	t.Helper()
	deadline := time.After(3 * time.Second)

	var events []Event
	for {
		select {
		case ev, ok := <-ch:
			if !ok {
				return events
			}
			events = append(events, ev)
		case <-deadline:
			t.Fatalf("orquestrador não terminou; eventos: %+v", events)
			return events
		}
	}
}

func onlyTask(t *testing.T, store state.Store) state.Task {
	t.Helper()
	tasks, err := store.List(context.Background())
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(tasks) != 1 {
		t.Fatalf("tarefas = %d, quer 1", len(tasks))
	}
	return tasks[0]
}

func countKind(events []Event, kind EventKind) int {
	n := 0
	for _, ev := range events {
		if ev.Kind == kind {
			n++
		}
	}
	return n
}

func finalStatus(events []Event) state.Status {
	var status state.Status
	for _, ev := range events {
		if ev.Kind == EventState {
			status = ev.Status
		}
	}
	return status
}

func hasError(events []Event, target error) bool {
	for _, ev := range events {
		if ev.Kind == EventError && errors.Is(ev.Err, target) {
			return true
		}
	}
	return false
}

func readBrief(t *testing.T, root, taskID string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(root, ".valete", "tasks", taskID, "brief.md"))
	if err != nil {
		t.Fatalf("ler brief: %v", err)
	}
	return string(raw)
}
