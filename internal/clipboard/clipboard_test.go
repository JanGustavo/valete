package clipboard

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"
)

type mockRunner struct {
	available map[string]bool
	fail      map[string]error
	calls     []string
	stdin     string
}

func (m *mockRunner) LookPath(file string) (string, error) {
	if m.available[file] {
		return "/usr/bin/" + file, nil
	}
	return "", errors.New("not found")
}

func (m *mockRunner) Run(ctx context.Context, name string, args []string, stdin string) error {
	m.calls = append(m.calls, name)
	m.stdin = stdin
	if err := m.fail[name]; err != nil {
		return err
	}
	return nil
}

func TestCopyPrefersOSC52OnTTY(t *testing.T) {
	var tty bytes.Buffer
	runner := &mockRunner{available: map[string]bool{"wl-copy": true}}
	c := New(Env{
		GOOS:           "linux",
		WaylandDisplay: "wayland-1",
		IsTTY:          true,
		TTYWriter:      &tty,
	}, runner)

	method, err := c.Copy(context.Background(), "olá valete")
	if err != nil {
		t.Fatalf("Copy: %v", err)
	}
	if method != "osc52" {
		t.Fatalf("method = %q, quer osc52", method)
	}
	want := "\x1b]52;c;" + base64.StdEncoding.EncodeToString([]byte("olá valete")) + "\x07"
	if tty.String() != want {
		t.Fatalf("osc52 = %q, quer %q", tty.String(), want)
	}
	if len(runner.calls) != 0 {
		t.Fatalf("fallback executado indevidamente: %v", runner.calls)
	}
}

func TestCopyOSC52WrapsTmux(t *testing.T) {
	var tty bytes.Buffer
	c := New(Env{IsTTY: true, TMUX: "/tmp/tmux-1000/default", TTYWriter: &tty}, &mockRunner{})

	method, err := c.Copy(context.Background(), "abc")
	if err != nil {
		t.Fatalf("Copy: %v", err)
	}
	if method != "osc52" {
		t.Fatalf("method = %q, quer osc52", method)
	}
	if !strings.HasPrefix(tty.String(), "\x1bPtmux;\x1b\x1b]52;c;") || !strings.HasSuffix(tty.String(), "\x1b\\") {
		t.Fatalf("tmux wrapper inválido: %q", tty.String())
	}
}

func TestCopyWaylandFallbackPopOSCosmic(t *testing.T) {
	runner := &mockRunner{available: map[string]bool{"wl-copy": true, "xsel": true}}
	c := New(Env{
		GOOS:           "linux",
		WaylandDisplay: "wayland-1",
		Display:        ":1",
		IsTTY:          false,
	}, runner)

	method, err := c.Copy(context.Background(), "relatorio")
	if err != nil {
		t.Fatalf("Copy: %v", err)
	}
	if method != "wl-copy" {
		t.Fatalf("method = %q, quer wl-copy", method)
	}
	if runner.stdin != "relatorio" {
		t.Fatalf("stdin = %q, quer relatorio", runner.stdin)
	}
	if !reflect.DeepEqual(runner.calls, []string{"wl-copy"}) {
		t.Fatalf("calls = %v, quer [wl-copy]", runner.calls)
	}
}

func TestCopyFallsBackWhenOSC52WriteFails(t *testing.T) {
	runner := &mockRunner{available: map[string]bool{"wl-copy": true}}
	c := New(Env{
		GOOS:           "linux",
		WaylandDisplay: "wayland-1",
		IsTTY:          true,
		TTYWriter:      failingWriter{},
	}, runner)

	method, err := c.Copy(context.Background(), "x")
	if err != nil {
		t.Fatalf("Copy: %v", err)
	}
	if method != "wl-copy" {
		t.Fatalf("method = %q, quer wl-copy", method)
	}
}

func TestCopyX11FallsBackFromXclipToXsel(t *testing.T) {
	runner := &mockRunner{
		available: map[string]bool{"xclip": true, "xsel": true},
		fail:      map[string]error{"xclip": errors.New("falhou")},
	}
	c := New(Env{GOOS: "linux", Display: ":0"}, runner)

	method, err := c.Copy(context.Background(), "texto")
	if err != nil {
		t.Fatalf("Copy: %v", err)
	}
	if method != "xsel" {
		t.Fatalf("method = %q, quer xsel", method)
	}
	if !reflect.DeepEqual(runner.calls, []string{"xclip", "xsel"}) {
		t.Fatalf("calls = %v", runner.calls)
	}
}

func TestCopyDarwinUsesPbcopy(t *testing.T) {
	runner := &mockRunner{available: map[string]bool{"pbcopy": true}}
	c := New(Env{GOOS: "darwin"}, runner)

	method, err := c.Copy(context.Background(), "mac")
	if err != nil {
		t.Fatalf("Copy: %v", err)
	}
	if method != "pbcopy" {
		t.Fatalf("method = %q, quer pbcopy", method)
	}
}

func TestCopyPreferNativeUsesWlCopyFirst(t *testing.T) {
	var tty bytes.Buffer
	runner := &mockRunner{available: map[string]bool{"wl-copy": true}}
	c := New(Env{
		GOOS:           "linux",
		WaylandDisplay: "wayland-1",
		PreferNative:   true,
		IsTTY:          true,
		TTYWriter:      &tty,
	}, runner)

	method, err := c.Copy(context.Background(), "cosmic")
	if err != nil {
		t.Fatalf("Copy: %v", err)
	}
	if method != "wl-copy" {
		t.Fatalf("method = %q, quer wl-copy", method)
	}
	if tty.Len() != 0 {
		t.Fatalf("osc52 usado quando PreferNative=true: %q", tty.String())
	}
}

func TestCopyUnavailableReturnsError(t *testing.T) {
	c := New(Env{GOOS: "linux"}, &mockRunner{})
	_, err := c.Copy(context.Background(), "nada")
	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("err = %v, quer ErrUnavailable", err)
	}
}

func TestAvailableToolsDetection(t *testing.T) {
	var tty bytes.Buffer
	runner := &mockRunner{available: map[string]bool{"wl-copy": true, "xsel": true}}
	c := New(Env{
		GOOS:           "linux",
		WaylandDisplay: "wayland-1",
		Display:        ":1",
		IsTTY:          true,
		TTYWriter:      &tty,
	}, runner)

	got := c.AvailableTools()
	want := []string{"osc52", "wl-copy", "xsel"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("AvailableTools = %v, quer %v", got, want)
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

func TestCopyLargePayloadSkipsOSC52AndFallsBackToNative(t *testing.T) {
	var tty bytes.Buffer
	runner := &mockRunner{available: map[string]bool{"wl-copy": true}}
	c := New(Env{
		GOOS:           "linux",
		WaylandDisplay: "wayland-1",
		TMUX:           "/tmp/tmux",
		IsTTY:          true,
		TTYWriter:      &tty,
	}, runner)

	large := strings.Repeat("x", maxOSC52Bytes+100)
	method, err := c.Copy(context.Background(), large)
	if err != nil {
		t.Fatalf("Copy large: %v", err)
	}
	if method != "wl-copy" {
		t.Fatalf("method = %q, quer wl-copy para payload acima do limite OSC 52", method)
	}
	if tty.Len() != 0 {
		t.Fatalf("osc52 não deveria ser escrito acima de %d bytes", maxOSC52Bytes)
	}
}

func TestCopyLargePayloadWithoutNativeReturnsUnavailable(t *testing.T) {
	var tty bytes.Buffer
	c := New(Env{GOOS: "linux", IsTTY: true, TTYWriter: &tty}, &mockRunner{})

	large := strings.Repeat("x", maxOSC52Bytes+1)
	_, err := c.Copy(context.Background(), large)
	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("err = %v, quer ErrUnavailable", err)
	}
}
