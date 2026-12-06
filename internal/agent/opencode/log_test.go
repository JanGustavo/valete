package opencode

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jangustavo/valete/internal/agent"
)

func TestTurnLogWritesAndRedacts(t *testing.T) {
	logDir := t.TempDir()
	a := newTestAgent(&fakeRunner{
		stdout: fixture(t, "stream_ok.ndjson"),
		stderr: "aviso teste\n",
	}, func(c *Config) {
		c.LogDir = logDir
		c.Role = "dev"
	})

	ch, err := a.Send(context.Background(), agent.Request{Prompt: "oi"})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	collectEvents(t, ch)

	entries, err := os.ReadDir(logDir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("esperava 1 arquivo de log, obtive %d (err=%v)", len(entries), err)
	}
	content, err := os.ReadFile(filepath.Join(logDir, entries[0].Name()))
	if err != nil {
		t.Fatalf("ler log: %v", err)
	}
	text := string(content)
	if !strings.Contains(text, "== args ==") || !strings.Contains(text, "step_finish") || !strings.Contains(text, "aviso teste") {
		t.Fatalf("conteúdo do log incompleto:\n%s", text)
	}
	if got := formatArgs([]string{"run", "--api-key", "segredo", "--token=abc"}); strings.Contains(got, "segredo") || strings.Contains(got, "abc") {
		t.Fatalf("formatArgs vazou segredo: %s", got)
	}
	if got := logRole(""); got != "opencode" {
		t.Fatalf("logRole('') = %q, quero opencode", got)
	}
}
