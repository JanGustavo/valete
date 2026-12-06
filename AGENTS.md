# Valete — contexto

CLI em Go que orquestra agentes de IA (dev e QA) por troca de tarefas.
O Valete NUNCA chama modelo: só roteia mensagens, guarda estado e mostra telemetria.

## Regras (valem para toda tarefa)
- Uma tarefa por sessão. Faça SÓ o que a tarefa pede.
- Altere apenas o pacote indicado. Não mexa em outros pacotes.
- Um pacote = um objetivo. Máx. ~300 linhas por arquivo.
- Depende de interfaces, nunca de implementações concretas.
- Sem estado global. Sem init() com efeito colateral.
- Stdlib primeiro. Dependências permitidas: cobra, bubbletea, lipgloss, fsnotify.
- Todo pacote novo tem testes. `go vet ./... && go test -race ./...` deve passar.
- Erros com contexto: fmt.Errorf("pacote: ação: %w", err).
- Ao terminar: mostre o resultado dos comandos acima e liste os arquivos criados/alterados. Depois PARE e espere "próxima".
- Testes NUNCA executam o agy real (gasta cota). Use Runner injetável e as fixtures.

## Estrutura (Fase 1 pronta e testada)
cmd/valete/                 entrypoint cobra: run, status
internal/agent/             interface Agent, Request, Event, Info, Usage, QuotaLine
internal/agent/fake/        FakeAgent (simulado, para testes)
internal/agent/agenttest/   suíte RunConformance, vale para QUALQUER adapter
internal/agent/registry/    mapa nome -> factory de agentes
internal/agent/agy/         adapter Antigravity (FASE 2, em construção)
internal/agent/claude/      adapter Claude Code (fase 3, outro dev)
internal/state/             state.json (tarefas, sessões, tentativas)
internal/handoff/           brief.md e report.md
internal/orchestrator/      máquina de estados e loop dev↔QA
internal/tui/               painel Bubble Tea, tema baralho
.agents/skills/             skills próprias do projeto (agy); .claude/skills/ tem links para elas (claude)

## Contrato do Agent (não alterar)
- O primeiro evento é "init" com o SessionID (novo ou retomado).
- O canal fecha após exatamente UM evento "result" OU "error".
- Cancelar o ctx encerra o canal.

## Estados
IDLE → RUNNING → WAITING → COMPLETED | FAILED
Limite de tentativas por tarefa e timeout; ao estourar, para e pede humano.

## Tema
Vermelho #C8102E, creme #F5F0E6, tinta #1A1A1A. Naipes ♥ ♦ ♠ ♣.
Painel inicial mínimo; Enter expande detalhes (▾).

## Referência: Antigravity CLI (agy)
- Turno único: agy -p "<prompt>" --output-format stream-json [--model ID] [--effort low|medium|high|xhigh|max] [--conversation ID] [--sandbox] [--mode accept-edits|auto|plan] [--print-timeout 10m]
- Os modelos têm o esforço no ID (ex.: gemini-4-hydrogen-low, claude-opus-5-5-high). Liste com `agy models` (SÓ texto, sem --output-format nesta versão; cada linha é "<id>  <nome>").
- Cota: `agy usage --output-format json` (não gasta cota, não cria conversa). O JSON tem o formato de um result; os dados ficam em command.data.groups[].buckets[]:
  grupo: {name: "Gemini Models" | "Claude and GPT models", buckets: [...]}
  bucket: {window: "weekly" | "5h", remaining_fraction: 0..1, reset_time: RFC3339 UTC}
  reset_time "1970-01-01T00:00:00Z" = janela ainda não iniciada.
- Eventos NDJSON em stdout, um por linha:
  {"event":"init","conversation_id":"...","init":{"model":"gemini-4-hydrogen-low","cwd":"...","tools":[...],"permission_mode":"always-proceed"}}
  {"event":"step_update","step_update":{"conversation_id":"...","step_index":1,"state":"ACTIVE|DONE","step_type":"user_input|agent_response|...","text_delta":"...","duration_seconds":2.08,"usage":{"input_tokens":10301,"output_tokens":50,"thinking_tokens":40,"cache_read_tokens":0,"total_tokens":10351}}}
  {"event":"result","result":{"conversation_id":"...","status":"SUCCESS","response":"...","duration_seconds":2.1,"num_turns":1,"usage":{...},"finished_reason":"print_timeout|interrupted|error (ausente se normal)","error":"..."}}
- Erro de execução: exit code 3 e linha AGY_ERROR no stderr. --conversation inexistente: exit != 0 imediato, sem criar sessão.
- Em modo -p o padrão é permission_mode "always-proceed": o agente executa comandos e escreve arquivos sem pedir. NUNCA use --dangerously-skip-permissions por padrão; prefira --sandbox.
- Fixtures reais em internal/agent/agy/testdata/: stream_ok.ndjson, usage.json, models.txt.

- Permissões em modo -p: comandos sem regra são negados automaticamente (result SUCCESS, response vazia, "denied_actions":[{"action":"command","display_name":"Bash"}]). Regras: comando literal sem curinga, tratado como prefixo, ex.: command(go test); por sessão: --settings '{"permissions":{"allow":["command(go test)"]}}'. Encadeamento com && é avaliado parte por parte. As regras globais do usuário (agy -p "/permissions") também valem.
- O adapter libera por padrão: go build, go test, go vet, go run, go fmt, gofmt, go version, go env, go list, go mod init, mkdir, pwd, ls, cat, find, git status, git diff (comandos de rede como go get, go mod tidy e go install ficam só via --allow ou config; --allow "go" libera o toolchain inteiro). `valete run` e `valete resume` aceitam `--allow "<comando>"` (repetível) e `--no-diff`; `--skip-permissions` é opt-in explícito e imprime aviso vermelho antes de passar --dangerously-skip-permissions.
- Negação detectada (denied_actions não vazio, CommandLine com erro de permissão em step_update ERROR, ou response vazia com "headless mode cannot prompt" no stderr) vira evento de erro tipado ErrPermissionDenied, mesmo com status SUCCESS, coletando os CommandLine negados, sugerindo --allow apenas para segmentos encadeados não cobertos por Config.AllowRules e sugerindo `valete resume <task-id> --allow "<cmd>"`. Fixtures: testdata/denied.ndjson e testdata/denied_command.ndjson.
