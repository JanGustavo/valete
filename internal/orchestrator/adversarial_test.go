package orchestrator

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jangustavo/valete/internal/agent"
	"github.com/jangustavo/valete/internal/agent/fake"
	"github.com/jangustavo/valete/internal/handoff"
	"github.com/jangustavo/valete/internal/state"
)

func TestResumeAfterDevFailureAndCtrlCAndMissingSession(t *testing.T) {
	t.Run("retoma_apos_falha_no_dev_mantendo_last_error", func(t *testing.T) {
		root := t.TempDir()
		store := state.NewFileStore(root)
		h := handoff.New(root)

		// Simula tentativa 1 reprovada pelo QA e tentativa 2 interrompida no Dev.
		taskDir := filepath.Join(root, ".valete", "tasks", "t-dev-fail")
		if err := os.MkdirAll(taskDir, 0o755); err != nil {
			t.Fatalf("MkdirAll: %v", err)
		}
		if err := os.WriteFile(filepath.Join(taskDir, "report.md"), []byte("---\nstatus: failed\n---\n- faltou teste\n"), 0o644); err != nil {
			t.Fatalf("WriteFile: %v", err)
		}
		if err := store.Save(context.Background(), state.Task{
			ID:         "t-dev-fail",
			Goal:       "mesmo objetivo",
			Status:     state.StatusFailed,
			Attempts:   2,
			DevSession: "sessao-expirada",
			QASession:  "qa-sess",
			LastError:  "orchestrator: dev falhou na tentativa 2: timeout",
		}); err != nil {
			t.Fatalf("Save: %v", err)
		}

		var seenSessions []string
		dev := &scriptedAgent{
			name: "dev",
			fn: func(call int, req agent.Request) []agent.Event {
				seenSessions = append(seenSessions, req.SessionID)
				if call == 1 {
					if !strings.Contains(req.Prompt, "faltou teste") || !strings.Contains(req.Prompt, "timeout") {
						t.Errorf("prompt 1 no resume perdeu contexto: %q", req.Prompt)
					}
					return []agent.Event{
						{Kind: agent.EventInit, SessionID: req.SessionID},
						{Kind: agent.EventError, Err: missingConvErr{msg: "conversa expirada"}},
					}
				}
				if !strings.Contains(req.Prompt, "faltou teste") || !strings.Contains(req.Prompt, "conversa expirada") {
					t.Errorf("prompt 2 no resume perdeu contexto: %q", req.Prompt)
				}
				return []agent.Event{
					{Kind: agent.EventInit, SessionID: "nova-sessao"},
					{Kind: agent.EventResult, Text: "corrigido"},
				}
			},
		}
		qa := &qaAgent{
			Agent:   fake.New(fake.Config{Replies: []fake.Reply{{Text: "ok"}}}),
			root:    root,
			reports: []string{passedReport},
		}
		o := &Orchestrator{Dev: dev, QA: qa, Store: store, Handoff: h, MaxAttempts: 2}

		ch, err := o.Resume(context.Background(), "t-dev-fail")
		if err != nil {
			t.Fatalf("Resume: %v", err)
		}
		events := drain(t, ch)
		if got := finalStatus(events); got != state.StatusCompleted {
			t.Fatalf("status = %q, quer COMPLETED", got)
		}
		if len(seenSessions) != 2 || seenSessions[0] != "sessao-expirada" || seenSessions[1] != "" {
			t.Fatalf("seenSessions = %#v, quer [sessao-expirada, \"\"]", seenSessions)
		}
	})

	t.Run("retoma_apos_ctrl_c_e_duas_tarefas_mesmo_objetivo", func(t *testing.T) {
		root := t.TempDir()
		store := state.NewFileStore(root)
		h := handoff.New(root)

		o := &Orchestrator{
			Dev:         fake.New(fake.Config{Replies: []fake.Reply{{Text: "ok"}}, Delay: 50 * time.Millisecond}),
			QA:          &qaAgent{Agent: fake.New(fake.Config{}), root: root, reports: []string{passedReport}},
			Store:       store,
			Handoff:     h,
			MaxAttempts: 1,
		}

		ctx, cancel := context.WithCancel(context.Background())
		ch1, err := o.Run(ctx, "objetivo repetido")
		if err != nil {
			t.Fatalf("Run 1: %v", err)
		}
		<-ch1
		cancel()
		drain(t, ch1)

		// Segunda tarefa com exatamente o mesmo objetivo não pode colidir de ID.
		o.Dev = fake.New(fake.Config{Replies: []fake.Reply{{Text: "ok2"}}})
		ch2, err := o.Run(context.Background(), "objetivo repetido")
		if err != nil {
			t.Fatalf("Run 2: %v", err)
		}
		drain(t, ch2)

		tasks, err := store.List(context.Background())
		if err != nil {
			t.Fatalf("List: %v", err)
		}
		if len(tasks) != 2 || tasks[0].ID == tasks[1].ID {
			t.Fatalf("tarefas com mesmo objetivo colidiram: %+v", tasks)
		}
	})
}

func TestResumeCorruptedStateErrors(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, ".valete", "state.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(path, []byte("{corrompido"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	o := &Orchestrator{
		Dev:     fake.New(fake.Config{}),
		QA:      fake.New(fake.Config{}),
		Store:   state.NewFileStore(root),
		Handoff: handoff.New(root),
	}
	if _, err := o.Resume(context.Background(), "t1"); err == nil {
		t.Fatal("Resume com state.json corrompido deveria falhar")
	}
}
