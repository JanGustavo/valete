package opencode

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jangustavo/valete/internal/agent"
)

func TestClassifyErrors(t *testing.T) {
	t.Run("v1 auth error", func(t *testing.T) {
		raw := `{"type":"error","sessionID":"ses_1","error":{"name":"APIError","data":{"message":"Invalid API key","statusCode":401}}}` + "\n"
		a := newTestAgent(&fakeRunner{stdout: raw})
		ch, err := a.Send(context.Background(), agent.Request{Prompt: "oi"})
		if err != nil {
			t.Fatalf("Send: %v", err)
		}
		events := collectEvents(t, ch)
		last := events[len(events)-1]
		var ae *AuthError
		if !errors.As(last.Err, &ae) || !errors.Is(last.Err, ErrAuth) || !ae.Permanent() {
			t.Fatalf("esperava AuthError permanente, obtive %+v", last)
		}
	})

	t.Run("session not found em stderr", func(t *testing.T) {
		a := newTestAgent(&fakeRunner{exitCode: 1, stderr: "Error: session not found: ses_missing"})
		ch, err := a.Send(context.Background(), agent.Request{SessionID: "ses_missing", Prompt: "oi"})
		if err != nil {
			t.Fatalf("Send: %v", err)
		}
		events := collectEvents(t, ch)
		last := events[len(events)-1]
		var cnf *ConversationNotFoundError
		if !errors.As(last.Err, &cnf) || !errors.Is(last.Err, ErrConversationNotFound) || !cnf.ConversationNotFound() {
			t.Fatalf("esperava ConversationNotFoundError, obtive %+v", last)
		}
	})

	t.Run("stream vazio", func(t *testing.T) {
		a := newTestAgent(&fakeRunner{stdout: "", exitCode: 0})
		ch, err := a.Send(context.Background(), agent.Request{Prompt: "oi"})
		if err != nil {
			t.Fatalf("Send: %v", err)
		}
		events := collectEvents(t, ch)
		last := events[len(events)-1]
		if last.Kind != agent.EventError || !strings.Contains(last.Err.Error(), "sem eventos") {
			t.Fatalf("esperava erro de stream vazio, obtive %+v", last)
		}
	})
}

func TestToolSummaryV1AndV2(t *testing.T) {
	cases := []struct {
		name string
		in   wireToolInput
		want string
	}{
		{"shell", wireToolInput{Command: "go test ./..."}, "$ go test ./..."},
		{"bash", wireToolInput{Command: "git status"}, "$ git status"},
		{"read", wireToolInput{Path: "/a/b/main.go"}, "leu main.go"},
		{"read", wireToolInput{FilePath: "/a/b/old.go"}, "leu old.go"},
		{"write", wireToolInput{Path: "/a/new.go"}, "escreveu new.go"},
		{"edit", wireToolInput{Path: "/a/e.go"}, "editou e.go"},
		{"grep", wireToolInput{Pattern: "TODO"}, "buscou TODO"},
		{"websearch", wireToolInput{Query: "opencode v2"}, "pesquisou na web: opencode v2"},
		{"webfetch", wireToolInput{URL: "https://opencode.ai"}, "abriu https://opencode.ai"},
	}
	for _, tc := range cases {
		if got := toolSummary(tc.name, tc.in); got != tc.want {
			t.Errorf("toolSummary(%q) = %q, quero %q", tc.name, got, tc.want)
		}
	}
}
