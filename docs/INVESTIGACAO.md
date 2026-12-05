# Investigação Técnica — Revisão do Valete (Fase 2 → Fase 3)

Este documento registra a investigação completa do código-fonte do Valete, do CLI `agy` (versão `1.5.25` verificada localmente), da viabilidade do GitHub Copilot CLI e das melhorias de produto/usabilidade.

Convenção de rigor:
- **[VERIFICADO]**: observado diretamente nos arquivos do repositório, na execução local read-only do `agy`/`wl-copy` ou na documentação oficial consultada (`docs.github.com`).
- **[HIPÓTESE]**: inferência plausível ou comportamento documentado em fontes secundárias que requer validação empírica antes de virar dependência rígida.

---

## A. Revisão do Fluxo Dev↔QA

### A.1 Achados com evidência no código

1. **`brief.md` pobre e sem contexto de mudança no workspace** `[VERIFICADO]`
   - Em [internal/orchestrator/prompts.go](file:///home/jandersongustavo/Projetos/asSoftware/valete/internal/orchestrator/prompts.go#L25-L28), `briefContent(goal, attempt, text)` grava apenas `# <goal>\n\nTentativa <n>\n\n<dev.text>`.
   - Em [internal/orchestrator/orchestrator.go](file:///home/jandersongustavo/Projetos/asSoftware/valete/internal/orchestrator/orchestrator.go#L27-L38), o `Orchestrator` não conhece `WorkDir` nem coleta o estado do git.
   - **Impacto**: se o Dev responder de forma resumida ("implementado"), o QA precisa gastar chamadas de ferramenta e tokens rodando `git status`, `git diff` e `ls` para descobrir o que mudou. Além disso, o `brief.md` não lista os problemas da tentativa anterior que o Dev precisava corrigir.
   - **Recomendação (baixo risco)**: injetar um provedor opcional de resumo de diff/arquivos (`DiffSnapshot` via interface/função no `Orchestrator`) e incluir no `brief.md` os arquivos modificados (`git status --short` + `git diff --stat`) e os problemas anteriores sendo validados.

2. **Parser de `report.md` frágil e perda de feedback** `[VERIFICADO]`
   - Em [internal/handoff/handoff.go](file:///home/jandersongustavo/Projetos/asSoftware/valete/internal/handoff/handoff.go#L100-L152), `parseReport`:
     - exige `---` exatamente na linha 0 (falha se o agente envolver em bloco markdown ```` ```markdown ```` ou colocar texto antes);
     - compara `status` sem remover aspas (`status: "failed"` falha com `status inválido`);
     - extrai `Problems` exclusivamente de linhas que começam com `"- "` (`handoff.go:144`), ignorando bullets `"* "`, listas numeradas (`"1. "`) ou parágrafos explicativos;
     - quando `Problems` vem vazio em um `status: failed`, [orchestrator.go:188-190](file:///home/jandersongustavo/Projetos/asSoftware/valete/internal/orchestrator/orchestrator.go#L188-L190) substitui por `"QA reprovou sem detalhar problemas"`, descartando `report.Body`.
   - **Avaliação de `--json-schema` do `agy`** `[VERIFICADO]` / `[HIPÓTESE]`:
     - `[VERIFICADO]` via `agy --help` e `agy changelog` (v1.1.8 e v1.x): `--json-schema` aceita string JSON ou caminho de arquivo (exigindo `"type": "object"` na raiz) e aplica validação ao `result` final em `--output-format stream-json`.
     - `[HIPÓTESE]` segundo documentação/exemplos de terceiros, o payload validado aparece no envelope de resultado; porém `internal/agent.Agent` não expõe campo estruturado separado além de `EventResult.Text`, e o `agy` escreve `report.md` via ferramenta de arquivo enquanto `--json-schema` restringe a *resposta final de stdout*. Além disso, nem todos os futuros adapters (ex.: Copilot CLI) suportam `--json-schema` de forma idêntica.
     - **Decisão**: manter `report.md` como contrato canônico entre adapters (preservando compatibilidade com Fase 3) e tornar `parseReport` resiliente (suporte a cercas de código, aspas no status, bullets `-`/`*`/numerados, e fallback para `report.Body` quando `failed` não tiver lista). Documentar `--json-schema` para futura evolução na [ADR 0003](file:///home/jandersongustavo/Projetos/asSoftware/valete/docs/adr/0003-sessoes-vivas-e-schema-estruturado.md).

3. **Instruções de verificação do QA incompletas** `[VERIFICADO]`
   - Em [internal/orchestrator/prompts.go](file:///home/jandersongustavo/Projetos/asSoftware/valete/internal/orchestrator/prompts.go#L32-L48), `qaPrompt` pede `go build` e `go test`, mas não orienta explicitamente a rodar `go vet`, revisar o diff real contra o objetivo da tarefa nem registrar no `report.md` se algum comando foi bloqueado por permissão.

4. **Reaproveitamento de sessão, perda de `SessionID` em erro e cache de ~10k tokens** `[VERIFICADO]`
   - Em [internal/agent/agy/testdata/stream_ok.ndjson](file:///home/jandersongustavo/Projetos/asSoftware/valete/internal/agent/agy/testdata/stream_ok.ndjson#L5-L6), um turno inicial simples consumiu `input_tokens: 10888, cache_read_tokens: 0, total_tokens: 10928`.
   - O `Orchestrator` já reutiliza `task.DevSession` e `task.QASession` entre tentativas dentro de um `Run` (`--conversation <id>`).
   - **Falha encontrada em [orchestrator.go:125-136](file:///home/jandersongustavo/Projetos/asSoftware/valete/internal/orchestrator/orchestrator.go#L125-L136) e [153-169](file:///home/jandersongustavo/Projetos/asSoftware/valete/internal/orchestrator/orchestrator.go#L153-L169)**: quando `dev.err != nil` ou `qa.err != nil`, o loop executa `continue` **antes** de chamar `o.saveTask(...)`. Assim, o `SessionID` recebido no `EventInit` daquela tentativa **é perdido** em `state.json`.
   - **Falha encontrada em `ErrConversationNotFound`**: se `--conversation <id>` retornar conversa inexistente, o loop atual mantém o mesmo `SessionID` inválido nas tentativas seguintes, desperdiçando todas as tentativas restantes.
   - **Falha na TUI ([tui.go:188-190](file:///home/jandersongustavo/Projetos/asSoftware/valete/internal/tui/tui.go#L188-L190))**: `c.tokens = *ev.Usage` sobrescreve o consumo do turno anterior em vez de acumular, e `CacheRead` nunca é exibido (impossibilitando observar hits de cache de prompt).

5. **Avaliação de `--input-format stream-json` com processo vivo** `[VERIFICADO]` / `[HIPÓTESE]`
   - `[VERIFICADO]` via `agy --help` e `agy changelog` (v1.1.15 e v1.5.20): `--input-format stream-json` requer `--output-format stream-json`, lê uma mensagem NDJSON por linha de `stdin` e executa um turno por mensagem mantendo a mesma conversa aberta; também rejeita `--conversation` inexistente na inicialização.
   - `[HIPÓTESE]` Fontes secundárias (ex.: integrações comunitárias) indicam formato de entrada como `{"event":"user","message":{"content":"..."}}`, mas o `agy --help` e o `agy changelog` não documentam o schema exato da linha de `stdin`.
   - **Risco**: implementar um wire format de `stdin` sem validação contra a especificação oficial do `agy` viola o Princípio 6 (não inventar formatos) e alteraria o ciclo de vida atual de processo-por-turno do adapter sem ganho comprovado frente a `--conversation` (pois Dev e QA se alternam e o processo ocioso ainda manteria processos filhos em memória).
   - **Recomendação**: documentar na [ADR 0003](file:///home/jandersongustavo/Projetos/asSoftware/valete/docs/adr/0003-sessoes-vivas-e-schema-estruturado.md) e deixar o reaproveitamento via `--conversation` robusto (com `saveTask` em erros e `valete resume`).

6. **Erros permanentes (permissão / binário ausente) desperdiçam tentativas e perdem `errors.Is`** `[VERIFICADO]`
   - Em [orchestrator.go:125-128](file:///home/jandersongustavo/Projetos/asSoftware/valete/internal/orchestrator/orchestrator.go#L125-L128) e [153-162](file:///home/jandersongustavo/Projetos/asSoftware/valete/internal/orchestrator/orchestrator.go#L153-L162), mesmo quando `ErrPermissionDenied` ou `ErrBinaryNotFound` ocorre, o `Orchestrator` continua repetindo até `maxAttempts`, gastando cota/tempo com a mesma falha determinística.
   - Em [orchestrator.go:196](file:///home/jandersongustavo/Projetos/asSoftware/valete/internal/orchestrator/orchestrator.go#L196), `fmt.Errorf("%w: %v", cause, lastErr)` usa `%v` em vez de `%w`, quebrando a cadeia de `errors.Is` / `errors.As` no erro final (por exemplo, impedindo que a CLI detecte `agy.ErrPermissionDenied` para código de saída e mensagem acionável).
   - **Recomendação (baixo risco)**: introduzir detecção por interface de erro permanente (`interface{ Permanent() bool }` implementada em `agy` para `PermissionDeniedError` e `ErrBinaryNotFound`, mantendo `internal/agent` e `orchestrator` desacoplados de `agy`), encerrar imediatamente erros permanentes e corrigir `%v` → `%w`.

7. **Cancelamento na TUI e visibilidade de logs** `[VERIFICADO]`
   - Em [cmd/valete/run.go:111-125](file:///home/jandersongustavo/Projetos/asSoftware/valete/cmd/valete/run.go#L111-L125), quando `--tui` está ativo e o usuário sai com `q`/`esc`, `tui.Run` retorna sem cancelar o contexto passado a `o.Run(...)` e sem aguardar o encerramento limpo da goroutine do orquestrador. Além disso, `dev.Info` / `qa.Info` têm erros silenciosamente descartados (`_`).

8. **Isolamento do Dev em `git worktree`** `[VERIFICADO]`
   - Hoje Dev e QA operam diretamente no `--workdir`. Se a tarefa falhar após `maxAttempts` ou timeout, o diretório de trabalho do usuário fica parcialmente modificado, e `.valete/` aparece em `git status` se não estiver no `.gitignore`.
   - Porém, criar `git worktree` muda fluxos de arquivos não versionados (`.env`, `node_modules`, build caches), exige política de merge/cherry-pick/cleanup e tratamento de working tree sujo antes do `run`.
   - **Recomendação**: registrar o desenho e as trade-offs na [ADR 0002](file:///home/jandersongustavo/Projetos/asSoftware/valete/docs/adr/0002-isolamento-git-worktree.md) como evolução planejada (médio/alto risco), fora do escopo de implementação imediata.

9. **Retomada de tarefa (`valete resume`)** `[VERIFICADO]`
   - `state.Task` já persiste `DevSession` e `QASession`, mas não há comando `resume` nem campos de contexto (`WorkDir`, `DevAgent`, `QAAgent`, `DevModel`, `QAModel`, `LastError`).
   - **Recomendação (baixo risco, alto valor)**: estender `state.Task` de forma retrocompatível (`omitempty`), adicionar `Orchestrator.Resume` e o comando `valete resume [task-id]`.

---

## B. Flexibilidade de Modelos

### B.1 Estado atual `[VERIFICADO]`
- `agy models` executado localmente retornou 20 IDs distribuídos entre:
  - Gemini 4 (`gemini-4-neon-{low,medium,high,xhigh}`, `gemini-4-carbon-{low,medium,high}`, `gemini-4-hydrogen-{low,medium,high,xhigh}`);
  - Orchestrator (`gemini-pro-orchestrator-neon`, `gemini-pro-orchestrator`, `gemini-pro-orchestrator-argon`);
  - Claude (`claude-opus-5-5-{low,medium,high}`, `claude-sonnet-5-5-{low,medium,high}`).
- `agy models` imprime um spinner ANSI em `stderr` e linhas `<id>  <nome>` em `stdout` (verificado com `agy models 2>/dev/null`).
- `agy usage --output-format json` retorna dois grupos com descrição dos modelos pertencentes a cada grupo:
  - `"Gemini Models"` (Gemini 4 Neon, Carbon, Hydrogen, Orchestrator);
  - `"Claude and GPT models"` (Claude Opus 5.5, Claude Sonnet 5.5).
- Hoje `--dev-model` e `--qa-model` já aceitam qualquer string, mas:
  1. Não há arquivo de configuração (`.valete/config.json`) com presets/perfis por papel; é preciso repetir flags longas em toda execução.
  2. Não há validação prévia contra `agy models`; um erro de digitação só falha após iniciar o processo do agente.
  3. Não há comando `valete models`.
  4. Não há alerta quando a cota (`5h` ou `weekly`) do grupo do modelo escolhido está baixa, nem fallback configurável.
  5. `--effort`, `--mode`, `--sandbox` e `--allow` por papel não têm suporte completo via configuração.

### B.2 Proposta coerente (baixo risco)
- **Arquivo `.valete/config.json`** (JSON puro com `encoding/json`, respeitando a regra de zero dependências externas além de cobra/bubbletea/lipgloss/fsnotify — ver [ADR 0001](file:///home/jandersongustavo/Projetos/asSoftware/valete/docs/adr/0001-formato-config-e-handoff.md)):
  - Perfis por papel (`dev`, `qa`) com `agent`, `model`, `effort`, `timeout`, `allow`, `mode`, `sandbox`, `fallback_model`.
  - `presets` nomeados (ex.: `economico`, `pesado`) selecionáveis com `--preset`.
  - `quota_warn_pct` (padrão `15`).
  - Precedência clara: flags CLI > preset selecionado > configuração do papel > defaults seguros.
- **Comando `valete models`** (com `--json`): lista os modelos de `agy models`, associando-os ao grupo de cota de `agy usage` quando disponível.
- **Validação + aviso de cota + fallback**: antes do `run` quando o papel usa `agy`, validar o ID contra `agy models` (com `--skip-model-check` para uso offline/custom), consultar `Info()` para alertar quando o grupo do modelo estiver abaixo de `quota_warn_pct` e usar `fallback_model` automaticamente caso a cota do grupo esteja em `0%` (registrando o motivo em `stderr`).

---

## C. Viabilidade do GitHub Copilot CLI

### C.1 Verificação local e documentação oficial
- **Ambiente local** `[VERIFICADO]`: `/usr/bin/copilot` é um symlink para `/usr/share/code/bin/copilot-shim/copilot`, que ao rodar `copilot --version` apenas imprime o prompt interativo `Install GitHub Copilot CLI? [y/N]` apontando para `https://docs.github.com/en/copilot/how-tos/copilot-cli/set-up-copilot-cli/install-copilot-cli`. O binário real do Copilot CLI **não está instalado** nesta máquina.
- **Interface não interativa oficial** `[VERIFICADO via docs.github.com]`:
  - Execução única: `copilot -p "<prompt>"` / `--prompt="<prompt>"` (e `-s` para saída silenciosa).
  - Saída estruturada: `--output-format json` emite eventos **JSONL** em `stdout` (um JSON por linha, e sessões locais também gravam `~/.copilot/session-state/{session-id}/events.jsonl`). Tipos documentados incluem `assistant.message` e evento final de resultado (ex.: `workflow.result` / `result`).
  - Retomada de sessão: `--resume=<SESSION-ID>` ou `--continue`.
  - Seleção de modelo: `--model <model-name>`.
  - Permissões e modo autônomo: `--allow-tool=<pattern>` (ex.: `--allow-tool='shell(git:*)'`), `--deny-tool=<pattern>`, `--autopilot` / `--mode autopilot`, `--max-autopilot-continues=COUNT`, e `--yolo` / `--allow-all` (não recomendado fora de sandbox).
  - Autenticação suportada: login interativo `/login` ou variáveis `COPILOT_GITHUB_TOKEN`, `GH_TOKEN`, `GITHUB_TOKEN` (PAT fine-grained com permissão `Copilot Requests`).
- **Cota, requisições premium e termos de uso** `[VERIFICADO via docs.github.com]`:
  - Uso programático (`-p` / `--autopilot`) é suportado pela assinatura do Copilot e consome **premium requests** por prompt enviado do usuário (as chamadas internas de ferramentas durante um turno autônomo não cobram requisições extras por ferramenta, mas cada invocação `copilot -p` no loop Dev↔QA conta como pelo menos 1 requisição premium multiplicada pelo fator do modelo).
  - Não foi identificada uma subcomando local equivalente a `agy usage --output-format json` para consultar saldo em tempo real sem API externa.

### C.2 Conclusão de viabilidade `[VERIFICADO]`
- **Tecnicamente viável por caminho oficial** (`copilot -p ... --output-format json`), sem tocar na UI do VS Code nem extrair tokens.
- **Por que NÃO implementar `internal/agent/copilot` nesta entrega**:
  1. Como o binário real `copilot` não está instalado nesta máquina (apenas o shim instalador do VS Code), não foi possível executar `copilot --help` nem capturar fixtures reais de `--output-format json` (campos exatos do evento inicial de `session_id`, `usage`, `assistant.message` e payload terminal de erro/resultado).
  2. Escrever parser/args em Go supondo campos JSONL de memória ou resumos secundários violaria o Princípio 6 ("Não invente flags, formatos ou comportamentos. Verifique com `--help`, documentação oficial e fixtures reais").
- **O que é necessário para habilitar na próxima etapa**:
  1. Instalar o binário oficial do GitHub Copilot CLI e autenticar via `/login` ou `GH_TOKEN` com permissão `Copilot Requests`.
  2. Verificar `copilot --help` e capturar 3 fixtures reais em `internal/agent/copilot/testdata/`: `stream_ok.jsonl`, `resume.jsonl` e `error.jsonl`.
  3. Implementar `internal/agent/copilot` espelhando o padrão de `internal/agent/agy` (com `Runner` injetável, `DefaultAllowRules` usando `--allow-tool`, nunca `--yolo` por padrão) e validar com `agenttest.RunConformance`.

---

## D. Produto e Usabilidade

### D.1 Clipboard na TUI e `--copy` `[VERIFICADO]`
- **Ambiente do usuário** `[VERIFICADO]`: Pop!_OS com COSMIC em Wayland (`XDG_SESSION_TYPE=wayland`, `WAYLAND_DISPLAY=wayland-1`, `DISPLAY=:1`). Binários presentes: `/usr/bin/wl-copy` (`wl-clipboard 2.2.1`) e `/usr/bin/xsel`. `xclip` e `pbcopy` ausentes.
- **Arquitetura proposta (`internal/clipboard`)**:
  - Primário: sequência **OSC 52** (`\x1b]52;c;<base64>\x07`, com envelope DCS `\x1bPtmux;\x1b...\x1b\\` quando `$TMUX` está definido) escrita no TTY.
  - Fallback por detecção de ambiente/SO:
    1. `WAYLAND_DISPLAY != ""` → `wl-copy` (atenção crítica: em Wayland, `wl-copy` mantém um processo em background para servir o clipboard; os descritores de `stdout`/`stderr` não podem ficar presos em pipes abertos ou `Wait` pode travar);
    2. `DISPLAY != ""` → `xclip -selection clipboard`, depois `xsel --clipboard --input`;
    3. `runtime.GOOS == "darwin"` → `pbcopy`.
  - Testado com mocks cobrindo: TTY com OSC 52, tmux, fallback Wayland (`wl-copy`), X11 (`xclip` e `xsel`), macOS (`pbcopy`), falha do primário caindo no fallback e ambiente sem nenhum mecanismo disponível.
- **Na TUI**:
  - Guardar a última saída completa de cada carta (`lastOutput`, sem truncamento) e o `taskID`/`workDir` corrente.
  - `y`: copia o último erro da carta selecionada (se houver) ou sua última saída completa.
  - `Y`: copia o conteúdo integral do `report.md` da tarefa atual.
  - Exibe confirmação temporária no rodapé (`copiado (osc52)` / `copiado (wl-copy)` / erro).
- **Na CLI (`valete run --copy`)**: copia o `report.md` final (ou última resposta/erro) ao concluir.

### D.2 Melhorias de produto priorizadas
1. **`valete doctor`** (com `--json`): diagnostica `agy` no `PATH`, versão, `agy usage`, `agy models`, `/permissions`, ferramentas de clipboard, `git`, e `.valete/config.json`.
2. **`valete models`** (com `--json`): lista modelos disponíveis e grupo de cota.
3. **`valete logs`** (com `--last`, `--tail`, `--json`): inspeciona logs de turno em `.valete/logs`.
4. **`valete resume [task-id]`**: retoma tarefa `FAILED` ou interrompida reutilizando sessões e contexto.
5. **`--version` / `valete version`**, **`--json`** (em `status`, `models`, `doctor`, `logs`, `run`), **códigos de saída consistentes** (`0` ok, `1` falha na tarefa/runtime, `2` uso/validação, `3` agente indisponível/permissão negada, `130` interrompido).
6. **Higiene de projeto**: `.gitignore` (removendo o binário `valete` versionado por engano do índice Git), `Makefile` e `README.md` atualizado.

---

## Plano de Execução nesta Branch (`agy/review`)

Ordem de commits planejada (somente itens de baixo risco e alto valor; itens maiores ficam nas ADRs):
1. `docs/INVESTIGACAO.md` (este documento).
2. `docs/adr/` (3 ADRs) e `docs/FASE3.md` (contrato Fase 3 e recomendações).
3. `.gitignore`, `Makefile`, `valete --version` e remoção do binário rastreado do índice.
4. Melhorias de fluxo em `internal/handoff` e `internal/orchestrator` (parser resiliente, `brief.md` enriquecido com diff e problemas anteriores, persistência de sessão mesmo em erros, falha imediata em erro permanente, preservação de `%w`, suporte a `Resume`).
5. `internal/state` (campos opcionais de retomada) e `internal/config` (`.valete/config.json` com perfis e presets).
6. `internal/clipboard` e `internal/tui` (`y`/`Y`, feedback visual, uso acumulado + `CacheRead`, cancelamento limpo).
7. `cmd/valete` (`doctor`, `models`, `logs`, `resume`, `--json`, `--copy`, validação de modelos, aviso/fallback de cota, exit codes).
8. `README.md` atualizado com exemplos e referência completa.
