// Package agy implementa o adapter agent.Agent para o Antigravity CLI (agy).
package agy

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/jangustavo/valete/internal/agent"
)

// maxLineBytes é o limite por linha do stream NDJSON (1 MiB).
const maxLineBytes = 1 << 20

// Agent é o adapter do Antigravity.
type Agent struct {
	bin          string
	model        string
	effort       string
	workDir      string
	sandbox      bool
	mode         string
	printTimeout time.Duration
	logDir       string
	role         string
	runner       Runner

	mu       sync.Mutex
	turn     int
	cached   agent.Info
	cachedAt time.Time
}

// Name implementa agent.Agent.
func (a *Agent) Name() string { return "agy" }

// Send implementa agent.Agent executando um turno único do agy.
func (a *Agent) Send(ctx context.Context, req agent.Request) (<-chan agent.Event, error) {
	args := a.args(req)
	dir := a.directory(req)

	log, err := a.openTurnLog(a.nextTurn(), dir, args)
	if err != nil {
		return nil, fmt.Errorf("agy: preparar log do turno: %w", err)
	}

	stdout, wait, err := a.runner.Start(ctx, args, dir)
	if err != nil {
		log.finish(-1, err.Error())
		log.close()
		return nil, fmt.Errorf("agy: iniciar processo: %w", a.startError(err))
	}

	ch := make(chan agent.Event)
	go func() {
		defer close(ch)
		defer stdout.Close()
		defer log.close()
		a.stream(ctx, req, stdout, wait, ch, log)
	}()
	return ch, nil
}

// stream lê o NDJSON e traduz cada linha em agent.Event.
func (a *Agent) stream(ctx context.Context, req agent.Request, stdout io.ReadCloser, wait WaitFunc, ch chan<- agent.Event, log *turnLog) {
	stop := make(chan struct{})
	defer close(stop)
	go func() {
		select {
		case <-ctx.Done():
			// Desbloqueia o Scanner quando o processo não fechar o pipe.
			_ = stdout.Close()
		case <-stop:
		}
	}()

	sessionID := req.SessionID
	initSent := false
	sawInit := false
	terminal := false

	ensureInit := func() bool {
		if initSent {
			return true
		}
		initSent = true
		return emit(ctx, ch, agent.Event{Kind: agent.EventInit, SessionID: sessionID})
	}

	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 64*1024), maxLineBytes)

	for scanner.Scan() {
		if ctx.Err() != nil {
			break
		}

		log.line(scanner.Bytes())

		var ev wireEvent
		if err := json.Unmarshal(scanner.Bytes(), &ev); err != nil {
			continue // linha inválida: ignora
		}

		switch ev.Event {
		case "init":
			sawInit = true
			if ev.Init != nil && ev.Init.ConversationID != "" {
				sessionID = ev.Init.ConversationID
			} else if ev.ConversationID != "" {
				sessionID = ev.ConversationID
			}
			if !ensureInit() {
				return
			}

		case "step_update":
			step := ev.StepUpdate
			if step == nil {
				continue
			}
			if step.ConversationID != "" {
				sessionID = step.ConversationID
			}
			if step.StepType == "agent_response" && step.TextDelta != "" {
				if !ensureInit() {
					return
				}
				if !emit(ctx, ch, agent.Event{
					Kind:      agent.EventText,
					SessionID: sessionID,
					Text:      step.TextDelta,
				}) {
					return
				}
			}
			if step.State == "DONE" && step.Usage != nil {
				if !ensureInit() {
					return
				}
				if !emit(ctx, ch, agent.Event{
					Kind:      agent.EventStepDone,
					SessionID: sessionID,
					Usage:     toUsage(step.Usage),
					Duration:  fromSeconds(step.DurationSeconds),
				}) {
					return
				}
			}

		case "result":
			res := ev.Result
			if res == nil {
				continue
			}
			if res.ConversationID != "" {
				sessionID = res.ConversationID
			}
			if !ensureInit() {
				return
			}
			if isSuccess(res) {
				emit(ctx, ch, agent.Event{
					Kind:      agent.EventResult,
					SessionID: sessionID,
					Text:      res.Response,
					Usage:     toUsage(res.Usage),
					Duration:  fromSeconds(res.DurationSeconds),
				})
			} else {
				emit(ctx, ch, agent.Event{
					Kind:      agent.EventError,
					SessionID: sessionID,
					Err:       resultError(res),
				})
			}
			terminal = true

		default:
			// evento desconhecido: ignora
		}

		if terminal {
			break
		}
	}

	scanErr := scanner.Err()
	exitCode, stderr, waitErr := wait()
	log.finish(exitCode, stderr)

	if terminal || ctx.Err() != nil {
		return
	}

	if !ensureInit() {
		return
	}
	switch {
	case scanErr != nil:
		emit(ctx, ch, agent.Event{
			Kind:      agent.EventError,
			SessionID: sessionID,
			Err:       fmt.Errorf("agy: ler stream: %w", scanErr),
		})
	case waitErr != nil:
		emit(ctx, ch, agent.Event{
			Kind:      agent.EventError,
			SessionID: sessionID,
			Err:       fmt.Errorf("agy: aguardar processo: %w", waitErr),
		})
	case exitCode != 0:
		emit(ctx, ch, agent.Event{
			Kind:      agent.EventError,
			SessionID: sessionID,
			Err:       exitError(req.SessionID, sawInit, exitCode, stderr),
		})
	default:
		emit(ctx, ch, agent.Event{
			Kind:      agent.EventError,
			SessionID: sessionID,
			Err:       fmt.Errorf("agy: stream terminou sem result"),
		})
	}
}

func (a *Agent) args(req agent.Request) []string {
	args := []string{"-p", req.Prompt, "--output-format", "stream-json"}
	if req.SessionID != "" {
		args = append(args, "--conversation", req.SessionID)
	}

	model := req.Model
	if model == "" {
		model = a.model
	}
	if model != "" {
		args = append(args, "--model", model)
	}

	effort := req.Effort
	if effort == "" {
		effort = a.effort
	}
	if effort != "" {
		args = append(args, "--effort", effort)
	}

	if a.sandbox {
		args = append(args, "--sandbox")
	}
	if a.mode != "" {
		args = append(args, "--mode", a.mode)
	}
	if a.printTimeout > 0 {
		args = append(args, "--print-timeout", formatTimeout(a.printTimeout))
	}
	return args
}

func (a *Agent) directory(req agent.Request) string {
	if req.WorkDir != "" {
		return req.WorkDir
	}
	return a.workDir
}

// emit entrega ev, desistindo se o ctx for cancelado.
func emit(ctx context.Context, ch chan<- agent.Event, ev agent.Event) bool {
	select {
	case ch <- ev:
		return true
	case <-ctx.Done():
		return false
	}
}

func isSuccess(res *wireResult) bool {
	return res.Status == "SUCCESS" && res.FinishedReason == ""
}
