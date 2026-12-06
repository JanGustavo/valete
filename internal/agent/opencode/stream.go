// Package opencode implementa o adapter agent.Agent para o OpenCode CLI
// (opencode run --format json), compatível com v1.x e v2.x.
package opencode

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"sync/atomic"
	"time"

	"github.com/jangustavo/valete/internal/agent"
)

// maxLineBytes é o limite por linha do stream (8 MiB): saídas de ferramentas
// podem ser longas.
const maxLineBytes = 8 << 20

var _ agent.Agent = (*Agent)(nil)

// Send implementa agent.Agent executando um turno único do opencode.
func (a *Agent) Send(ctx context.Context, req agent.Request) (<-chan agent.Event, error) {
	major, err := a.detectMajorVersion(ctx)
	if err != nil {
		return nil, fmt.Errorf("opencode: detectar versão: %w", err)
	}
	args, env, err := a.argsAndEnv(req, major)
	if err != nil {
		return nil, err
	}
	dir := a.directory(req)
	if m, _ := a.resolveModelAndEffort(req); m != "" {
		a.rememberModel(m)
	}

	log, err := a.openTurnLog(a.nextTurn(), dir, args)
	if err != nil {
		return nil, fmt.Errorf("opencode: preparar log do turno: %w", err)
	}

	turnCtx, cancel := context.WithCancel(ctx)
	var timedOut atomic.Bool
	var idleTimer *time.Timer
	if a.turnTimeout > 0 {
		idleTimer = time.AfterFunc(a.turnTimeout, func() {
			timedOut.Store(true)
			cancel()
		})
	}
	stdout, wait, err := a.runner.Start(turnCtx, args, dir, env)
	if err != nil {
		if idleTimer != nil {
			idleTimer.Stop()
		}
		cancel()
		log.finish(-1, err.Error())
		log.close()
		return nil, fmt.Errorf("opencode: iniciar processo: %w", a.startError(err))
	}

	ch := make(chan agent.Event)
	go func() {
		defer close(ch)
		if idleTimer != nil {
			defer idleTimer.Stop()
		}
		defer cancel()
		defer stdout.Close()
		defer log.close()
		s := &turnStream{
			a:         a,
			ctx:       ctx,
			turnCtx:   turnCtx,
			idleTimer: idleTimer,
			timedOut:  &timedOut,
			req:       req,
			ch:        ch,
			log:       log,
			sessionID: req.SessionID,
			tools:     make(map[string]bool),
		}
		s.run(stdout, wait)
	}()
	return ch, nil
}

type deniedAction struct {
	tool    string
	command string
}

// turnStream guarda o estado de leitura de um turno do OpenCode.
type turnStream struct {
	a         *Agent
	ctx       context.Context // ctx do chamador: emissões respeitam só ele
	turnCtx   context.Context // ctx do processo, cancelado no timeout de inatividade
	idleTimer *time.Timer
	timedOut  *atomic.Bool
	req       agent.Request
	ch        chan<- agent.Event
	log       *turnLog

	sessionID  string
	initSent   bool
	sawEvent   bool
	sawFinish  bool
	firstTS    int64
	lastTS     int64
	lastMsgID  string
	textBuf    strings.Builder
	totalUsage agent.Usage
	hasUsage   bool
	streamErr  *wireError
	tools      map[string]bool
	denied     []deniedAction
}

func (s *turnStream) run(stdout io.ReadCloser, wait WaitFunc) {
	stop := make(chan struct{})
	defer close(stop)
	go func() {
		select {
		case <-s.turnCtx.Done():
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
		if s.idleTimer != nil {
			s.idleTimer.Reset(s.a.turnTimeout)
		}
		s.log.line(scanner.Bytes())

		var ev wireEvent
		if err := json.Unmarshal(scanner.Bytes(), &ev); err != nil {
			continue // linha não-JSON (ex.: banner/log): ignora
		}
		if ev.Type == "" {
			continue
		}
		if !s.handle(&ev) {
			break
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

	s.collectStderrDenials(stderr)
	s.emit(s.verdict(exitCode, stderr, scanErr, waitErr))
}

func (s *turnStream) handle(ev *wireEvent) bool {
	if sid := ev.session(); sid != "" {
		s.sessionID = sid
	}
	if ev.Timestamp > 0 {
		if s.firstTS == 0 || ev.Timestamp < s.firstTS {
			s.firstTS = ev.Timestamp
		}
		if ev.Timestamp > s.lastTS {
			s.lastTS = ev.Timestamp
		}
	}
	s.sawEvent = true

	switch ev.Type {
	case "step_start":
		return s.ensureInit()

	case "reasoning":
		if !s.ensureInit() {
			return false
		}
		if ev.Part != nil && ev.Part.Text != "" {
			return s.emit(agent.Event{Kind: agent.EventThinking, Text: ev.Part.Text})
		}
		return true

	case "text":
		if !s.ensureInit() {
			return false
		}
		if ev.Part == nil || ev.Part.Text == "" {
			return true
		}
		s.appendText(ev.Part.MessageID, ev.Part.Text)
		return s.emit(agent.Event{Kind: agent.EventText, Text: ev.Part.Text})

	case "tool_use":
		if !s.ensureInit() {
			return false
		}
		if ev.Part == nil {
			return true
		}
		var in wireToolInput
		if ev.Part.State != nil {
			in = ev.Part.State.Input
			if strings.EqualFold(ev.Part.State.Status, "error") && isPermissionFailure(ev.Part.State.Error) {
				s.denied = append(s.denied, deniedAction{
					tool:    ev.Part.Tool,
					command: strings.TrimSpace(in.Command),
				})
			}
		}
		id := ev.Part.uniqueID()
		if id == "" || !s.tools[id] {
			if id != "" {
				s.tools[id] = true
			}
			return s.emit(agent.Event{Kind: agent.EventTool, Text: toolSummary(ev.Part.Tool, in)})
		}

	case "step_finish":
		if !s.ensureInit() {
			return false
		}
		s.sawFinish = true
		if ev.Part != nil && ev.Part.Tokens != nil {
			u := toUsage(ev.Part.Tokens)
			addUsage(&s.totalUsage, u)
			s.hasUsage = true
			return s.emit(agent.Event{Kind: agent.EventStepDone, Usage: u})
		}

	case "error":
		if ev.Error != nil {
			s.streamErr = ev.Error
		} else {
			s.streamErr = &wireError{Type: "error", Message: "erro desconhecido no stream"}
		}
	}
	return true
}

func (s *turnStream) appendText(msgID, text string) {
	if s.textBuf.Len() > 0 && msgID != "" && s.lastMsgID != "" && msgID != s.lastMsgID {
		if !strings.HasSuffix(s.textBuf.String(), "\n") {
			s.textBuf.WriteByte('\n')
		}
	}
	if msgID != "" {
		s.lastMsgID = msgID
	}
	s.textBuf.WriteString(text)
}

func (s *turnStream) ensureInit() bool {
	if s.initSent {
		return true
	}
	s.initSent = true
	return s.emit(agent.Event{Kind: agent.EventInit})
}

func (s *turnStream) emit(ev agent.Event) bool {
	ev.SessionID = s.sessionID
	select {
	case s.ch <- ev:
		return true
	case <-s.ctx.Done():
		return false
	}
}

var stderrPermRe = regexp.MustCompile(`permission requested:\s*([A-Za-z0-9_.-]+)(?:\s*\(([^)]*)\))?`)

// collectStderrDenials captura linhas do tipo
// "! permission requested: shell (uname -a); auto-rejecting" no stderr caso
// o evento tool_use não tenha trazido o erro.
func (s *turnStream) collectStderrDenials(stderr string) {
	if len(s.denied) > 0 || stderr == "" {
		return
	}
	for _, m := range stderrPermRe.FindAllStringSubmatch(stderr, -1) {
		tool := strings.TrimSpace(m[1])
		cmd := ""
		if len(m) > 2 {
			cmd = strings.TrimSpace(m[2])
		}
		if tool != "" || cmd != "" {
			s.denied = append(s.denied, deniedAction{tool: tool, command: cmd})
		}
	}
}

func (s *turnStream) verdict(exitCode int, stderr string, scanErr, waitErr error) agent.Event {
	if (s.timedOut != nil && s.timedOut.Load()) || errors.Is(s.turnCtx.Err(), context.DeadlineExceeded) {
		return agent.Event{Kind: agent.EventError, Err: fmt.Errorf("%w (%s sem atividade)", ErrTimeout, s.a.turnTimeout)}
	}
	if s.streamErr != nil {
		return agent.Event{Kind: agent.EventError, Err: classifyStreamError(s.req.SessionID, s.streamErr, stderr)}
	}
	if len(s.denied) > 0 {
		return agent.Event{Kind: agent.EventError, Err: s.a.permissionError(s.denied)}
	}
	if scanErr != nil {
		return agent.Event{Kind: agent.EventError, Err: fmt.Errorf("opencode: ler stream: %w", scanErr)}
	}
	if waitErr != nil {
		return agent.Event{Kind: agent.EventError, Err: fmt.Errorf("opencode: aguardar processo: %w", waitErr)}
	}
	if exitCode != 0 {
		return agent.Event{Kind: agent.EventError, Err: exitError(s.req.SessionID, s.sawEvent, exitCode, stderr)}
	}
	if !s.sawEvent {
		return agent.Event{Kind: agent.EventError, Err: errors.New("opencode: stream terminou sem eventos")}
	}

	var usage *agent.Usage
	if s.hasUsage {
		u := s.totalUsage
		usage = &u
	}
	return agent.Event{
		Kind:     agent.EventResult,
		Text:     s.textBuf.String(),
		Usage:    usage,
		Duration: durationFromTimestamps(s.firstTS, s.lastTS),
	}
}

func classifyStreamError(reqSessionID string, we *wireError, stderr string) error {
	code := we.code()
	msg := we.msg()
	status := we.statusCode()

	if reqSessionID != "" && isNotFound(code+" "+msg+" "+stderr) {
		return &ConversationNotFoundError{SessionID: reqSessionID, Detail: msg}
	}
	if isAuthFailure(status, code, msg+" "+stderr) {
		return &AuthError{Detail: msg}
	}
	if isRateLimitFailure(status, code, msg) {
		return &RateLimitError{
			Code:       code,
			Message:    msg,
			RetryAfter: time.Duration(we.RetryAfterMS) * time.Millisecond,
		}
	}
	return &StreamError{Code: code, Message: msg}
}

func (a *Agent) permissionError(denials []deniedAction) error {
	var tools, commands []string
	for _, d := range denials {
		if d.command != "" {
			commands = appendUnique(commands, d.command)
		} else if d.tool != "" {
			tools = appendUnique(tools, d.tool)
		}
	}
	return &PermissionDeniedError{Tools: tools, Commands: commands, Rules: a.allowRulesSnapshot()}
}

func exitError(reqSessionID string, sawEvent bool, exitCode int, stderr string) error {
	if reqSessionID != "" && !sawEvent && isNotFound(stderr) {
		return &ConversationNotFoundError{SessionID: reqSessionID, Detail: stderr}
	}
	if isAuthFailure(0, "", stderr) {
		return &AuthError{Detail: stderr}
	}
	return &AgentFailedError{ExitCode: exitCode, Stderr: stderr}
}

func appendUnique(values []string, value string) []string {
	for _, existing := range values {
		if existing == value {
			return values
		}
	}
	return append(values, value)
}
