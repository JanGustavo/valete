package agy

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jangustavo/valete/internal/agent"
)

func logFiles(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ler diretório de log: %v", err)
	}
	var names []string
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".log") {
			names = append(names, entry.Name())
		}
	}
	return names
}

func readLog(t *testing.T, dir, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatalf("ler log %s: %v", name, err)
	}
	return string(raw)
}

func TestSendWritesTurnLog(t *testing.T) {
	dir := t.TempDir()
	runner := &fakeRunner{
		stdout: io.NopCloser(strings.NewReader(fixture(t, "stream_ok.ndjson"))),
		wait:   func() (int, string, error) { return 0, "stderr do turno", nil },
	}
	a := &Agent{runner: runner, role: "dev", logDir: dir, model: "gemini-4-hydrogen-low"}

	ch, err := a.Send(context.Background(), agent.Request{Prompt: "consertar parser"})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	collect(t, ch)

	names := logFiles(t, dir)
	if len(names) != 1 {
		t.Fatalf("logs = %v, quer 1 arquivo", names)
	}
	if !strings.HasPrefix(names[0], "dev-") {
		t.Fatalf("nome do log = %q, quer prefixo dev-", names[0])
	}

	content := readLog(t, dir, names[0])
	for _, want := range []string{
		"== args ==",
		"-p consertar parser",
		"--model gemini-4-hydrogen-low",
		"== eventos ==",
		`"event":"init"`,
		`"event":"step_update"`,
		`"event":"result"`,
		"== stderr (exit 0) ==",
		"stderr do turno",
	} {
		if !strings.Contains(content, want) {
			t.Fatalf("log sem %q:\n%s", want, content)
		}
	}
}

func TestSendWritesOneLogPerTurn(t *testing.T) {
	dir := t.TempDir()
	content := fixture(t, "stream_ok.ndjson")
	runner := &fakeRunner{stdoutFn: func() io.ReadCloser {
		return io.NopCloser(strings.NewReader(content))
	}}
	a := &Agent{runner: runner, role: "qa", logDir: dir}

	for i := 0; i < 2; i++ {
		ch, err := a.Send(context.Background(), agent.Request{Prompt: "validar"})
		if err != nil {
			t.Fatalf("Send %d: %v", i+1, err)
		}
		collect(t, ch)
	}

	names := logFiles(t, dir)
	if len(names) != 2 {
		t.Fatalf("logs = %v, quer 2 arquivos", names)
	}
	joined := strings.Join(names, "\n")
	for _, suffix := range []string{"-001.log", "-002.log"} {
		if !strings.Contains(joined, suffix) {
			t.Fatalf("logs %v sem o turno %s", names, suffix)
		}
	}
	for _, name := range names {
		if !strings.HasPrefix(name, "qa-") {
			t.Fatalf("log %q sem o papel qa", name)
		}
	}
}

func TestSendRelativeLogDirUsesWorkDir(t *testing.T) {
	workDir := t.TempDir()
	a := &Agent{
		runner:  streamRunner(t, "stream_ok.ndjson"),
		role:    "dev",
		workDir: workDir,
		logDir:  filepath.Join(".valete", "logs"),
	}

	ch, err := a.Send(context.Background(), agent.Request{Prompt: "oi"})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	collect(t, ch)

	names := logFiles(t, filepath.Join(workDir, ".valete", "logs"))
	if len(names) != 1 {
		t.Fatalf("logs = %v, quer 1 arquivo no workdir", names)
	}
}

func TestSendWithoutLogDirWritesNothing(t *testing.T) {
	dir := t.TempDir()
	a := &Agent{runner: streamRunner(t, "stream_ok.ndjson"), logDir: ""}

	ch, err := a.Send(context.Background(), agent.Request{Prompt: "oi"})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	collect(t, ch)

	if names := logFiles(t, dir); len(names) != 0 {
		t.Fatalf("logs = %v, quer nenhum", names)
	}
}

func TestFormatArgsRedactsSensitiveFlags(t *testing.T) {
	got := formatArgs([]string{"-p", "tarefa", "--token", "segredo1", "--api-key=segredo2", "--model", "m"})
	for _, secret := range []string{"segredo1", "segredo2"} {
		if strings.Contains(got, secret) {
			t.Fatalf("args vazaram o segredo %q: %q", secret, got)
		}
	}
	if !strings.Contains(got, "--token <redacted>") || !strings.Contains(got, "--api-key=<redacted>") {
		t.Fatalf("args sem máscara: %q", got)
	}
	if !strings.Contains(got, "-p tarefa") {
		t.Fatalf("args perderam o prompt: %q", got)
	}
}

func TestLogPermissions0600AndPrune(t *testing.T) {
	dir := t.TempDir()
	a := &Agent{runner: streamRunner(t, "stream_ok.ndjson"), role: "dev", logDir: dir}
	ch, err := a.Send(context.Background(), agent.Request{Prompt: "oi"})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	collect(t, ch)

	names := logFiles(t, dir)
	info, err := os.Stat(filepath.Join(dir, names[0]))
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("permissão do log = %o, quer 0600", perm)
	}

	// Cria 3 logs extras e valida poda mantendo os 2 mais recentes.
	for _, extra := range []string{"a.log", "b.log", "c.log"} {
		if err := os.WriteFile(filepath.Join(dir, extra), []byte("x\n"), 0o600); err != nil {
			t.Fatalf("WriteFile: %v", err)
		}
	}
	pruneOldLogs(dir, 2)
	if got := len(logFiles(t, dir)); got != 2 {
		t.Fatalf("após pruneOldLogs(2) restaram %d arquivos, quer 2", got)
	}
}

func TestLogRoleSanitizes(t *testing.T) {
	if got := logRole(""); got != "agy" {
		t.Fatalf("logRole vazio = %q", got)
	}
	if got := logRole("dev/qa"); got != "dev-qa" {
		t.Fatalf("logRole = %q, quer dev-qa", got)
	}
}
