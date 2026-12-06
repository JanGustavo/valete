package notify

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jangustavo/valete/internal/orchestrator"
	"github.com/jangustavo/valete/internal/state"
)

// Task descreve a tarefa observada, para montar o texto do aviso.
type Task struct {
	Goal    string    // objetivo (Markdown é reduzido ao título)
	TaskID  string    // conhecido de antemão no resume; senão vem dos eventos
	Started time.Time // zero: usa o momento em que Watch começou
}

// Watch repassa todos os eventos de events, na mesma ordem e sem alterá-los,
// e avisa no desktop quando a tarefa termina: concluída (COMPLETED) ou
// parada pedindo um humano (FAILED: tentativas esgotadas, permissão negada,
// timeout). Interrupção pelo próprio usuário (ctx cancelado) não gera aviso.
// O aviso sai antes de o canal devolvido fechar, para não se perder quando
// o processo termina logo depois.
func Watch(ctx context.Context, events <-chan orchestrator.Event, n Notifier, t Task) <-chan orchestrator.Event {
	if n == nil {
		n = Nop{}
	}
	if t.Started.IsZero() {
		t.Started = time.Now()
	}
	out := make(chan orchestrator.Event)
	go func() {
		defer close(out)
		attempt := 0
		notified := false // um aviso por tarefa, mesmo se o estado final repetir
		for ev := range events {
			if ev.TaskID != "" {
				t.TaskID = ev.TaskID
			}
			if ev.Kind == orchestrator.EventAttempt {
				attempt = ev.Attempt
			}
			// Repassa sempre, mesmo após cancelar: o evento final (com
			// context.Canceled) decide o código de saída de quem consome.
			out <- ev
			if ev.Kind == orchestrator.EventState && ctx.Err() == nil && !notified {
				if msg, ok := message(ev, t, attempt); ok {
					notified = true
					_ = n.Notify(context.WithoutCancel(ctx), msg)
				}
			}
		}
	}()
	return out
}

// message monta o aviso para um estado final; ok=false nos demais.
func message(ev orchestrator.Event, t Task, attempt int) (Notification, bool) {
	goal := Title(t.Goal)
	if goal == "" {
		goal = "tarefa " + t.TaskID
	}
	elapsed := time.Since(t.Started).Round(time.Second)
	switch ev.Status {
	case state.StatusCompleted:
		body := fmt.Sprintf("%s — QA aprovou", goal)
		if attempt > 0 {
			body += fmt.Sprintf(" na tentativa %d", attempt)
		}
		return Notification{Title: "♠ Valete · tarefa concluída", Body: body + " · " + elapsed.String()}, true
	case state.StatusFailed:
		body := goal + " — precisa de você"
		if ev.Err != nil {
			body = goal + " — " + firstLine(ev.Err.Error())
		}
		if t.TaskID != "" {
			body += ". Retome com: valete resume " + t.TaskID
		}
		return Notification{Title: "♥ Valete · tarefa parou", Body: body}, true
	}
	return Notification{}, false
}

// Title reduz um objetivo em Markdown à primeira linha com texto, sem
// marcação (#, >, -, *, **).
func Title(goal string) string {
	goal = strings.ReplaceAll(strings.ReplaceAll(goal, "\r\n", "\n"), "\r", "\n")
	for _, line := range strings.Split(goal, "\n") {
		s := strings.TrimLeft(strings.TrimSpace(line), "#>*-+ \t")
		s = strings.TrimSpace(strings.NewReplacer("**", "", "__", "").Replace(s))
		if s != "" {
			return s
		}
	}
	return ""
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	return s
}
