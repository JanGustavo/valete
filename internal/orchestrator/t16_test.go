package orchestrator

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jangustavo/valete/internal/agent"
	"github.com/jangustavo/valete/internal/agent/fake"
	"github.com/jangustavo/valete/internal/handoff"
	"github.com/jangustavo/valete/internal/state"
)

type deniedErr struct {
	msg         string
	suggestions []string
}

func (e deniedErr) Error() string              { return e.msg }
func (e deniedErr) Permanent() bool            { return true }
func (e deniedErr) PermissionDenied() bool     { return true }
func (e deniedErr) AllowSuggestions() []string { return e.suggestions }

func initGitRepo(t *testing.T, repo string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git não disponível")
	}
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
}

func runGitTest(t *testing.T, repo string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = repo
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func TestGitDiffSnapshotExcludesSensitiveFilesInBrief(t *testing.T) {
	repo := t.TempDir()
	initGitRepo(t, repo)

	if err := os.MkdirAll(filepath.Join(repo, "sub"), 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	files := map[string]string{
		"main.go":          "package main\n",
		".env":             "API_KEY=inicial\n",
		"sub/.env.local":   "NESTED=inicial\n",
		"sub/cert.pem":     "CERT_OLD\n",
		"server.key":       "KEY_OLD\n",
		"keystore.p12":     "P12_OLD\n",
		"id_rsa":           "RSA_OLD\n",
		"id_ed25519":       "ED_OLD\n",
		"credentials.json": "CRED_OLD\n",
		"sub/secrets.yaml": "SEC_OLD\n",
	}
	for rel, content := range files {
		if err := os.WriteFile(filepath.Join(repo, rel), []byte(content), 0o644); err != nil {
			t.Fatalf("WriteFile %s: %v", rel, err)
		}
	}
	runGitTest(t, repo, "add", "-A")
	runGitTest(t, repo, "commit", "-m", "init")

	// Altera arquivos rastreados (incluindo .env) e adiciona não rastreados sensíveis.
	if err := os.WriteFile(filepath.Join(repo, "main.go"), []byte("package main\nfunc ok() {}\n"), 0o644); err != nil {
		t.Fatalf("WriteFile main.go: %v", err)
	}
	secrets := map[string]string{
		".env":               "API_KEY=SEGREDO_VAZADO\n",
		"sub/.env.local":     "NESTED=SEGREDO_SUB\n",
		"sub/cert.pem":       "SEGREDO_PEM\n",
		"server.key":         "SEGREDO_KEY\n",
		"keystore.p12":       "SEGREDO_P12\n",
		"id_rsa":             "SEGREDO_RSA\n",
		"id_ed25519":         "SEGREDO_ED\n",
		"credentials.json":   "SEGREDO_CRED\n",
		"sub/secrets.yaml":   "SEGREDO_YAML\n",
		"id_rsa.pub":         "SEGREDO_PUB\n",
		".env.production":    "PROD_SECRET=123\n",
		"sub/credentials.db": "DB_SECRET=456\n",
	}
	for rel, content := range secrets {
		if err := os.WriteFile(filepath.Join(repo, rel), []byte(content), 0o644); err != nil {
			t.Fatalf("WriteFile %s: %v", rel, err)
		}
	}

	dev := fake.New(fake.Config{Replies: []fake.Reply{{Text: "alterado"}}})
	qa := &qaAgent{
		Agent:   fake.New(fake.Config{Replies: []fake.Reply{{Text: "ok"}}}),
		root:    repo,
		reports: []string{passedReport},
	}
	o := &Orchestrator{
		Dev:          dev,
		QA:           qa,
		Store:        state.NewFileStore(repo),
		Handoff:      handoff.New(repo),
		MaxAttempts:  1,
		DiffSnapshot: GitDiffSnapshot(repo),
	}

	ch, err := o.Run(context.Background(), "não vazar segredos")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	drain(t, ch)

	task := onlyTask(t, o.Store)
	brief := readBrief(t, repo, task.ID)
	if !strings.Contains(brief, "main.go") {
		t.Fatalf("brief deveria incluir main.go:\n%s", brief)
	}
	for _, forbidden := range []string{
		".env", "SEGREDO_", "PROD_SECRET", "DB_SECRET",
		"cert.pem", "server.key", "keystore.p12",
		"id_rsa", "id_ed25519", "credentials", "secrets",
	} {
		if strings.Contains(brief, forbidden) {
			t.Fatalf("brief vazou conteúdo/nome sensível %q:\n%s", forbidden, brief)
		}
	}
}

func TestGitDiffSnapshotTruncatesAt20KB(t *testing.T) {
	repo := t.TempDir()
	initGitRepo(t, repo)

	file := filepath.Join(repo, "big.txt")
	if err := os.WriteFile(file, []byte("inicio\n"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	runGitTest(t, repo, "add", "big.txt")
	runGitTest(t, repo, "commit", "-m", "init")

	bigBody := strings.Repeat("linha longa de codigo para ultrapassar vinte kilobytes\n", 500)
	if err := os.WriteFile(file, []byte(bigBody), 0o644); err != nil {
		t.Fatalf("WriteFile big: %v", err)
	}

	snap := GitDiffSnapshot(repo)(context.Background())
	if !strings.Contains(snap, "snapshot truncado") {
		t.Fatalf("snapshot grande não trouxe aviso de truncamento (len=%d)", len(snap))
	}
	if len(snap) > maxSnapshotBytes+256 {
		t.Fatalf("snapshot excedeu muito o limite de 20 KB: len=%d", len(snap))
	}
}

func TestPermissionDeniedSuggestsResumeWithAllow(t *testing.T) {
	root := t.TempDir()
	store := state.NewFileStore(root)
	qa := &scriptedAgent{
		name: "qa",
		fn: func(int, agent.Request) []agent.Event {
			return []agent.Event{
				{Kind: agent.EventInit, SessionID: "qa-1"},
				{Kind: agent.EventError, Err: deniedErr{
					msg:         `agy: permissão negada: comando negado: go mod tidy`,
					suggestions: []string{"go mod tidy"},
				}},
			}
		},
	}
	o := &Orchestrator{
		Dev:         fake.New(fake.Config{Replies: []fake.Reply{{Text: "feito"}}}),
		QA:          qa,
		Store:       store,
		Handoff:     handoff.New(root),
		MaxAttempts: 3,
	}

	ch, err := o.Run(context.Background(), "sugerir resume")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	events := drain(t, ch)
	task := onlyTask(t, store)

	last := lastErrorEvent(t, events)
	msg := last.Err.Error()
	wantResume := "valete resume " + task.ID + ` --allow "go mod tidy"`
	if !strings.Contains(msg, wantResume) {
		t.Fatalf("erro final sem sugestão de resume:\n%s\nquer: %s", msg, wantResume)
	}
	if !strings.Contains(task.LastError, wantResume) {
		t.Fatalf("task.LastError sem sugestão de resume: %q", task.LastError)
	}
}
