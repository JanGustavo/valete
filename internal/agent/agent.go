// Package agent define o contrato entre o Valete e qualquer agente de IA.
//
// O Valete nunca chama modelo: apenas envia Requests e consome os Events
// emitidos por uma implementação de Agent (fake, Antigravity, Claude Code...).
package agent

import (
	"context"
	"time"
)

// Usage contém o consumo de tokens de uma execução.
type Usage struct {
	Input     int
	Output    int
	Thinking  int
	CacheRead int
	Total     int
}

// QuotaLine descreve o saldo de uma janela de cota.
// ResetsAt zero significa que a janela ainda não foi iniciada.
type QuotaLine struct {
	Group        string
	Window       string
	RemainingPct int
	ResetsAt     time.Time
}

// Info descreve o agente no momento da consulta.
type Info struct {
	Model  string
	Effort string
	Quota  []QuotaLine
}

// Request é uma chamada enviada ao agente.
// SessionID vazio indica sessão nova.
type Request struct {
	SessionID string
	Prompt    string
	Model     string
	Effort    string
	WorkDir   string
}

// EventKind identifica o tipo de Event.
type EventKind string

const (
	EventInit     EventKind = "init"
	EventText     EventKind = "text"
	EventStepDone EventKind = "step_done"
	// EventTool descreve, em Text, uma ação do agente (comando, leitura ou
	// escrita de arquivo, busca) para a UI acompanhar o trabalho. Opcional:
	// adapters que não sabem detalhar ações simplesmente não o emitem.
	EventTool EventKind = "tool"
	// EventThinking traz, em Text, trechos do raciocínio do agente enquanto
	// pensa. Opcional: adapters ou modelos sem raciocínio exposto não emitem.
	EventThinking EventKind = "thinking"
	EventResult   EventKind = "result"
	EventError    EventKind = "error"
)

// Event é uma mensagem emitida pelo agente durante Send.
type Event struct {
	Kind      EventKind
	SessionID string
	Text      string
	Usage     *Usage
	Duration  time.Duration
	Err       error
}

// Agent é a interface implementada por qualquer adapter de agente.
type Agent interface {
	Name() string

	// Send inicia uma execução e devolve o canal de eventos.
	//
	// Contrato:
	//   - o primeiro evento é sempre EventInit, carregando o SessionID
	//     (novo ou retomado);
	//   - o canal é fechado após exatamente um EventResult OU um EventError;
	//   - cancelar o ctx encerra o canal.
	Send(ctx context.Context, req Request) (<-chan Event, error)

	// Info reporta modelo, esforço e cotas correntes do agente.
	Info(ctx context.Context) (Info, error)
}
