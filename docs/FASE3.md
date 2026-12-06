# Guia para Implementação da Fase 3 (Adapter Claude Code)

> **Status (v0.9.0): implementado** em `internal/agent/claude` e registrado em `cmd/valete` como `--dev claude` / `--qa claude`. O formato real do stream, as decisões do adapter e as fixtures estão resumidos na seção "Referência: Claude Code CLI (claude)" do `AGENTS.md`; o uso está no `README.md` (seção "Fase 3").

Este documento resume o contrato preservado de `internal/agent`, a suíte `internal/agent/agenttest` e as extensões opcionais introduzidas na revisão `agy/review` que afetam ou beneficiam novos adapters (como `internal/agent/claude`).

## 1. Contrato preservado (`internal/agent` e `agenttest`)

Os tipos e métodos de [internal/agent/agent.go](file:///home/jandersongustavo/Projetos/asSoftware/valete/internal/agent/agent.go) e a suíte [internal/agent/agenttest/agenttest.go](file:///home/jandersongustavo/Projetos/asSoftware/valete/internal/agent/agenttest/agenttest.go) **não sofreram alterações incompatíveis**:

- `Agent.Name() string`
- `Agent.Send(ctx context.Context, req Request) (<-chan Event, error)`
  1. Primeiro evento emitido: `EventInit` com `SessionID` não vazio.
  2. Eventos intermediários opcionais: `EventText`, `EventStepDone`.
  3. Canal fecha após **exatamente um** evento terminal: `EventResult` ou `EventError`.
  4. Cancelar `ctx` encerra o canal sem travar goroutines.
- `Agent.Info(ctx context.Context) (Info, error)`

Todo adapter novo deve passar em `agenttest.RunConformance` (ou `RunConformanceWithOptions`) usando `Runner` injetável e fixtures reais em `testdata/`, sem executar o binário real nos testes padrão.

## 2. Convenções opcionais suportadas pelo `Orchestrator`

Sem alterar a assinatura de `internal/agent`, o `Orchestrator` agora reconhece três interfaces de erro opcionais (verificação via type assertion / `errors.As`) para evitar desperdiçar tentativas:

```go
// Erro que não deve ser tentado novamente (ex.: binário ausente,
// permissão negada em modo headless, credencial inválida).
type permanentError interface {
    Permanent() bool
}

// Erro indicando que o SessionID informado em req.SessionID não existe mais;
// o Orchestrator limpa a sessão salva e pode prosseguir com sessão nova ou
// registrar o motivo sem ficar preso no mesmo ID inválido.
type conversationNotFoundError interface {
    ConversationNotFound() bool
}

// Erro indicando permissão negada em modo não interativo; permite ao
// Orchestrator sugerir `valete resume <task-id> --allow "<cmd>"` sem depender
// do pacote concreto do adapter.
type permissionDeniedError interface {
    PermissionDenied() bool
    AllowSuggestions() []string
}
```

**Recomendação para o adapter `claude`:**
- Implementar `Permanent() bool { return true }` em erros equivalentes a binário ausente, falha de autenticação ou permissão negada no modo não interativo.
- Implementar `ConversationNotFound() bool { return true }` quando `--resume <session-id>` / `--session-id` falhar por sessão inexistente.
- Preencher `Usage.CacheRead` quando o CLI reportar leitura de cache de prompt; a TUI e os eventos agora acumulam e exibem `CacheRead` e `Total`.

## 3. Integração com CLI, Config e Handoff

- **Configuração (`.valete/config.json`)**: os campos `dev.agent` / `qa.agent`, `model`, `effort`, `timeout`, `allow`, `mode` e `sandbox` são genéricos por papel e podem ser repassados ao registrar `"claude"` em `cmd/valete`.
- **Handoff (`report.md`)**: o parser em `internal/handoff` continua esperando frontmatter `status: passed|failed`, agora tolerante a cercas de código, aspas no valor de `status`, bullets `-`/`*`/numerados e fallback para o corpo quando `failed` não tiver lista.
- **Logs de turno**: recomenda-se usar um `turnLog` equivalente ao de `internal/agent/agy/log.go` respeitando `LogDir` e mascarando flags sensíveis, permitindo inspeção via `valete logs`.

## 4. Observações para adapters JSONL (ex.: Copilot CLI)

- **Ordem obrigatória `EventInit` → `EventText` → terminal**: o contrato de `internal/agent` exige que `EventInit` carregando `SessionID` não vazio seja o **primeiro** evento do canal. Se um CLI externo (como o GitHub Copilot CLI via `--output-format json`) emitir o `session_id` apenas no evento final ou em arquivo lateral (`~/.copilot/session-state/{id}/events.jsonl`), o adapter não poderá emitir `EventText` durante o streaming sem antes conhecer o `SessionID`: precisará fazer buffer do texto até receber o `session_id` (perdendo streaming ao vivo no turno 1) ou pré-alocar o ID se o CLI aceitar `--resume <uuid>` na criação.
- **`Agent.Info` sem cota local**: adapters de CLIs que não possuem subcomando local equivalente a `agy usage` devem devolver `Info{Model: ..., Effort: ...}` com `Quota: nil` e `err == nil`; o painel TUI e o `valete doctor` tratam `Quota` vazia graciosamente.
