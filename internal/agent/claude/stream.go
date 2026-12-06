// Package claude implementa o adapter agent.Agent para o Claude Code CLI
// (claude -p --output-format stream-json --verbose).
package claude

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/jangustavo/valete/internal/agent"
)

// maxLineBytes é o limite por linha do stream (8 MiB): o init e os
// tool_result podem ser longos.
const maxLineBytes = 8 << 20

var _ agent.Agent = (*Agent)(nil)

// Send implementa agent.Agent executando um turno único do claude.
func (a *Agent) Send(ctx context.Context, req agent.Request) (<-chan agent.Event, error) {
	args, err := a.args(req)
	if err != nil {
		return nil, err
	}
	dir := a.directory(req)

	log, err := a.openTurnLog(a.nextTurn(), dir, args)
	if err != nil {
		return nil, fmt.Errorf("claude: preparar log do turno: %w", err)
	}

	turnCtx, cancel := context.WithCancel(ctx)
	if a.turnTimeout > 0 {
		turnCtx, cancel = context.WithTimeout(ctx, a.turnTimeout)
	}
	stdout, wait, err := a.runner.Start(turnCtx, args, dir)
	if err != nil {
		cancel()
		log.finish(-1, err.Error())
		log.close()
		return nil, fmt.Errorf("claude: iniciar processo: %w", a.startError(err))
	}

	ch := make(chan agent.Event)
	go func() {
		defer close(ch)
		defer cancel()
		defer stdout.Close()
		defer log.close()
		s := &turnStream{a: a, ctx: ctx, turnCtx: turnCtx, req: req, ch: ch, log: log,
			sessionID: req.SessionID, commands: make(map[string]string), steps: make(map[string]bool), tools: make(map[string]bool)}
		s.run(stdout, wait)
	}()
	return ch, nil
}

// turnStream guarda o estado de leitura de um turno.
type turnStream struct {
	a       *Agent
	ctx     context.Context // ctx do chamador: emissões respeitam só ele
	turnCtx context.Context // ctx do processo, com o timeout do turno
	req     agent.Request
	ch      chan<- agent.Event
	log     *turnLog

	sessionID string
	initSent  bool
	sawInit   bool
	result    *wireEvent
	commands  map[string]string // tool_use_id -> comando Bash
	steps     map[string]bool   // IDs de mensagens já contadas
	tools     map[string]bool   // tool_use_id já anunciados como EventTool
	denied    []wireDenial
}

func (s *turnStream) run(stdout io.ReadCloser, wait WaitFunc) {
	stop := make(chan struct{})
	defer close(stop)
	go func() {
		select {
		case <-s.turnCtx.Done():
			// Desbloqueia o Scanner quando o processo não fechar o pipe.
			_ = stdout.Close()
		case <-stop:
		}
	}()

	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 64*1024), maxLineBytes)
	for scanner.Scan() {
		if s.turnCtx.Err() != nil {
			break
		}
		s.log.line(scanner.Bytes())

		var ev wireEvent
		if err := json.Unmarshal(scanner.Bytes(), &ev); err != nil {
			continue // linha inválida: ignora
		}
		if !s.handle(&ev) {
			break // ctx do chamador cancelado: o processo já está sendo morto
		}
	}

	scanErr := scanner.Err()
	exitCode, stderr, waitErr := wait()
	s.log.finish(exitCode, stderr)

	if s.ctx.Err() != nil {
		return
	}
	if !s.ensureInit() {
		return
	}
	if s.result != nil {
		s.emit(s.a.verdict(s.req.SessionID, s.result, s.denied, exitCode, stderr))
		return
	}

	var err error
	switch {
	case errors.Is(s.turnCtx.Err(), context.DeadlineExceeded):
		err = fmt.Errorf("%w (%s)", ErrTimeout, s.a.turnTimeout)
	case scanErr != nil:
		err = fmt.Errorf("claude: ler stream: %w", scanErr)
	case waitErr != nil:
		err = fmt.Errorf("claude: aguardar processo: %w", waitErr)
	case exitCode != 0:
		err = exitError(s.req.SessionID, s.sawInit, exitCode, stderr)
	default:
		err = errors.New("claude: stream terminou sem result")
	}
	s.emit(agent.Event{Kind: agent.EventError, Err: err})
}

// handle traduz uma linha do stream. Devolve false se o ctx foi cancelado.
func (s *turnStream) handle(ev *wireEvent) bool {
	if ev.SessionID != "" {
		s.sessionID = ev.SessionID
	}

	switch ev.Type {
	case "system":
		switch ev.Subtype {
		case "init":
			s.sawInit = true
			s.a.rememberModel(ev.Model)
			return s.ensureInit()
		case "thinking_tokens":
			// Progresso do raciocínio: o Claude pode pensar por minutos antes
			// da primeira mensagem. Vira um passo com só tokens de thinking
			// (estimados) para a UI mostrar que o turno está andando.
			if ev.EstimatedTokensDelta > 0 {
				if !s.ensureInit() {
					return false
				}
				d := ev.EstimatedTokensDelta
				return s.emit(agent.Event{Kind: agent.EventStepDone, Usage: &agent.Usage{Thinking: d, Total: d}})
			}
		case "permission_denied":
			s.denied = append(s.denied, wireDenial{
				ToolName:  ev.ToolName,
				ToolUseID: ev.ToolUseID,
				ToolInput: wireToolInput{Command: s.commands[ev.ToolUseID]},
			})
		}

	case "assistant":
		if ev.Message == nil {
			return true
		}
		if !s.ensureInit() {
			return false
		}
		for _, c := range ev.Message.Content {
			switch c.Type {
			case "tool_use":
				if c.Input.Command != "" {
					s.commands[c.ID] = c.Input.Command
				}
				// A mesma mensagem pode chegar repetida: anuncia cada ação uma vez.
				if c.ID != "" && !s.tools[c.ID] {
					s.tools[c.ID] = true
					if !s.emit(agent.Event{Kind: agent.EventTool, Text: toolSummary(c.Name, c.Input)}) {
						return false
					}
				}
			case "thinking":
				if c.Thinking != "" && !s.emit(agent.Event{Kind: agent.EventThinking, Text: c.Thinking}) {
					return false
				}
			case "text":
				if c.Text != "" && !s.emit(agent.Event{Kind: agent.EventText, Text: c.Text}) {
					return false
				}
			}
		}
		// Uma mensagem chega fatiada em várias linhas com o mesmo ID e o
		// mesmo usage: conta o passo uma vez só.
		if id := ev.Message.ID; id != "" && !s.steps[id] {
			s.steps[id] = true
			return s.emit(agent.Event{Kind: agent.EventStepDone, Usage: toUsage(ev.Message.Usage)})
		}

	case "rate_limit_event":
		s.a.rememberQuota(toQuota(ev.RateLimit))

	case "result":
		// Uma notificação de tarefa pode seguir o result e abrir outro
		// turno: o veredito usa o último result, emitido após o wait.
		s.result = ev
	}
	return true
}

func (s *turnStream) ensureInit() bool {
	if s.initSent {
		return true
	}
	s.initSent = true
	return s.emit(agent.Event{Kind: agent.EventInit})
}

// emit entrega ev com o SessionID corrente, desistindo se o ctx do
// chamador for cancelado.
func (s *turnStream) emit(ev agent.Event) bool {
	ev.SessionID = s.sessionID
	select {
	case s.ch <- ev:
		return true
	case <-s.ctx.Done():
		return false
	}
}

// verdict escolhe o único evento terminal a partir do result.
func (a *Agent) verdict(reqSessionID string, res *wireEvent, denied []wireDenial, exitCode int, stderr string) agent.Event {
	if err := a.classifyResult(reqSessionID, res, denied, stderr); err != nil {
		return agent.Event{Kind: agent.EventError, Err: err}
	}
	if exitCode != 0 {
		return agent.Event{Kind: agent.EventError, Err: &AgentFailedError{ExitCode: exitCode, Stderr: stderr}}
	}
	return agent.Event{
		Kind:     agent.EventResult,
		Text:     res.Result,
		Usage:    toUsage(res.Usage),
		Duration: fromMillis(res.DurationMS),
	}
}

// classifyResult devolve nil para um result de sucesso sem negações.
func (a *Agent) classifyResult(reqSessionID string, res *wireEvent, denied []wireDenial, stderr string) error {
	detail := strings.Join(res.Errors, "; ")
	if detail == "" && res.IsError {
		detail = res.Result
	}

	if reqSessionID != "" && (res.StartupFailure == "resume_target_not_found" || isNotFound(detail)) {
		return &ConversationNotFoundError{SessionID: reqSessionID, Detail: detail}
	}
	if res.IsError || res.Subtype != "success" {
		if isAuthFailure(res.apiStatus(), detail+" "+stderr) {
			return &AuthError{Detail: detail}
		}
		kind := ErrAgentFailed
		if res.Subtype == "error_max_turns" {
			kind = ErrMaxTurns
		}
		return &ResultError{Kind: kind, Subtype: res.Subtype, Message: detail}
	}
	return a.permissionError(append(append([]wireDenial(nil), res.PermissionDenials...), denied...))
}

// permissionError monta o erro tipado a partir das negações do turno.
func (a *Agent) permissionError(denials []wireDenial) error {
	if len(denials) == 0 {
		return nil
	}
	var tools, commands []string
	for _, d := range denials {
		if cmd := strings.TrimSpace(d.ToolInput.Command); cmd != "" {
			commands = appendUnique(commands, cmd)
		} else if name := strings.TrimSpace(d.ToolName); name != "" {
			tools = appendUnique(tools, name)
		}
	}
	return &PermissionDeniedError{Tools: tools, Commands: commands, Rules: a.allowRulesSnapshot()}
}

// exitError classifica uma saída sem result.
func exitError(reqSessionID string, sawInit bool, exitCode int, stderr string) error {
	if reqSessionID != "" && !sawInit && isNotFound(stderr) {
		return &ConversationNotFoundError{SessionID: reqSessionID, Detail: stderr}
	}
	if isAuthFailure("", stderr) {
		return &AuthError{Detail: stderr}
	}
	return &AgentFailedError{ExitCode: exitCode, Stderr: stderr}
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
