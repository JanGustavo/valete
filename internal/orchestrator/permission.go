package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jangustavo/valete/internal/agent"
	"github.com/jangustavo/valete/internal/state"
)

// PermissionDecision representa a resposta do usuário a um pedido de permissão.
type PermissionDecision int

const (
	PermissionDeny PermissionDecision = iota
	PermissionAllowOnce
	PermissionAllowAlways
	PermissionAllowAll
)

// PermissionRequest descreve uma permissão negada no modo headless que aguarda
// aprovação interativa da TUI. Respond deve ter buffer >= 1.
type PermissionRequest struct {
	TaskID    string
	Role      string
	AgentName string
	Rules     []string
	Summary   string
	Respond   chan<- PermissionDecision
}

func isPermissionDeniedError(err error) (permissionDeniedError, bool) {
	var denied permissionDeniedError
	if errors.As(err, &denied) && denied.PermissionDenied() {
		return denied, true
	}
	return nil, false
}

func permissionSummary(err error) string {
	if err == nil {
		return ""
	}
	return strings.TrimSpace(err.Error())
}

func continuationPrompt(rules []string, decision PermissionDecision) string {
	if decision == PermissionAllowAll || len(rules) == 0 {
		return "Permissão concedida pelo usuário. Continue exatamente de onde parou usando os comandos e leituras necessários."
	}
	return fmt.Sprintf("Permissão concedida pelo usuário para: %s. Continue exatamente de onde parou.", strings.Join(rules, ", "))
}

func accumulateUsage(total *agent.Usage, add *agent.Usage) *agent.Usage {
	if add == nil {
		return total
	}
	if total == nil {
		cp := *add
		return &cp
	}
	cp := *total
	cp.Input += add.Input
	cp.Output += add.Output
	cp.Thinking += add.Thinking
	cp.CacheRead += add.CacheRead
	cp.Total += add.Total
	return &cp
}

// runTurnWithPermissions executa um turno do agente e, quando ocorre erro de
// permissão com OnPermissionGrant configurado, solicita aprovação ao usuário e
// retoma o mesmo turno na mesma sessão sem consumir nova tentativa.
func (o *Orchestrator) runTurnWithPermissions(
	ctx, persist context.Context,
	task *state.Task,
	a agent.Agent,
	role, prompt string,
	session *string,
	ch chan<- Event,
) agentOutcome {
	var totalUsage *agent.Usage
	curPrompt := prompt

	for {
		out := o.runTurn(ctx, a, role, curPrompt, session, task.ID, ch)
		totalUsage = accumulateUsage(totalUsage, out.usage)
		out.usage = totalUsage

		if out.err == nil || ctx.Err() != nil || o.OnPermissionGrant == nil {
			return out
		}
		denied, ok := isPermissionDeniedError(out.err)
		if !ok {
			return out
		}

		// Persiste a sessão capturada antes de pausar aguardando o usuário.
		_ = o.saveTask(persist, task)

		rules := denied.AllowSuggestions()
		resp := make(chan PermissionDecision, 1)
		emit(ctx, ch, Event{
			Kind:   EventPermission,
			TaskID: task.ID,
			Role:   role,
			Permission: &PermissionRequest{
				TaskID:    task.ID,
				Role:      role,
				AgentName: a.Name(),
				Rules:     rules,
				Summary:   permissionSummary(out.err),
				Respond:   resp,
			},
		})

		var decision PermissionDecision
		select {
		case decision = <-resp:
		case <-ctx.Done():
			return agentOutcome{err: ctx.Err(), usage: totalUsage}
		}
		if decision == PermissionDeny {
			return out
		}

		if err := o.OnPermissionGrant(ctx, role, rules, decision); err != nil {
			return agentOutcome{err: err, usage: totalUsage}
		}

		if *session != "" {
			curPrompt = continuationPrompt(rules, decision)
		} else {
			curPrompt = prompt
		}
	}
}
