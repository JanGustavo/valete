# Guia Único de Validação e Implementação — Fase 3 (Adapter Claude Code)

> **Status (v1.0.0): implementado** em `internal/agent/claude` e registrado em `cmd/valete` como `--dev claude` / `--qa claude`. O formato real do stream, as decisões do adapter e as fixtures estão resumidos na seção "Referência: Claude Code CLI (claude)" do `AGENTS.md`; o uso está no `README.md` (seção "Fase 3").

Documento de referência da implementação do adapter `internal/agent/claude`, seguido das evoluções mapeadas para o pós-Fase 3. Resume o contrato preservado de `internal/agent`, a suíte `internal/agent/agenttest` e as extensões opcionais que afetam ou beneficiam novos adapters.

---

## 1. Validação rápida do sistema atual (`v0.9.1`, antes do adapter)

Antes de iniciar o adapter `claude`, valide que toda a base compila e passa nos testes com detector de corrida:

```sh
make check
go test -race -count=1 ./...
make install && valete version
```

Fluxo completo para inspecionar o comportamento que o `claude` vai compartilhar com `agy` e `fake`:

```sh
# 1. Diagnóstico do ambiente, modelos e ajuda (também legível pelo próprio Claude Code)
valete --help
valete doctor
valete models

# 2. Perfis nomeados (múltiplos perfis convivem sem sobrescrever)
valete configure
valete profile
valete profile show

# 3. Contextos por papel (Projeto, Dev ♥ e QA ♠) e refatoração via IA
valete context init
valete context show
valete context add --role dev "Seguir interfaces de internal/agent sem estado global"
valete context ai --role qa "Cobrar testes de integração e conformidade com regras de negócio"

# 4. Central Interativa (binário puro) e ciclo Dev ↔ QA
valete
valete run --dev fake --qa fake --tui --goal "validar ciclo completo"
```

---

## 2. Contrato obrigatório (`internal/agent` e `agenttest`)

Os tipos de `internal/agent/agent.go` e a suíte `internal/agent/agenttest/agenttest.go` são imutáveis:

- `Agent.Name() string` → deve retornar `"claude"`.
- `Agent.Send(ctx context.Context, req Request) (<-chan Event, error)`:
  1. **Primeiro evento obrigatório:** `EventInit` com `SessionID` não vazio (sessão criada ou retomada via `req.SessionID`).
  2. **Eventos intermediários opcionais:** `EventText` (deltas de texto para streaming ao vivo na TUI), `EventStepDone`.
  3. **Evento terminal único:** o canal fecha após **exatamente um** `EventResult` (com `Usage` preenchido: `Input`, `Output`, `Thinking`, `CacheRead`, `Total`) **ou** `EventError`.
  4. **Cancelamento:** cancelar `ctx` encerra o subprocesso/grupo de processos e fecha o canal sem vazar goroutines.
- `Agent.Info(ctx context.Context) (Info, error)`:
  - Preenche `Model`, `Effort` e, se o CLI do Claude Code expuser consulta local de cota/limites sem gastar tokens, `Quota []QuotaLine`. Se não houver subcomando local de cota, retorne `Quota: nil` e `err == nil` (a TUI e o `valete doctor` tratam `Quota` vazia graciosamente).

**Regras de projeto (`AGENTS.md`):**
- Máx. ~300 linhas por arquivo, sem estado global e sem `init()` com efeito colateral.
- Erros com contexto: `fmt.Errorf("claude: ação: %w", err)`.
- **Zero chamada real nos testes:** use `Runner` injetável (espelhando `internal/agent/agy/runner.go`) e grave capturas reais em `internal/agent/claude/testdata/`.
- Rode `agenttest.RunConformance(t, factory)` em `internal/agent/claude/conformance_test.go`.

---

## 3. Interfaces opcionais reconhecidas pelo `Orchestrator`

Sem acoplamento concreto, `internal/orchestrator` reconhece três interfaces de erro via `errors.As`:

```go
// Evita novas tentativas em falhas determinísticas (binário ausente, login inválido, permissão negada).
type permanentError interface {
    Permanent() bool
}

// Sinaliza que req.SessionID expirou/não existe; o Orchestrator limpa a sessão (inclusive
// a sessão persistente de QA em project_qa_sessions["claude"]) e recria automaticamente.
type conversationNotFoundError interface {
    ConversationNotFound() bool
}

// Sinaliza bloqueio de permissão em modo headless e alimenta a sugestão
// `valete resume <task-id> --allow "<cmd>"`.
type permissionDeniedError interface {
    PermissionDenied() bool
    AllowSuggestions() []string
}
```

---

## 4. Pontos de conexão do `"claude"` no CLI (`cmd/valete`)

Para que o Claude Code tenha paridade total com o `agy` em todos os comandos (`valete`, `run`, `resume`, `configure`, `profile`, `models`, `doctor` e `context ai`):

1. **`cmd/valete/registry.go`**: registrar `"claude"` repassando `model`, `effort`, `workDir`, `role`, `logDir`, `mode`, `sandbox`, `printTimeout`, `allow` e `skipPermissions`; ajustar `checkAgentFlags` se `--dev-model`/`--qa-model` for opcional ou tiver default no Claude Code.
2. **`cmd/valete/completion.go`**: incluir `"claude\tClaude Code CLI"` em `completeAgents` e integrar listagem de modelos se o CLI fornecer catálogo.
3. **`cmd/valete/configure_tui.go` e `configure_view.go`**: adicionar `"claude — Claude Code CLI"` na escolha de agente para Dev e QA, permitindo criar perfis puros ou híbridos (ex.: `dev: claude`, `qa: agy`).
4. **`cmd/valete/doctor.go` e `cmd/valete/models.go`**: adicionar checagem de binário/versão/cota do `claude` no `doctor` e listagem de modelos/cota em `models`.
5. **Memória do QA e Contextos (`v0.8`–`v0.9`)**: `cmd/valete/context_cmd.go` e `cmd/valete/home_runner.go` **já incluem `"claude"`** no gerenciamento de `project_qa_sessions` e na injeção automática de `.valete/{context,dev-context,qa-context}.md`.

---

## 5. Sugestões e Evoluções Mapeadas (Pós-Fase 3)

Ideias já alinhadas para evoluir após o fechamento do adapter Claude Code:

1. **Notificações nativas do sistema (Linux primeiro)**
   - Integrar um notificador desacoplado por interface (`Notifier`, usando `notify-send` / D-Bus no Linux com fallback silencioso quando indisponível e flag/config opt-in) para avisar o desenvolvedor fora do terminal quando:
     - Uma fase terminar com sucesso (ex.: Dev concluiu e entregou para o QA, ou ciclo terminou em `COMPLETED`);
     - Uma tarefa falhar (`FAILED`);
     - O agente parar aguardando intervenção humana ou liberação manual de permissão (`ErrPermissionDenied` / `valete resume --allow`).

2. **Extensão para VS Code**
   - Criar uma extensão leve que converse com o binário `valete` (`--json` e arquivos `.valete/`) para quem prefere operar pela interface gráfica do editor:
     - Visualizar e editar rapidamente os contextos (`.valete/context.md`, `dev-context.md`, `qa-context.md`) e pedir refatoração por IA (`valete context ai`);
     - Alternar perfis salvos (`economico`, `desempenho`, etc.) direto na barra de status do VS Code;
     - Acompanhar estado/mudanças das tarefas e expor botões rápidos sensíveis à pasta aberta no workspace (como `go build`, `make` e `valete run`).
