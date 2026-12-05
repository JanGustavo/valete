package orchestrator

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/jangustavo/valete/internal/agent"
	"github.com/jangustavo/valete/internal/agent/fake"
	"github.com/jangustavo/valete/internal/handoff"
	"github.com/jangustavo/valete/internal/state"
)

type permErr struct{ msg string }

func (e permErr) Error() string   { return e.msg }
func (e permErr) Permanent() bool { return true }

type missingConvErr struct{ msg string }

func (e missingConvErr) Error() string              { return e.msg }
func (e missingConvErr) ConversationNotFound() bool { return true }

type scriptedAgent struct {
	name string
	mu   sync.Mutex
	reqs []agent.Request
	fn   func(call int, req agent.Request) []agent.Event
}

func (a *scriptedAgent) Name() string { return a.name }
func (a *scriptedAgent) Info(context.Context) (agent.Info, error) {
	return agent.Info{}, nil
}
func (a *scriptedAgent) Send(ctx context.Context, req agent.Request) (<-chan agent.Event, error) {
	a.mu.Lock()
	a.reqs = append(a.reqs, req)
	call := len(a.reqs)
	a.mu.Unlock()

	evs := a.fn(call, req)
	ch := make(chan agent.Event, len(evs))
	for _, ev := range evs {
		ch <- ev
	}
	close(ch)
	return ch, nil
}

func TestPermanentErrorStopsImmediately(t *testing.T) {
	root := t.TempDir()
	store := state.NewFileStore(root)
	dev := &scriptedAgent{
		name: "dev",
		fn: func(call int, req agent.Request) []agent.Event {
			return []agent.Event{
				{Kind: agent.EventInit, SessionID: "dev-sess-1"},
				{Kind: agent.EventError, Err: permErr{msg: "permissão negada"}},
			}
		},
	}
	qa := fake.New(fake.Config{})
	o := &Orchestrator{
		Dev:         dev,
		QA:          qa,
		Store:       store,
		Handoff:     handoff.New(root),
		MaxAttempts: 5,
	}

	ch, err := o.Run(context.Background(), "parar cedo")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	events := drain(t, ch)

	if got := finalStatus(events); got != state.StatusFailed {
		t.Fatalf("status = %q, quer FAILED", got)
	}
	if len(dev.reqs) != 1 {
		t.Fatalf("chamadas dev = %d, quer 1 (sem retry para erro permanente)", len(dev.reqs))
	}
	task := onlyTask(t, store)
	if task.DevSession != "dev-sess-1" {
		t.Fatalf("DevSession = %q, quer dev-sess-1 preservado mesmo após erro", task.DevSession)
	}
}

func TestConversationNotFoundClearsStaleSession(t *testing.T) {
	root := t.TempDir()
	store := state.NewFileStore(root)
	dev := &scriptedAgent{
		name: "dev",
		fn: func(call int, req agent.Request) []agent.Event {
			if call == 1 {
				return []agent.Event{
					{Kind: agent.EventInit, SessionID: "stale-id"},
					{Kind: agent.EventResult, Text: "v1"},
				}
			}
			if call == 2 {
				return []agent.Event{
					{Kind: agent.EventInit, SessionID: "stale-id"},
					{Kind: agent.EventError, Err: missingConvErr{msg: "sumiu"}},
				}
			}
			return []agent.Event{
				{Kind: agent.EventInit, SessionID: "fresh-id"},
				{Kind: agent.EventResult, Text: "v3"},
			}
		},
	}
	f := newFixture(t, dev, []string{failedReport, passedReport}, 3)
	_ = store

	ch, err := f.o.Run(context.Background(), "recuperar sessao")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	events := drain(t, ch)

	if got := finalStatus(events); got != state.StatusCompleted {
		t.Fatalf("status = %q, quer COMPLETED", got)
	}
	if dev.reqs[1].SessionID != "stale-id" {
		t.Fatalf("chamada 2 SessionID = %q, quer stale-id", dev.reqs[1].SessionID)
	}
	if dev.reqs[2].SessionID != "" {
		t.Fatalf("chamada 3 SessionID = %q, quer vazio após ConversationNotFound", dev.reqs[2].SessionID)
	}
}

func TestBriefIncludesDiffAndPreviousProblems(t *testing.T) {
	dev := &devAgent{Agent: fake.New(fake.Config{
		Replies: []fake.Reply{{Text: "v1"}, {Text: "v2"}},
	})}
	f := newFixture(t, dev, []string{failedReport, passedReport}, 2)
	f.o.DiffSnapshot = func(context.Context) string {
		return "M parser.go"
	}

	ch, err := f.o.Run(context.Background(), "enriquecer brief")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	drain(t, ch)

	task := onlyTask(t, f.store)
	brief := readBrief(t, f.root, task.ID)
	for _, want := range []string{
		"## Problemas anteriores sendo corrigidos",
		"bug no parser",
		"## Resumo do Dev",
		"v2",
		"## Mudanças detectadas no workspace",
		"M parser.go",
	} {
		if !strings.Contains(brief, want) {
			t.Fatalf("brief sem %q:\n%s", want, brief)
		}
	}
}

func TestResumeReusesSessionsAndReportProblems(t *testing.T) {
	root := t.TempDir()
	store := state.NewFileStore(root)
	h := handoff.New(root)

	failedTask := state.Task{
		ID:         "task-resume-1",
		Goal:       "corrigir bug",
		Status:     state.StatusFailed,
		Attempts:   1,
		DevSession: "dev-orig",
		QASession:  "qa-orig",
	}
	if err := store.Save(context.Background(), failedTask); err != nil {
		t.Fatalf("Save: %v", err)
	}
	reportDir := filepath.Join(root, ".valete", "tasks", failedTask.ID)
	if err := os.MkdirAll(reportDir, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(filepath.Join(reportDir, "report.md"), []byte("---\nstatus: failed\n---\n- erro pendente\n"), 0o644); err != nil {
		t.Fatalf("WriteFile report: %v", err)
	}

	dev := &devAgent{Agent: fake.New(fake.Config{Replies: []fake.Reply{{Text: "corrigido"}}})}
	qa := &qaAgent{
		Agent:   fake.New(fake.Config{Replies: []fake.Reply{{Text: "ok"}}}),
		root:    root,
		reports: []string{passedReport},
	}
	o := &Orchestrator{
		Dev:         dev,
		QA:          qa,
		Store:       store,
		Handoff:     h,
		MaxAttempts: 2,
	}

	ch, err := o.Resume(context.Background(), failedTask.ID)
	if err != nil {
		t.Fatalf("Resume: %v", err)
	}
	events := drain(t, ch)

	if got := finalStatus(events); got != state.StatusCompleted {
		t.Fatalf("status = %q, quer COMPLETED", got)
	}
	if !strings.Contains(dev.promptAt(0), "erro pendente") {
		t.Fatalf("prompt do Dev no resume sem o problema do report anterior: %q", dev.promptAt(0))
	}
	gotTask, err := store.Get(context.Background(), failedTask.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if gotTask.Attempts != 2 {
		t.Fatalf("Attempts = %d, quer 2", gotTask.Attempts)
	}
	if gotTask.DevSession != "dev-orig" || gotTask.QASession != "qa-orig" {
		t.Fatalf("sessões não preservadas: %+v", gotTask)
	}
}

func TestExhaustedErrorUnwrapsCause(t *testing.T) {
	root := t.TempDir()
	qa := &qaAgent{
		Agent: fake.New(fake.Config{Replies: []fake.Reply{{Text: "x"}}, FailAt: 1}),
		root:  root,
	}
	o := &Orchestrator{
		Dev:         fake.New(fake.Config{Replies: []fake.Reply{{Text: "ok"}}}),
		QA:          qa,
		Store:       state.NewFileStore(root),
		Handoff:     handoff.New(root),
		MaxAttempts: 1,
	}
	ch, err := o.Run(context.Background(), "preservar erro")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	events := drain(t, ch)
	last := lastErrorEvent(t, events)
	if !errors.Is(last.Err, fake.ErrFailure) {
		t.Fatalf("errors.Is(%v, fake.ErrFailure) = false", last.Err)
	}
}

func TestGitDiffSnapshot(t *testing.T) {
	// Diretório sem git devolve vazio sem erro.
	if got := GitDiffSnapshot(t.TempDir())(context.Background()); got != "" {
		t.Fatalf("diretório não-git devolveu %q", got)
	}

	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git não disponível")
	}
	repo := t.TempDir()
	for _, args := range [][]string{
		{"init"},
		{"config", "user.email", "test@example.com"},
		{"config", "user.name", "Test"},
	} {
		cmd := exec.Command("git", args...)
		cmd.Dir = repo
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	file := filepath.Join(repo, "a.txt")
	if err := os.WriteFile(file, []byte("um\n"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	for _, args := range [][]string{{"add", "a.txt"}, {"commit", "-m", "init"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = repo
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	if err := os.WriteFile(file, []byte("dois\n"), 0o644); err != nil {
		t.Fatalf("WriteFile mod: %v", err)
	}

	snap := GitDiffSnapshot(repo)(context.Background())
	if !strings.Contains(snap, "a.txt") || !strings.Contains(snap, "+dois") {
		t.Fatalf("snapshot inesperado:\n%s", snap)
	}
}
