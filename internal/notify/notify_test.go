package notify

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jangustavo/valete/internal/orchestrator"
	"github.com/jangustavo/valete/internal/state"
)

// recorder guarda as notificações em vez de abrir no desktop.
type recorder struct {
	mu   sync.Mutex
	sent []Notification
}

func (r *recorder) Notify(_ context.Context, n Notification) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sent = append(r.sent, n)
	return nil
}

func (r *recorder) all() []Notification {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]Notification(nil), r.sent...)
}

func feed(evs ...orchestrator.Event) <-chan orchestrator.Event {
	ch := make(chan orchestrator.Event, len(evs))
	for _, e := range evs {
		ch <- e
	}
	close(ch)
	return ch
}

func drain(ch <-chan orchestrator.Event) []orchestrator.Event {
	var out []orchestrator.Event
	for e := range ch {
		out = append(out, e)
	}
	return out
}

func TestWatchForwardsEverythingAndNotifiesOnCompletion(t *testing.T) {
	in := []orchestrator.Event{
		{Kind: orchestrator.EventState, TaskID: "t1", Status: state.StatusRunning},
		{Kind: orchestrator.EventAttempt, TaskID: "t1", Attempt: 2},
		{Kind: orchestrator.EventText, TaskID: "t1", Role: "dev", Text: "oi"},
		{Kind: orchestrator.EventState, TaskID: "t1", Status: state.StatusWaiting},
		{Kind: orchestrator.EventState, TaskID: "t1", Status: state.StatusCompleted},
	}
	r := &recorder{}
	got := drain(Watch(context.Background(), feed(in...), r, Task{Goal: "# NAMING DE MARCAS\n\n## Missão"}))

	if len(got) != len(in) {
		t.Fatalf("repassou %d eventos, quer %d", len(got), len(in))
	}
	for i := range in {
		if got[i].Kind != in[i].Kind || got[i].Status != in[i].Status {
			t.Fatalf("evento %d alterado: %+v", i, got[i])
		}
	}
	sent := r.all()
	if len(sent) != 1 {
		t.Fatalf("%d notificações, quer 1 (só no estado final): %+v", len(sent), sent)
	}
	if !strings.Contains(sent[0].Title, "concluída") || !strings.Contains(sent[0].Body, "NAMING DE MARCAS — QA aprovou na tentativa 2") {
		t.Fatalf("notificação = %+v", sent[0])
	}
}

func TestWatchNotifiesFailureWithResumeHint(t *testing.T) {
	r := &recorder{}
	drain(Watch(context.Background(), feed(
		orchestrator.Event{Kind: orchestrator.EventState, TaskID: "task-9", Status: state.StatusFailed,
			Err: errors.New("permissão negada para \"touch\"\nlinha 2 ignorada")},
	), r, Task{Goal: "criar parser"}))
	sent := r.all()
	if len(sent) != 1 {
		t.Fatalf("%d notificações, quer 1", len(sent))
	}
	n := sent[0]
	if !strings.Contains(n.Title, "parou") || !strings.Contains(n.Body, `criar parser — permissão negada para "touch"`) ||
		!strings.Contains(n.Body, "valete resume task-9") || strings.Contains(n.Body, "linha 2") {
		t.Fatalf("notificação = %+v", n)
	}
}

// Quem sai da TUI (q/Ctrl+C) já está olhando: interrupção não notifica.
func TestWatchSkipsWhenUserInterrupted(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	in := make(chan orchestrator.Event, 2)
	r := &recorder{}
	out := Watch(ctx, in, r, Task{Goal: "x"})
	cancel()
	in <- orchestrator.Event{Kind: orchestrator.EventState, Status: state.StatusFailed, Err: context.Canceled}
	close(in)
	drain(out)
	if n := len(r.all()); n != 0 {
		t.Fatalf("%d notificações após interrupção, quer 0", n)
	}
}

func TestDesktopUsesInjectedSendCleansTextAndTimesOut(t *testing.T) {
	var gotTitle, gotBody string
	d := NewDesktopWith(func(title, body string, icon any) error {
		gotTitle, gotBody = title, body
		if s, ok := icon.(string); !ok || s != "" {
			t.Errorf("ícone = %#v, quer string vazia (padrão do sistema)", icon)
		}
		return nil
	})
	if err := d.Notify(context.Background(), Notification{Title: "a\nb", Body: strings.Repeat("x ", 300)}); err != nil {
		t.Fatalf("Notify: %v", err)
	}
	if gotTitle != "a b" || len([]rune(gotBody)) != 240 || !strings.HasSuffix(gotBody, "…") {
		t.Fatalf("texto não limpo: %q / %d runas", gotTitle, len([]rune(gotBody)))
	}

	failing := NewDesktopWith(func(string, string, any) error { return errors.New("sem D-Bus") })
	if err := failing.Notify(context.Background(), Notification{Title: "t"}); err == nil || !strings.Contains(err.Error(), "sem D-Bus") {
		t.Fatalf("erro do envio perdido: %v", err)
	}

	block := make(chan struct{})
	defer close(block)
	slow := NewDesktopWith(func(string, string, any) error { <-block; return nil })
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	if err := slow.Notify(ctx, Notification{Title: "t"}); err == nil || time.Since(start) > time.Second {
		t.Fatalf("envio travado não respeitou o prazo: %v em %v", err, time.Since(start))
	}
}

func TestNewDesktopRespectsEnvDisable(t *testing.T) {
	t.Setenv(EnvDisable, "1")
	if _, ok := NewDesktop().(Nop); !ok {
		t.Fatalf("com %s=1 deveria ser Nop", EnvDisable)
	}
}

func TestTitle(t *testing.T) {
	for in, want := range map[string]string{
		"# ESTRATEGISTA\n## x": "ESTRATEGISTA",
		"\n **criar** parser":  "criar parser",
		"":                     "",
	} {
		if got := Title(in); got != want {
			t.Fatalf("Title(%q) = %q, quer %q", in, got, want)
		}
	}
}

func TestWatchNotifiesOnlyOncePerTask(t *testing.T) {
	r := &recorder{}
	drain(Watch(context.Background(), feed(
		orchestrator.Event{Kind: orchestrator.EventState, Status: state.StatusCompleted},
		orchestrator.Event{Kind: orchestrator.EventState, Status: state.StatusCompleted},
		orchestrator.Event{Kind: orchestrator.EventState, Status: state.StatusFailed},
	), r, Task{Goal: "x"}))
	if n := len(r.all()); n != 1 {
		t.Fatalf("%d notificações, quer 1", n)
	}
}
