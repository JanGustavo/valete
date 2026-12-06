# Valete — contexto

CLI em Go que orquestra agentes de IA (dev e QA) por troca de tarefas.
O Valete NUNCA chama modelo: só roteia mensagens, guarda estado e mostra telemetria.

## Regras (valem para toda tarefa)
- Uma tarefa por sessão. Faça SÓ o que a tarefa pede.
- Altere apenas o pacote indicado. Não mexa em outros pacotes.
- Um pacote = um objetivo. Máx. ~300 linhas por arquivo.
- Depende de interfaces, nunca de implementações concretas.
- Sem estado global. Sem init() com efeito colateral.
- Stdlib primeiro. Dependências permitidas: cobra, bubbletea, lipgloss, fsnotify, beeep (notificações, só em internal/notify).
- Todo pacote novo tem testes. `go vet ./... && go test -race ./...` deve passar.
- Erros com contexto: fmt.Errorf("pacote: ação: %w", err).
- Ao terminar: mostre o resultado dos comandos acima e liste os arquivos criados/alterados. Depois PARE e espere "próxima".
- Testes NUNCA executam o agy real (gasta cota). Use Runner injetável e as fixtures.
- Testes NUNCA abrem notificação real: cliDeps sem newNotifier = Nop; no pacote notify use NewDesktopWith.

## Estrutura (Fase 1 pronta e testada)
cmd/valete/                 entrypoint cobra: run, status
internal/agent/             interface Agent, Request, Event, Info, Usage, QuotaLine
internal/agent/fake/        FakeAgent (simulado, para testes)
internal/agent/agenttest/   suíte RunConformance, vale para QUALQUER adapter
internal/agent/registry/    mapa nome -> factory de agentes
internal/agent/agy/         adapter Antigravity (FASE 2, em construção)
internal/agent/claude/      adapter Claude Code (FASE 3, pronto)
internal/agent/opencode/    adapter OpenCode CLI v1 e v2 (FASE 4, pronto)
internal/state/             state.json (tarefas, sessões, tentativas)
internal/handoff/           brief.md e report.md
internal/orchestrator/      máquina de estados e loop dev↔QA
internal/tui/               painel Bubble Tea, tema baralho
internal/notify/            avisos de desktop ao fim da tarefa (beeep; Notifier injetável)
internal/textedit/          edição dos campos de texto (colar, Alt+Backspace, caixa de altura fixa)
.agents/skills/             skills próprias do projeto (agy); .claude/skills/ tem links para elas (claude)

## Contrato do Agent (não alterar)
- O primeiro evento é "init" com o SessionID (novo ou retomado).
- O canal fecha após exatamente UM evento "result" OU "error".
- Cancelar o ctx encerra o canal.
- Entre o init e o fim, eventos opcionais: EventText, EventStepDone (uso parcial) e EventTool (ação em uma linha, para o mini terminal da TUI).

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
- O adapter libera por padrão: go build, go test, go vet, go run, go fmt, gofmt, go version, go env, go list, go mod init, mkdir, pwd, ls, cat, find, git status, git diff e os só de leitura de agent.ReadOnlyAllowRules (head, tail, wc, grep, rg, sed -n, diff, sort, uniq, cut, tree, file, stat, git log/show/ls-files/blame, go doc) (comandos de rede como go get, go mod tidy e go install ficam só via --allow ou config; --allow "go" libera o toolchain inteiro). `valete run` e `valete resume` aceitam `--allow "<comando>"` (repetível) e `--no-diff`; `--skip-permissions` é opt-in explícito e imprime aviso vermelho antes de passar --dangerously-skip-permissions.
- Negação detectada (denied_actions não vazio, CommandLine com erro de permissão em step_update ERROR, ou response vazia com "headless mode cannot prompt" no stderr) vira evento de erro tipado ErrPermissionDenied, mesmo com status SUCCESS, coletando os CommandLine negados, sugerindo --allow apenas para segmentos encadeados não cobertos por Config.AllowRules, reduzidos a regra por agent.SuggestRule (programa + subcomando ou 1ª flag: "sed -n", "go mod tidy"; rm/mv/chmod ficam exatos) e citados com agent.QuoteArg e sugerindo `valete resume <task-id> --allow "<cmd>"`. Fixtures: testdata/denied.ndjson e testdata/denied_command.ndjson.

## Referência: Claude Code CLI (claude)
- Turno único: claude -p "<prompt>" --output-format stream-json --verbose [--resume ID] [--model alias|ID] [--effort low|medium|high|xhigh|max] [--fallback-model M] [--permission-mode acceptEdits|auto|plan|dontAsk|default] [--allowedTools "Bash(go test *),..."] [--settings '{"sandbox":{"enabled":true}}']. Sem --verbose o stream-json não sai.
- Modelo é opcional (alias opus|sonnet|haiku ou ID); o esforço NÃO vai no ID. Não há subcomando local de modelos nem de cota.
- NDJSON em stdout, um objeto por linha, campo "type" (+ "subtype"); TODAS as linhas trazem session_id:
  {"type":"system","subtype":"hook_started|hook_response|...","session_id":"..."}   (podem vir ANTES do init: ignorar)
  {"type":"system","subtype":"init","session_id":"...","model":"claude-haiku-5-5","permissionMode":"acceptEdits","tools":[...]}
  {"type":"assistant","message":{"id":"msg_...","content":[{"type":"text|thinking|tool_use",...}],"usage":{...}}}  (uma mensagem chega fatiada em várias linhas com o mesmo id e o mesmo usage)
  {"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"...","is_error":false}]}}
  {"type":"system","subtype":"permission_denied","tool_name":"Bash","tool_use_id":"..."}
  {"type":"rate_limit_event","rate_limit_info":{"unifiedWindows":{"five_hour":{"utilization":0.05,"resetsAt":<unix>},"seven_day":{...}}}}
  {"type":"result","subtype":"success|error_max_turns|error_during_execution","is_error":false,"result":"...","duration_ms":2034,"num_turns":1,"usage":{"input_tokens":2,"cache_creation_input_tokens":47971,"cache_read_input_tokens":0,"output_tokens":4},"permission_denials":[{"tool_name":"Bash","tool_input":{"command":"..."}}],"errors":[...]}
- Uma notificação de tarefa pode seguir o result e abrir outro turno: ler até EOF e usar o último result.
- --resume inexistente: exit 1, stderr "No conversation found with session ID: <id>" e um result error_during_execution com startup_failure_reason "resume_target_not_found" (sem init).
- error_max_turns sai com exit 1 e result is_error true. Falha de login: result/stderr com "/login" ou "Invalid API key", ou api_error_status 401.
- Permissões em -p: o que não tem regra é negado sem perguntar. Comandos só de leitura (ls, whoami, uname...) são aprovados sozinhos; as regras globais do usuário também valem. Regra "Bash(go test *)" casa "go test" com ou sem argumentos; compostos (&&, ||, ;, |) exigem regra para cada parte.
- O adapter: modo acceptEdits por padrão; AllowRules literais viram Bash(<regra> *); regras Ferramenta(...) passam como estão; permission_denials não vazio vira PermissionDeniedError (Permanent, PermissionDenied, AllowSuggestions) mesmo com subtype success. Usage: Input = input + cache_creation; CacheRead separado; Total = Input + CacheRead + Output. Info() não executa o binário: devolve modelo/esforço e a cota do último rate_limit_event.
- Slash commands e skills: "/nome" no prompt, mesmo no meio do texto, é executado pelo modelo via ferramenta Skill (testado na 2.1.337).
- Fixtures reais em internal/agent/claude/testdata/: stream_ok.ndjson, stream_resume.ndjson, denied.ndjson, max_turns.ndjson, resume_notfound.ndjson/.stderr.
- Conformidade real (VALETE_CLAUDE_E2E=1) roda em diretório temporário, modo plan, sem regras de Bash e com a variável limpa para o filho: o claude herda o ambiente e um `go test` dele recursaria.

## Referência: OpenCode CLI (opencode v1.x e v2.x)
- Turno único:
  - v2.x: `opencode run --format json --standalone [--archived] [--session ID] [--model provider/model#variant] [--agent build|plan] [--auto] -- "<prompt>"`
  - v1.x: `opencode run --format json [--session ID] [--model provider/model] [--variant low|medium|high] [--agent build|plan] -- "<prompt>"`
- Detecção de versão: `opencode --version` (ex.: `opencode v2.4.5` → v2; `1.3.12` → v1), cacheada na instância (ou fixa via `Config.MajorVersion`).
- Modelos e sessões: `opencode models` (`provider/model`, uma por linha) e `opencode session list --format json [-n N]` funcionam em v1 e v2. `valete models --agent opencode` lista os modelos do OpenCode.
- NDJSON em stdout, uma linha por evento: `step_start`, `reasoning`, `tool_use` (v2 usa `tool: "shell"` e `input.path`; v1 usa `tool: "bash"` e `input.filePath`), `text`, `step_finish` (tokens por step: `input`, `output`, `reasoning`, `cache.read`, `cache.write`), `error` (v2: `type`/`message`/`status`/`retryAfterMs`; v1: `name`/`data.message`/`data.statusCode` — pode sair com exit 0!).
- Permissões: no v2 `--standalone` é obrigatório para que `OPENCODE_CONFIG_CONTENT` seja lido em vez do serviço em segundo plano. O formato `{"permission":{"bash":{"*":"ask","<regra>":"allow","<regra> *":"allow"}}}` funciona no v1 e é traduzido automaticamente para `permissions` (`action: "shell"`) no v2. Em modo headless, `"ask"` auto-rejeita imediatamente sem bloquear e vira `PermissionDeniedError` com sugestões `--allow`.
- Fixtures reais em `internal/agent/opencode/testdata/`. Conformidade real opcional com `VALETE_OPENCODE_E2E=1`.
