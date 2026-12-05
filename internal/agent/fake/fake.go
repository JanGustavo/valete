// Package fake implementa um agent.Agent simulado, roteirizado e
// determinístico, para testes e para a Fase 1 do Valete.
package fake

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/jangustavo/valete/internal/agent"
)

// ErrFailure é a causa das falhas roteirizadas via Config.FailAt.
var ErrFailure = errors.New("fake: falha roteirizada")

// Reply é a resposta roteirizada de uma chamada a Send.
type Reply struct {
	Text  string
	Usage *agent.Usage
}

// Config configura um Agent fake.
type Config struct {
	// Name é o nome do agente. Vazio vira "fake".
	Name string

	// Info é devolvida por Info, sem variação.
	Info agent.Info

	// Replies são as respostas por chamada (1-based). Quando as chamadas
	// passam do tamanho da lista, a última resposta se repete.
	Replies []Reply

	// Delay é o atraso entre o evento "init" e a resposta final.
	Delay time.Duration

	// FailAt faz a N-ésima chamada (1-based) terminar com "error" em vez
	// de "result". Zero desativa a falha.
	FailAt int
}

// Agent é a implementação fake de agent.Agent.
type Agent struct {
	name    string
	info    agent.Info
	replies []Reply
	delay   time.Duration
	failAt  int

	mu       sync.Mutex
	calls    int
	sessions int
}

// New cria um Agent fake a partir de cfg.
func New(cfg Config) *Agent {
	name := cfg.Name
	if name == "" {
		name = "fake"
	}
	info := cfg.Info
	info.Quota = append([]agent.QuotaLine(nil), cfg.Info.Quota...)

	return &Agent{
		name:    name,
		info:    info,
		replies: append([]Reply(nil), cfg.Replies...),
		delay:   cfg.Delay,
		failAt:  cfg.FailAt,
	}
}

// Name implementa agent.Agent.
func (a *Agent) Name() string { return a.name }

// Info implementa agent.Agent devolvendo a Info fixa da configuração.
func (a *Agent) Info(ctx context.Context) (agent.Info, error) {
	if err := ctx.Err(); err != nil {
		return agent.Info{}, fmt.Errorf("fake: info: %w", err)
	}
	out := a.info
	out.Quota = append([]agent.QuotaLine(nil), a.info.Quota...)
	return out, nil
}

// Send implementa agent.Agent seguindo o contrato:
// "init" primeiro, depois opcionalmente "text", e um único "result" ou
// "error". Cancelar ctx fecha o canal sem resultado.
func (a *Agent) Send(ctx context.Context, req agent.Request) (<-chan agent.Event, error) {
	a.mu.Lock()
	a.calls++
	call := a.calls
	sessionID := req.SessionID
	if sessionID == "" {
		a.sessions++
		sessionID = fmt.Sprintf("%s-%d", a.name, a.sessions)
	}
	a.mu.Unlock()

	reply := a.replyFor(call)
	fail := a.failAt > 0 && call == a.failAt

	ch := make(chan agent.Event)
	go func() {
		defer close(ch)

		if !emit(ctx, ch, agent.Event{
			Kind:      agent.EventInit,
			SessionID: sessionID,
		}) {
			return
		}
		if !wait(ctx, a.delay) {
			return
		}
		if fail {
			emit(ctx, ch, agent.Event{
				Kind:      agent.EventError,
				SessionID: sessionID,
				Err:       fmt.Errorf("fake: chamada %d: %w", call, ErrFailure),
			})
			return
		}
		if reply.Text != "" {
			if !emit(ctx, ch, agent.Event{
				Kind:      agent.EventText,
				SessionID: sessionID,
				Text:      reply.Text,
			}) {
				return
			}
		}
		emit(ctx, ch, agent.Event{
			Kind:      agent.EventResult,
			SessionID: sessionID,
			Text:      reply.Text,
			Usage:     reply.Usage,
			Duration:  a.delay,
		})
	}()

	return ch, nil
}

func (a *Agent) replyFor(call int) Reply {
	if len(a.replies) == 0 {
		return Reply{}
	}
	i := call - 1
	if i >= len(a.replies) {
		i = len(a.replies) - 1
	}
	return a.replies[i]
}

// emit entrega ev, respeitando o cancelamento do ctx.
func emit(ctx context.Context, ch chan<- agent.Event, ev agent.Event) bool {
	select {
	case ch <- ev:
		return true
	case <-ctx.Done():
		return false
	}
}

// wait dorme d, respeitando o cancelamento do ctx.
func wait(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		return ctx.Err() == nil
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return true
	case <-ctx.Done():
		return false
	}
}
