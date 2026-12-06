package opencode

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/jangustavo/valete/internal/agent"
)

type recordedCall struct {
	args    []string
	workDir string
	env     []string
}

type fakeRunner struct {
	mu       sync.Mutex
	calls    []recordedCall
	version  string
	stdout   string
	stdoutFn func(args []string) io.ReadCloser
	stderr   string
	exitCode int
	startErr error
	waitErr  error
	waitHook func(ctx context.Context)
}

func (f *fakeRunner) Start(ctx context.Context, args []string, workDir string, env []string) (io.ReadCloser, WaitFunc, error) {
	f.mu.Lock()
	f.calls = append(f.calls, recordedCall{
		args:    append([]string(nil), args...),
		workDir: workDir,
		env:     append([]string(nil), env...),
	})
	startErr := f.startErr
	ver := f.version
	stdoutText := f.stdout
	stdoutFn := f.stdoutFn
	stderr := f.stderr
	exitCode := f.exitCode
	waitErr := f.waitErr
	waitHook := f.waitHook
	f.mu.Unlock()

	if startErr != nil {
		return nil, nil, startErr
	}
	if len(args) == 1 && args[0] == "--version" {
		if ver == "" {
			ver = "opencode v2.4.5\n"
		}
		return io.NopCloser(strings.NewReader(ver)), func() (int, string, error) {
			return 0, "", nil
		}, nil
	}

	var rc io.ReadCloser
	if stdoutFn != nil {
		rc = stdoutFn(args)
	} else {
		rc = io.NopCloser(strings.NewReader(stdoutText))
	}
	wait := func() (int, string, error) {
		if waitHook != nil {
			waitHook(ctx)
		}
		return exitCode, stderr, waitErr
	}
	return rc, wait, nil
}

func (f *fakeRunner) lastCall() recordedCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.calls) == 0 {
		return recordedCall{}
	}
	return f.calls[len(f.calls)-1]
}

func (f *fakeRunner) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.calls)
}

func fixture(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("ler fixture %s: %v", name, err)
	}
	return string(raw)
}

func newTestAgent(r Runner, opts ...func(*Config)) *Agent {
	cfg := DefaultConfig()
	cfg.Runner = r
	cfg.MajorVersion = 2
	for _, fn := range opts {
		fn(&cfg)
	}
	return New(cfg)
}

func collectEvents(t *testing.T, ch <-chan agent.Event) []agent.Event {
	t.Helper()
	var events []agent.Event
	for ev := range ch {
		events = append(events, ev)
	}
	return events
}
