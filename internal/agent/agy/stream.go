// Package agy implementa o adapter agent.Agent para o Antigravity CLI (agy).
package agy

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"github.com/jangustavo/valete/internal/agent"
)

// maxLineBytes é o limite por linha do stream NDJSON (1 MiB).
const maxLineBytes = 1 << 20

// Agent é o adapter do Antigravity.
type Agent struct {
	bin             string
	model           string
	effort          string
	workDir         string
	sandbox         bool
	mode            string
	printTimeout    time.Duration
	logDir          string
	role            string
	allowRules      []string
	skipPermissions bool
	runner          Runner

	mu       sync.Mutex
	turn     int
	cached   agent.Info
	cachedAt time.Time
}

// Name implementa agent.Agent.
func (a *Agent) Name() string { return "agy" }

// Send implementa agent.Agent executando um turno único do agy.
func (a *Agent) Send(ctx context.Context, req agent.Request) (<-chan agent.Event, error) {
	model, effort := a.resolveModelAndEffort(req)
	if err := ValidateModelEffort(model, effort); err != nil {
		return nil, err
	}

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
	var pending *wireResult
	var deniedCommands []string
	var silentCommands []string
	var activeCommand string
	toolAnnounced := make(map[int]bool) // step_index já anunciados como EventTool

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
			if step.ToolInfo != nil && !toolAnnounced[step.StepIndex] && (step.State == "ACTIVE" || step.State == "DONE") {
				// Anuncia a ação uma vez por step para o mini terminal da UI.
				toolAnnounced[step.StepIndex] = true
				if !ensureInit() {
					return
				}
				if !emit(ctx, ch, agent.Event{Kind: agent.EventTool, SessionID: sessionID, Text: agyToolSummary(step)}) {
					return
				}
			}
			if step.ToolInfo != nil {
				cmdLine := strings.TrimSpace(step.ToolInfo.Parameters.CommandLine)
				switch step.State {
				case "ACTIVE":
					if cmdLine != "" {
						activeCommand = cmdLine
					}
				case "DONE":
					activeCommand = ""
					if cmdLine != "" && step.ToolInfo.Error == nil && strings.TrimSpace(step.ToolInfo.Output) == "" {
						silentCommands = appendUnique(silentCommands, cmdLine)
					}
				case "ERROR":
					activeCommand = ""
					if cmdLine != "" && step.ToolInfo.Error != nil && isPermissionToolError(step.ToolInfo.Error.Message) {
						deniedCommands = appendUnique(deniedCommands, cmdLine)
					}
				}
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
			} else if lowerType := strings.ToLower(step.StepType); step.TextDelta != "" &&
				(strings.Contains(lowerType, "think") || strings.Contains(lowerType, "thought")) {
				if !ensureInit() {
					return
				}
				if !emit(ctx, ch, agent.Event{
					Kind:      agent.EventThinking,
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
			// O veredito só é emitido após o wait, porque a detecção de
			// negação headless depende do stderr do processo.
			pending = res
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

	if pending != nil {
		if len(deniedCommands) == 0 {
			deniedCommands = silentCommands
			if len(deniedCommands) == 0 && activeCommand != "" {
				deniedCommands = []string{activeCommand}
			}
		}
		a.emitResult(ctx, ch, sessionID, req.SessionID, sawInit, pending, exitCode, stderr, deniedCommands)
		return
	}

	if ctx.Err() != nil {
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

// emit entrega ev, desistindo se o ctx for cancelado.
func emit(ctx context.Context, ch chan<- agent.Event, ev agent.Event) bool {
	select {
	case ch <- ev:
		return true
	case <-ctx.Done():
		return false
	}
}

// emitResult emite o único evento terminal do turno.
func (a *Agent) emitResult(ctx context.Context, ch chan<- agent.Event, sessionID, reqSessionID string, sawInit bool, res *wireResult, exitCode int, stderr string, deniedCommands []string) {
	if err := a.permissionDeniedError(res, stderr, deniedCommands); err != nil {
		emit(ctx, ch, agent.Event{Kind: agent.EventError, SessionID: sessionID, Err: err})
		return
	}

	if isSuccess(res) {
		if exitCode != 0 {
			emit(ctx, ch, agent.Event{
				Kind:      agent.EventError,
				SessionID: sessionID,
				Err:       exitError(reqSessionID, sawInit, exitCode, stderr),
			})
			return
		}
		emit(ctx, ch, agent.Event{
			Kind:      agent.EventResult,
			SessionID: sessionID,
			Text:      res.Response,
			Usage:     toUsage(res.Usage),
			Duration:  fromSeconds(res.DurationSeconds),
		})
		return
	}

	emit(ctx, ch, agent.Event{
		Kind:      agent.EventError,
		SessionID: sessionID,
		Err:       resultError(res),
	})
}

func isSuccess(res *wireResult) bool {
	return res.Status == "SUCCESS" && res.FinishedReason == ""
}

// isPermissionToolError identifica mensagens de erro de ferramenta causadas
// por bloqueio de permissão em modo headless.
func isPermissionToolError(msg string) bool {
	lower := strings.ToLower(msg)
	return strings.Contains(lower, "permission") ||
		strings.Contains(lower, "headless mode cannot prompt") ||
		strings.Contains(lower, "denied")
}

// appendUnique adiciona value se ainda não estiver em values.
func appendUnique(values []string, value string) []string {
	for _, existing := range values {
		if existing == value {
			return values
		}
	}
	return append(values, value)
}

// agyToolSummary descreve um step de ferramenta do agy em uma linha:
// "$ <comando>" para run_command, o nome da ferramenta nos demais.
func agyToolSummary(step *wireStepUpdate) string {
	if cmd := strings.Join(strings.Fields(step.ToolInfo.Parameters.CommandLine), " "); cmd != "" {
		return "$ " + cmd
	}
	return strings.TrimSpace(firstNonEmptyString(step.ToolInfo.Name, step.ToolName, "ferramenta"))
}

func firstNonEmptyString(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
