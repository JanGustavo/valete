package claude

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jangustavo/valete/internal/agent"
)

// Session IDs das fixtures reais em testdata/.
const (
	okSession     = "24421baf-7638-45aa-a984-997bce8a16bc"
	deniedSession = "a64da7ae-56a2-452a-abf2-b791a03a7265"
)

// fakeRunner substitui o processo real do claude nos testes.
type fakeRunner struct {
	stdout   io.ReadCloser
	stdoutFn func() io.ReadCloser
	wait     WaitFunc
	startErr error

	args  []string
	dir   string
	calls int
}

func (f *fakeRunner) Start(_ context.Context, args []string, workDir string) (io.ReadCloser, WaitFunc, error) {
	f.calls++
	f.args = append([]string(nil), args...)
	f.dir = workDir
	if f.startErr != nil {
		return nil, nil, f.startErr
	}
	wait := f.wait
	if wait == nil {
		wait = func() (int, string, error) { return 0, "", nil }
	}
	stdout := f.stdout
	if f.stdoutFn != nil {
		stdout = f.stdoutFn()
	}
	return stdout, wait, nil
}

func fixture(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("ler fixture %s: %v", name, err)
	}
	return string(raw)
}

func streamRunner(t *testing.T, name string) *fakeRunner {
	t.Helper()
	return &fakeRunner{stdout: io.NopCloser(strings.NewReader(fixture(t, name)))}
}

// newTestAgent cria o adapter com os defaults e o runner informado.
func newTestAgent(runner Runner, mutate ...func(*Config)) *Agent {
	cfg := DefaultConfig()
	cfg.Runner = runner
	for _, m := range mutate {
		m(&cfg)
	}
	return New(cfg)
}

func send(t *testing.T, a *Agent, req agent.Request) []agent.Event {
	t.Helper()
	ch, err := a.Send(context.Background(), req)
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	return collect(t, ch)
}

func collect(t *testing.T, ch <-chan agent.Event) []agent.Event {
	t.Helper()
	deadline := time.After(3 * time.Second)

	var events []agent.Event
	for {
		select {
		case ev, ok := <-ch:
			if !ok {
				return events
			}
			events = append(events, ev)
		case <-deadline:
			t.Fatalf("canal não fechou; eventos: %+v", events)
			return events
		}
	}
}

func countKind(events []agent.Event, kind agent.EventKind) int {
	n := 0
	for _, ev := range events {
		if ev.Kind == kind {
			n++
		}
	}
	return n
}

func concatText(events []agent.Event) string {
	var b strings.Builder
	for _, ev := range events {
		if ev.Kind == agent.EventText {
			b.WriteString(ev.Text)
		}
	}
	return b.String()
}

func lastEvent(t *testing.T, events []agent.Event) agent.Event {
	t.Helper()
	if len(events) == 0 {
		t.Fatal("nenhum evento recebido")
	}
	return events[len(events)-1]
}

func hasArgPair(args []string, flag, value string) bool {
	for i := 0; i+1 < len(args); i++ {
		if args[i] == flag && args[i+1] == value {
			return true
		}
	}
	return false
}

func hasArg(args []string, flag string) bool {
	for _, a := range args {
		if a == flag {
			return true
		}
	}
	return false
}
