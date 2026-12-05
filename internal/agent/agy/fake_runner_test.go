package agy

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

// fakeRunner substitui o processo real do agy nos testes.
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
