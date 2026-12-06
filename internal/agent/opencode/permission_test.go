package opencode

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/jangustavo/valete/internal/agent"
)

func TestPermissionDeniedFromAskAndDenyFixtures(t *testing.T) {
	cases := []struct {
		name    string
		ndjson  string
		stderr  string
		wantCmd string
	}{
		{
			name:    "auto-reject em ask headless",
			ndjson:  fixture(t, "denied_ask.ndjson"),
			stderr:  fixture(t, "denied_ask.stderr"),
			wantCmd: "uname -a",
		},
		{
			name:    "deny explicito",
			ndjson:  fixture(t, "denied_deny.ndjson"),
			wantCmd: "uname -a",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := &fakeRunner{stdout: tc.ndjson, stderr: tc.stderr, exitCode: 0}
			a := newTestAgent(r, func(c *Config) { c.AllowRules = []string{"pwd"} })
			ch, err := a.Send(context.Background(), agent.Request{Prompt: "uname -a"})
			if err != nil {
				t.Fatalf("Send: %v", err)
			}
			events := collectEvents(t, ch)
			last := events[len(events)-1]
			if last.Kind != agent.EventError {
				t.Fatalf("esperava EventError, obtive %+v", last)
			}
			var pde *PermissionDeniedError
			if !errors.As(last.Err, &pde) {
				t.Fatalf("esperava *PermissionDeniedError, obtive %T: %v", last.Err, last.Err)
			}
			if !errors.Is(last.Err, ErrPermissionDenied) || !pde.Permanent() || !pde.PermissionDenied() {
				t.Fatalf("contratos do PermissionDeniedError falharam")
			}
			if !slices.Contains(pde.Commands, tc.wantCmd) {
				t.Fatalf("esperava comando %q, obtive %q", tc.wantCmd, pde.Commands)
			}
			if got := pde.AllowSuggestions(); !slices.Equal(got, []string{"uname -a"}) {
				t.Fatalf("AllowSuggestions = %q, quero [uname -a]", got)
			}
			if !strings.Contains(pde.Error(), `--allow "uname -a"`) {
				t.Fatalf("mensagem sem sugestão --allow: %s", pde.Error())
			}
		})
	}
}

func TestPermissionDeniedSuggestionsFilterCoveredSegments(t *testing.T) {
	pde := &PermissionDeniedError{
		Commands: []string{"go test ./... && go mod tidy 2>&1 | tee out.log"},
		Rules:    DefaultAllowRules(),
	}
	got := pde.AllowSuggestions()
	want := []string{"go mod tidy", "tee"}
	if !slices.Equal(got, want) {
		t.Fatalf("AllowSuggestions = %q, quero %q", got, want)
	}
}

func TestStderrPermissionFallback(t *testing.T) {
	r := &fakeRunner{
		stdout:   fixture(t, "stream_ok.ndjson"),
		stderr:   "! permission requested: shell (curl https://example.com); auto-rejecting\n",
		exitCode: 0,
	}
	a := newTestAgent(r)
	ch, err := a.Send(context.Background(), agent.Request{Prompt: "baixar"})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	events := collectEvents(t, ch)
	last := events[len(events)-1]
	var pde *PermissionDeniedError
	if last.Kind != agent.EventError || !errors.As(last.Err, &pde) {
		t.Fatalf("esperava PermissionDeniedError via fallback stderr, obtive %+v", last)
	}
	if !slices.Equal(pde.AllowSuggestions(), []string{"curl"}) {
		t.Fatalf("sugestões inesperadas: %q", pde.AllowSuggestions())
	}
}
