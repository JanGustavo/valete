package orchestrator

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jangustavo/valete/internal/agent"
	"github.com/jangustavo/valete/internal/agent/fake"
	"github.com/jangustavo/valete/internal/handoff"
	"github.com/jangustavo/valete/internal/state"
)

func TestRunApprovesFirstAttempt(t *testing.T) {
	dev := &devAgent{Agent: fake.New(fake.Config{
		Replies: []fake.Reply{{Text: "implementado", Usage: &agent.Usage{Total: 10}}},
	})}
	f := newFixture(t, dev, []string{passedReport}, 3)

	ch, err := f.o.Run(context.Background(), "implementar X")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	events := drain(t, ch)

	if got := finalStatus(events); got != state.StatusCompleted {
		t.Fatalf("status final = %q, quer %q", got, state.StatusCompleted)
	}
	if n := countKind(events, EventAttempt); n != 1 {
		t.Fatalf("eventos attempt = %d, quer 1", n)
	}
	if n := countKind(events, EventUsage); n != 1 {
		t.Fatalf("eventos usage = %d, quer 1", n)
	}

	task := onlyTask(t, f.store)
	if task.Status != state.StatusCompleted {
		t.Fatalf("task.Status = %q, quer %q", task.Status, state.StatusCompleted)
	}
	if task.Attempts != 1 {
		t.Fatalf("task.Attempts = %d, quer 1", task.Attempts)
	}
	if task.DevSession == "" || task.QASession == "" {
		t.Fatalf("sessões vazias: dev=%q qa=%q", task.DevSession, task.QASession)
	}
	if brief := readBrief(t, f.root, task.ID); !strings.Contains(brief, "implementado") {
		t.Fatalf("brief sem o texto do Dev: %q", brief)
	}
	if dev.calls() != 1 || f.qa.callCount() != 1 {
		t.Fatalf("chamadas dev=%d qa=%d, quer 1 e 1", dev.calls(), f.qa.callCount())
	}
}

func TestRunFailsThenPasses(t *testing.T) {
	dev := &devAgent{Agent: fake.New(fake.Config{
		Replies: []fake.Reply{{Text: "v1"}, {Text: "v2 corrigido"}},
	})}
	f := newFixture(t, dev, []string{failedReport, passedReport}, 3)

	ch, err := f.o.Run(context.Background(), "corrigir parser")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	events := drain(t, ch)

	if got := finalStatus(events); got != state.StatusCompleted {
		t.Fatalf("status final = %q, quer %q", got, state.StatusCompleted)
	}
	task := onlyTask(t, f.store)
	if task.Attempts != 2 {
		t.Fatalf("task.Attempts = %d, quer 2", task.Attempts)
	}
	if dev.calls() != 2 {
		t.Fatalf("chamadas dev = %d, quer 2", dev.calls())
	}
	if f.qa.callCount() != 2 {
		t.Fatalf("chamadas qa = %d, quer 2", f.qa.callCount())
	}
	if p := dev.promptAt(1); !strings.Contains(p, "bug no parser") {
		t.Fatalf("segundo prompt do Dev sem o problema do QA: %q", p)
	}
	if brief := readBrief(t, f.root, task.ID); !strings.Contains(brief, "v2 corrigido") {
		t.Fatalf("brief final = %q", brief)
	}
}

func TestRunExhaustsAttempts(t *testing.T) {
	dev := &devAgent{Agent: fake.New(fake.Config{Replies: []fake.Reply{{Text: "tentativa"}}})}
	f := newFixture(t, dev, []string{failedReport}, 2)

	ch, err := f.o.Run(context.Background(), "nunca passa")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	events := drain(t, ch)

	if got := finalStatus(events); got != state.StatusFailed {
		t.Fatalf("status final = %q, quer %q", got, state.StatusFailed)
	}
	if n := countKind(events, EventAttempt); n != 2 {
		t.Fatalf("eventos attempt = %d, quer 2", n)
	}
	hasFailure := false
	for _, ev := range events {
		if ev.Kind == EventError && ev.Err != nil {
			hasFailure = true
			break
		}
	}
	if !hasFailure {
		t.Fatal("nenhum evento error emitido")
	}

	task := onlyTask(t, f.store)
	if task.Status != state.StatusFailed {
		t.Fatalf("task.Status = %q, quer %q", task.Status, state.StatusFailed)
	}
	if task.Attempts != 2 {
		t.Fatalf("task.Attempts = %d, quer 2", task.Attempts)
	}
}

func TestRunTimeout(t *testing.T) {
	dev := &devAgent{Agent: fake.New(fake.Config{
		Replies: []fake.Reply{{Text: "tarde demais"}},
		Delay:   200 * time.Millisecond,
	})}
	f := newFixture(t, dev, []string{passedReport}, 3)
	f.o.Timeout = 50 * time.Millisecond

	start := time.Now()
	ch, err := f.o.Run(context.Background(), "demorada")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	events := drain(t, ch)
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("Run levou %s, quer encerrar no timeout", elapsed)
	}

	if got := finalStatus(events); got != state.StatusFailed {
		t.Fatalf("status final = %q, quer %q", got, state.StatusFailed)
	}
	if !hasError(events, context.DeadlineExceeded) {
		t.Fatalf("erro final não é deadline: %+v", events)
	}
	if task := onlyTask(t, f.store); task.Status != state.StatusFailed {
		t.Fatalf("task.Status = %q, quer %q", task.Status, state.StatusFailed)
	}
}

func TestRunCanceled(t *testing.T) {
	dev := &devAgent{Agent: fake.New(fake.Config{
		Replies: []fake.Reply{{Text: "não termina"}},
		Delay:   200 * time.Millisecond,
	})}
	f := newFixture(t, dev, []string{passedReport}, 3)

	ctx, cancel := context.WithCancel(context.Background())
	ch, err := f.o.Run(ctx, "cancelar")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	select {
	case <-ch:
	case <-time.After(time.Second):
		t.Fatal("nenhum evento antes do cancelamento")
	}
	cancel()

	events := drain(t, ch)
	if !hasError(events, context.Canceled) {
		t.Fatalf("erro final não é cancelamento: %+v", events)
	}
	if task := onlyTask(t, f.store); task.Status != state.StatusFailed {
		t.Fatalf("task.Status = %q, quer %q", task.Status, state.StatusFailed)
	}
}

func TestRunValidation(t *testing.T) {
	o := &Orchestrator{}
	if _, err := o.Run(context.Background(), "x"); err == nil {
		t.Fatal("Run sem configuração: erro esperado")
	}
}

func TestRunCompletesWithinTaskTimeout(t *testing.T) {
	dev := &devAgent{Agent: fake.New(fake.Config{
		Replies: []fake.Reply{{Text: "implementado"}},
		Delay:   time.Second,
	})}
	f := newFixture(t, dev, []string{passedReport}, 1)
	f.o.Timeout = 5 * time.Second

	start := time.Now()
	ch, err := f.o.Run(context.Background(), "cabe no timeout")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	events := drain(t, ch)
	elapsed := time.Since(start)

	if elapsed >= 5*time.Second {
		t.Fatalf("Run levou %s, deveria completar antes do timeout de 5s", elapsed)
	}
	if got := finalStatus(events); got != state.StatusCompleted {
		t.Fatalf("status final = %q, quer %q (eventos: %+v)", got, state.StatusCompleted, events)
	}
	if task := onlyTask(t, f.store); task.Status != state.StatusCompleted {
		t.Fatalf("task.Status = %q, quer %q", task.Status, state.StatusCompleted)
	}
}

func TestRunTimeoutCauseIsVisible(t *testing.T) {
	dev := &devAgent{Agent: fake.New(fake.Config{
		Replies: []fake.Reply{{Text: "tarde demais"}},
		Delay:   time.Second,
	})}
	f := newFixture(t, dev, []string{passedReport}, 1)
	f.o.Timeout = 500 * time.Millisecond

	start := time.Now()
	ch, err := f.o.Run(context.Background(), "estoura o timeout")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	events := drain(t, ch)
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("Run levou %s, quer encerrar no timeout de 500ms", elapsed)
	}

	if got := finalStatus(events); got != state.StatusFailed {
		t.Fatalf("status final = %q, quer %q", got, state.StatusFailed)
	}

	found := false
	for _, ev := range events {
		if ev.Kind == EventError && ev.Err != nil &&
			errors.Is(ev.Err, context.DeadlineExceeded) &&
			strings.Contains(ev.Err.Error(), "timeout") {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("causa timeout não visível nos eventos: %+v", events)
	}
	if task := onlyTask(t, f.store); task.Status != state.StatusFailed {
		t.Fatalf("task.Status = %q, quer %q", task.Status, state.StatusFailed)
	}
}

func TestRunDevFailureShowsCause(t *testing.T) {
	dev := &devAgent{Agent: fake.New(fake.Config{
		Replies: []fake.Reply{{Text: "não deveria responder"}},
		FailAt:  1,
	})}
	f := newFixture(t, dev, []string{passedReport}, 1)

	ch, err := f.o.Run(context.Background(), "dev falha")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	events := drain(t, ch)

	if got := finalStatus(events); got != state.StatusFailed {
		t.Fatalf("status final = %q, quer %q", got, state.StatusFailed)
	}
	if !hasError(events, fake.ErrFailure) {
		t.Fatalf("nenhum evento com a causa do FakeAgent: %+v", events)
	}

	last := lastErrorEvent(t, events)
	msg := last.Err.Error()
	for _, want := range []string{"dev falhou na tentativa 1", "fake: chamada 1"} {
		if !strings.Contains(msg, want) {
			t.Fatalf("causa final %q sem %q", msg, want)
		}
	}

	roleErr := errorEventForRole(t, events, "dev")
	for _, want := range []string{"dev", "tentativa 1", "fake: chamada 1"} {
		if !strings.Contains(roleErr.Err.Error(), want) {
			t.Fatalf("causa do dev %q sem %q", roleErr.Err, want)
		}
	}
	if roleErr.Attempt != 1 {
		t.Fatalf("attempt = %d, quer 1", roleErr.Attempt)
	}

	final := lastStateEvent(t, events)
	if final.Err == nil || !strings.Contains(final.Err.Error(), "dev falhou na tentativa 1") {
		t.Fatalf("estado final sem a causa do dev: %+v", final)
	}
}

func TestRunQAFailureShowsCause(t *testing.T) {
	root := t.TempDir()
	qa := &qaAgent{
		Agent:   fake.New(fake.Config{Replies: []fake.Reply{{Text: "x"}}, FailAt: 1}),
		root:    root,
		reports: []string{passedReport},
	}
	store := state.NewFileStore(root)
	o := &Orchestrator{
		Dev:         fake.New(fake.Config{Replies: []fake.Reply{{Text: "implementado"}}}),
		QA:          qa,
		Store:       store,
		Handoff:     handoff.New(root),
		MaxAttempts: 1,
	}

	ch, err := o.Run(context.Background(), "qa falha")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	events := drain(t, ch)

	if got := finalStatus(events); got != state.StatusFailed {
		t.Fatalf("status final = %q, quer %q", got, state.StatusFailed)
	}
	if !hasError(events, fake.ErrFailure) {
		t.Fatalf("nenhum evento com a causa do FakeAgent: %+v", events)
	}

	roleErr := errorEventForRole(t, events, "qa")
	for _, want := range []string{"qa", "tentativa 1", "fake: chamada 1"} {
		if !strings.Contains(roleErr.Err.Error(), want) {
			t.Fatalf("causa do qa %q sem %q", roleErr.Err, want)
		}
	}
	if roleErr.Attempt != 1 {
		t.Fatalf("attempt = %d, quer 1", roleErr.Attempt)
	}

	last := lastErrorEvent(t, events)
	if !strings.Contains(last.Err.Error(), "qa falhou na tentativa 1") {
		t.Fatalf("causa final %q sem a falha do qa", last.Err)
	}
}

func lastErrorEvent(t *testing.T, events []Event) Event {
	t.Helper()
	for i := len(events) - 1; i >= 0; i-- {
		if events[i].Kind == EventError {
			return events[i]
		}
	}
	t.Fatalf("nenhum EventError em %+v", events)
	return Event{}
}

func errorEventForRole(t *testing.T, events []Event, role string) Event {
	t.Helper()
	for _, ev := range events {
		if ev.Kind == EventError && ev.Role == role {
			return ev
		}
	}
	t.Fatalf("nenhum EventError do papel %q em %+v", role, events)
	return Event{}
}

func lastStateEvent(t *testing.T, events []Event) Event {
	t.Helper()
	var last Event
	for _, ev := range events {
		if ev.Kind == EventState {
			last = ev
		}
	}
	return last
}

func TestQAPromptAsksToInspectAndTest(t *testing.T) {
	prompt := qaPrompt(state.Task{ID: "t1", Goal: "implementar X"})
	for _, want := range []string{
		"Se envolver código, verifique usando somente: go build, go vet, go test, gofmt -l, ls, cat, grep, head, tail.",
		"valide a entrega do Dev, registrada no brief, contra cada exigência do objetivo e NÃO rode build nem testes",
		"não use sed, awk nem pipes",
		"Rode comandos simples, um por vez.",
		"Se um comando for negado, diga no report qual foi e use status: failed.",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("prompt do QA sem %q:\n%s", want, prompt)
		}
	}
}

func TestDevPromptGuidance(t *testing.T) {
	prompt := devPrompt("implementar X", 1, 3, nil, "")
	for _, want := range []string{
		"Se a tarefa for de código: comece pelo código",
		"Se não for de código (texto, pesquisa, naming, documento, análise): não altere arquivos do projeto nem rode build/testes",
		"entregue o resultado completo",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("prompt do Dev sem %q:\n%s", want, prompt)
		}
	}
}

// newReportlessFixture monta um orquestrador cujo QA nunca grava report.md.
func newReportlessFixture(t *testing.T, qa agent.Agent) *Orchestrator {
	t.Helper()
	root := t.TempDir()
	return &Orchestrator{
		Dev: fake.New(fake.Config{
			Replies: []fake.Reply{{Text: "implementado"}},
		}),
		QA:          qa,
		Store:       state.NewFileStore(root),
		Handoff:     handoff.New(root),
		MaxAttempts: 1,
		LogDir:      filepath.Join(root, ".valete", "logs"),
	}
}

func TestRunQAWithoutReportExplainsCause(t *testing.T) {
	qa := fake.New(fake.Config{Replies: []fake.Reply{{Text: "validado"}}})
	o := newReportlessFixture(t, qa)

	ch, err := o.Run(context.Background(), "sem report")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	events := drain(t, ch)

	if got := finalStatus(events); got != state.StatusFailed {
		t.Fatalf("status final = %q, quer %q", got, state.StatusFailed)
	}

	last := lastErrorEvent(t, events)
	msg := last.Err.Error()
	for _, want := range []string{
		"o QA terminou sem gravar report.md",
		".valete/logs",
	} {
		if !strings.Contains(msg, want) {
			t.Fatalf("causa %q sem %q", msg, want)
		}
	}
}

func TestRunQAErrorWithoutReportIncludesBothCauses(t *testing.T) {
	qa := fake.New(fake.Config{
		Replies: []fake.Reply{{Text: "não deveria responder"}},
		FailAt:  1,
	})
	o := newReportlessFixture(t, qa)

	ch, err := o.Run(context.Background(), "qa falha sem report")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	events := drain(t, ch)

	last := lastErrorEvent(t, events)
	msg := last.Err.Error()
	for _, want := range []string{
		"o QA terminou sem gravar report.md",
		"fake: chamada 1",
		"qa falhou na tentativa 1",
		".valete/logs",
	} {
		if !strings.Contains(msg, want) {
			t.Fatalf("causa %q sem %q", msg, want)
		}
	}
	if !errors.Is(errorEventForRole(t, events, "qa").Err, fake.ErrFailure) {
		t.Fatalf("evento do qa perdeu a causa fake.ErrFailure")
	}
}

func TestPersistentQASessionAndProjectContextAcrossTasks(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	store := state.NewFileStore(root)
	h := handoff.New(root)
	if err := h.WriteContext(ctx, "# Regras\nRegra crítica: pagamento exige idempotência.\n"); err != nil {
		t.Fatalf("WriteContext: %v", err)
	}
	if err := h.WriteRoleContext(ctx, handoff.ContextDev, "# Dev\n- Regra só do Dev: usar decimal\n"); err != nil {
		t.Fatalf("WriteRoleContext dev: %v", err)
	}
	if err := h.WriteRoleContext(ctx, handoff.ContextQA, "# QA\n- Regra só do QA: testar estorno\n"); err != nil {
		t.Fatalf("WriteRoleContext qa: %v", err)
	}

	dev := &scriptedAgent{
		name: "dev-cli",
		fn: func(call int, _ agent.Request) []agent.Event {
			return []agent.Event{
				{Kind: agent.EventInit, SessionID: "dev-sess"},
				{Kind: agent.EventResult, Text: "ok dev"},
			}
		},
	}
	qa := &scriptedAgent{
		name: "qa-macro",
		fn: func(call int, req agent.Request) []agent.Event {
			writeReportFromPrompt(t, root, req.Prompt, passedReport)
			sid := req.SessionID
			if sid == "" {
				sid = "qa-proj-1"
			}
			return []agent.Event{
				{Kind: agent.EventInit, SessionID: sid},
				{Kind: agent.EventResult, Text: "ok qa"},
			}
		},
	}
	o := &Orchestrator{Dev: dev, QA: qa, Store: store, Handoff: h, MaxAttempts: 2}

	// Tarefa 1: cria sessão macro de QA e propaga .valete/context.md para Dev e QA.
	ch1, err := o.Run(ctx, "tarefa 1")
	if err != nil {
		t.Fatalf("Run 1: %v", err)
	}
	if st := finalStatus(drain(t, ch1)); st != state.StatusCompleted {
		t.Fatalf("status 1 = %q", st)
	}
	if !strings.Contains(dev.reqs[0].Prompt, "Regra crítica: pagamento exige idempotência.") ||
		!strings.Contains(dev.reqs[0].Prompt, "Regra só do Dev: usar decimal") ||
		strings.Contains(dev.reqs[0].Prompt, "Regra só do QA") {
		t.Fatalf("contexto do dev incorreto:\n%s", dev.reqs[0].Prompt)
	}
	if !strings.Contains(qa.reqs[0].Prompt, "Regra crítica: pagamento exige idempotência.") ||
		!strings.Contains(qa.reqs[0].Prompt, "Regra só do QA: testar estorno") ||
		strings.Contains(qa.reqs[0].Prompt, "Regra só do Dev") {
		t.Fatalf("contexto do qa incorreto:\n%s", qa.reqs[0].Prompt)
	}
	if saved, _ := store.GetProjectQASession(ctx, "qa-macro"); saved != "qa-proj-1" {
		t.Fatalf("ProjectQASession = %q, quer qa-proj-1", saved)
	}

	// Tarefa 2: Dev recebe sessão vazia; QA retoma qa-proj-1 com indicação de sessão contínua.
	ch2, err := o.Run(ctx, "tarefa 2")
	if err != nil {
		t.Fatalf("Run 2: %v", err)
	}
	if st := finalStatus(drain(t, ch2)); st != state.StatusCompleted {
		t.Fatalf("status 2 = %q", st)
	}
	if dev.reqs[1].SessionID != "" {
		t.Fatalf("dev na tarefa 2 deveria iniciar limpo, obteve %q", dev.reqs[1].SessionID)
	}
	if qa.reqs[1].SessionID != "qa-proj-1" {
		t.Fatalf("qa na tarefa 2 deveria retomar qa-proj-1, obteve %q", qa.reqs[1].SessionID)
	}
	if !strings.Contains(qa.reqs[1].Prompt, "sessão contínua de QA") {
		t.Fatalf("prompt do qa deveria sinalizar sessão contínua:\n%s", qa.reqs[1].Prompt)
	}

	// Agente diferente não herda sessão de outro CLI.
	otherQA := &scriptedAgent{
		name: "outro-qa",
		fn: func(_ int, req agent.Request) []agent.Event {
			writeReportFromPrompt(t, root, req.Prompt, passedReport)
			return []agent.Event{
				{Kind: agent.EventInit, SessionID: "outro-1"},
				{Kind: agent.EventResult, Text: "ok"},
			}
		},
	}
	o2 := &Orchestrator{Dev: dev, QA: otherQA, Store: store, Handoff: h}
	ch3, err := o2.Run(ctx, "tarefa 3")
	if err != nil {
		t.Fatalf("Run 3: %v", err)
	}
	drain(t, ch3)
	if otherQA.reqs[0].SessionID != "" {
		t.Fatalf("agente distinto recebeu sessão herdada %q", otherQA.reqs[0].SessionID)
	}
}

func TestPersistentQASessionResetsOnMissingConversation(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	store := state.NewFileStore(root)
	if err := store.SaveProjectQASession(ctx, "qa-macro", "qa-expirada"); err != nil {
		t.Fatalf("SaveProjectQASession: %v", err)
	}

	dev := fake.New(fake.Config{Replies: []fake.Reply{{Text: "ok"}, {Text: "ok2"}}})
	qa := &scriptedAgent{
		name: "qa-macro",
		fn: func(call int, req agent.Request) []agent.Event {
			if call == 1 {
				return []agent.Event{{Kind: agent.EventError, Err: missingConvErr{msg: "conversa ausente"}}}
			}
			_ = writeReport(root, passedReport)
			return []agent.Event{
				{Kind: agent.EventInit, SessionID: "qa-nova"},
				{Kind: agent.EventResult, Text: "ok"},
			}
		},
	}
	o := &Orchestrator{Dev: dev, QA: qa, Store: store, Handoff: handoff.New(root), MaxAttempts: 2}
	ch, err := o.Run(ctx, "recuperar qa")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if st := finalStatus(drain(t, ch)); st != state.StatusCompleted {
		t.Fatalf("status = %q, quer COMPLETED", st)
	}
	if qa.reqs[0].SessionID != "qa-expirada" || qa.reqs[1].SessionID != "" {
		t.Fatalf("sessões QA inesperadas: call1=%q call2=%q", qa.reqs[0].SessionID, qa.reqs[1].SessionID)
	}
	if saved, _ := store.GetProjectQASession(ctx, "qa-macro"); saved != "qa-nova" {
		t.Fatalf("sessão salva = %q, quer qa-nova", saved)
	}
}

func writeReportFromPrompt(t *testing.T, root, prompt, content string) {
	t.Helper()
	for _, line := range strings.Split(prompt, "\n") {
		if strings.HasPrefix(line, "Brief: ") {
			briefRel := strings.TrimSpace(strings.TrimPrefix(line, "Brief: "))
			reportPath := filepath.Join(root, filepath.Dir(briefRel), "report.md")
			if err := os.WriteFile(reportPath, []byte(content), 0o644); err != nil {
				t.Fatalf("writeReportFromPrompt: %v", err)
			}
			return
		}
	}
	t.Fatalf("Brief path não encontrado no prompt:\n%s", prompt)
}

// A dica de retomada cita as regras com segurança para o shell e mostra
// como liberar de vez no .valete/config.json.
func TestResumeHintSuggestsSafeRulesAndConfig(t *testing.T) {
	o := &Orchestrator{}
	err := o.withResumeHint("t9", fakeDenied{rules: []string{"sed -n", "echo $p"}})
	msg := err.Error()
	for _, want := range []string{
		`valete resume t9 --allow "sed -n" --allow 'echo $p'`,
		`"allow": ["sed -n", "echo $p"] ao papel em .valete/config.json`,
	} {
		if !strings.Contains(msg, want) {
			t.Fatalf("dica sem %q:\n%s", want, msg)
		}
	}
}

type fakeDenied struct{ rules []string }

func (fakeDenied) Error() string                { return "negado" }
func (fakeDenied) PermissionDenied() bool       { return true }
func (f fakeDenied) AllowSuggestions() []string { return f.rules }
