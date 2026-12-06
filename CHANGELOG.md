# Changelog

## Não lançado

## v1.4.0 (2026-12-06)

### Novidades
- **Scroll independente nos cards DEV e QA com pensamento visível**: os adapters (`agy`, `opencode` e `claude`) passam a emitir eventos `EventThinking` para o raciocínio do modelo, mantidos no histórico interno do card (até 2000 linhas) sem vazar para `brief.md`. Agora é possível rolar o conteúdo de cada card em qualquer estado (`IDLE`, `RUNNING`, `WAITING`, `COMPLETED`, `FAILED`) com `↑`/`↓`, `PgUp`/`PgDn`, `Home`/`End`, `[`/`]` ou roda do mouse, alternando entre cards com `←`/`→` e vendo o indicador de posição na linha de detalhes.
- **Concessão interativa de permissões na TUI**: bloqueios de permissão no modo headless (`agy`, `opencode` e `claude`) deixam de abortar a tarefa imediatamente; o orchestrator preserva a sessão e exibe a barra `PERMISSÃO SOLICITADA` com botões clicáveis pelo mouse e atalhos de teclado (`1 · Permitir nesta tarefa` / `Permitir tudo nesta tarefa`, `2 · Permitir sempre`, `3 · Recusar` / `Esc`), retomando a mesma sessão sem queimar tentativa e persistindo regras em `.valete/config.json` quando escolhido `Permitir sempre`.

## v1.3.0 (2026-12-06)

### Novidades e correções
- **Permissões do `opencode.json` respeitadas**: o adapter `opencode` agora lê regras `"allow"` de `bash`/`shell` configuradas no `opencode.json`/`opencode.jsonc` do usuário ou do projeto (nos formatos v1 `"permission"` e v2 `"permissions"`) e as preserva em `OPENCODE_CONFIG_CONTENT` (exceto em `mode: "plan"`), mantendo `"*": "ask"` seguro por padrão para quem não configurou permissões globais.
- **Assistente de perfis instantâneo (`valete configure` / `+ Criar novo perfil`)**: o assistente abre o AltScreen imediatamente (sem bloquear por até 3s consultando modelos antes da tela) e carrega os catálogos `agy` + `opencode` de forma assíncrona em background, com retorno limpo para a Central sem sujar o stdout.
- **Mais comandos somente-leitura liberados por padrão (`agy`, `claude` e `opencode`)**: `agent.ReadOnlyAllowRules()` passa a incluir `which`, `command -v`, `readlink`, `uname`, `git remote -v`, `git rev-parse`, `git branch --show-current`/`--list`/`-a`/`-v` e `git tag --list`/`-l`, sem abrir subcomandos de escrita (`git remote`, `git branch`, `git tag` soltos continuam bloqueados). `SuggestRule` também preserva flags simples em subcomandos de 3 palavras (ex.: `git remote -v`).

## v1.2.1 (2026-12-06)

### Correções e melhorias
- **OpenCode com modelo padrão visível e esforço no v2**: quando o papel usa `opencode` sem `model` explícito, `Info()` agora lê o modelo padrão de `opencode.json`/`opencode.jsonc` (do projeto ou `~/.config/opencode/`) sem executar subprocesso — o painel mostra o modelo real em vez de `—`, e no v2 o esforço configurado passa a ser anexado como `--model provider/model#effort`.
- **Catálogo de modelos do OpenCode no `valete configure` e autocompletar**: escolher `opencode` no assistente lista os modelos de `opencode models` com filtro e opção `(padrão do opencode.json)`; `--dev-model`/`--qa-model` também completam modelos do OpenCode quando `--dev`/`--qa` é `opencode`.
- **Timeout por inatividade no OpenCode**: o timer do turno agora renova a cada evento recebido no stream, evitando derrubar turnos longos que ainda estão editando código ativamente.
- **Permissões padrão para projetos não-Go no OpenCode**: `DefaultAllowRules()` do adapter `opencode` passa a liberar comandos locais de build/test/typecheck comuns (`npm/pnpm/yarn/bun` build/test/lint/typecheck, `./node_modules/.bin/{tsc,vite,eslint,vitest,jest}`, `tsc`, `pytest`, `cargo build/test/check/clippy`, `make`), mantendo comandos de rede e destrutivos bloqueados.
- **Erro da tentativa anterior limpo na TUI**: ao iniciar nova tentativa (`EventAttempt`), o banner `✕ ERRO` e o campo `erro:` são limpos enquanto a nova tentativa está rodando (o histórico continua visível no mini terminal e em `últimos:`).

## v1.2.0 (2026-12-06)

Suporte ao OpenCode CLI (v1.x e v2.x) como agente Dev e QA.

### Novidades
- **Adapter OpenCode (`internal/agent/opencode`)**: executa turnos via `opencode run --format json` com detecção automática da versão major (`opencode --version`, cacheada na instância) para compatibilidade com v1.x e v2.x — no v2 usa `--standalone` (garantindo aplicação de `OPENCODE_CONFIG_CONTENT`), `--model provider/model#variant` e `--auto`; no v1 usa `--model` + `--variant`. Interpreta ferramentas de ambas as versões (`shell`/`bash`, `path`/`filePath`), acumula tokens por step (`input`, `output`, `reasoning`, `cache`), mapeia erros do stream (inclusive saídas com exit 0 como `provider.free-limit`/429, autenticação e sessão inexistente) e converte auto-rejeições headless em `PermissionDeniedError` com sugestões `--allow`. Expõe também `ListModels` (`opencode models`) e `ListSessions` (`opencode session list --format json`).
- **Integração CLI**: `--dev opencode` e `--qa opencode` em `run`, `resume`, `configure` (flags e assistente TUI) e autocompletar; `valete models --agent opencode` lista modelos do OpenCode sem gastar cota; `valete doctor` verifica presença e versão (`v1`/`v2`) do `opencode` (opcional quando não usado na config); gestão de sessões persistentes de QA na central e em `valete context`.
- **Fixtures reais e E2E**: fixtures capturadas do OpenCode v2.4.5 e formato v1 em `internal/agent/opencode/testdata/`, suíte de conformidade `agenttest.RunConformance` (v1 e v2) e E2E com binário falso em `cmd/valete/e2e_opencode_test.go`.

## v1.1.3 (2026-12-06)

### Correções
- **Tarefas sem código (naming, textos, pesquisa)**: os prompts supunham código Go — o Dev ouvia "comece pelo código, crie go.mod" e o QA rodava `go build`/`go test` (uma tarefa de naming gastou 566k tokens no QA). Agora o Dev entrega o resultado completo na resposta sem mexer em arquivos nem rodar build, e o QA valida a entrega contra cada exigência do objetivo; em tarefas de código nada muda. O Dev também não comenta mais sobre o Valete ou erros de outros agentes.
- **A entrega aparece no fim**: a caixa final virou "RESULTADO E MUDANÇAS" e abre com a resposta do Dev inteira (Markdown limpo), antes do diff; antes só o fim dela aparecia no mini terminal.
- **Mudanças só da tarefa**: arquivos que já estavam pendentes no git antes da tarefa (ex.: `dist/`, binários soltos) não aparecem mais, a não ser que a tarefa os altere; a caixa diz quantos foram omitidos.

## v1.1.2 (2026-12-06)

### Correções
- **Permissões de leitura**: o QA lia o brief com `sed -n` e a tarefa inteira caía em FAILED. Agora os dois adapters liberam por padrão também comandos só de leitura: `head`, `tail`, `wc`, `grep`, `rg`, `sed -n`, `diff`, `sort`, `uniq`, `cut`, `tree`, `file`, `stat`, `git log`/`show`/`ls-files`/`blame` e `go doc`. O prompt do QA pede para ler arquivos com a ferramenta de leitura do agente ou `cat`, sem `sed`/`awk`/pipes.
- **Sugestão de `--allow` útil**: em vez do comando inteiro (que só liberava aquela linha exata e levava `$p` para o shell expandir), sugere a regra: programa + subcomando ou primeira flag (`--allow "sed -n"`, `--allow "go mod tidy"`, `--allow "grep -rn"`); para `rm`, `mv`, `chmod` e afins continua o comando exato. As sugestões saem citadas com segurança para o shell, e a mensagem mostra como liberar de vez: `"allow": [...]` no papel em `.valete/config.json`.

### Mudanças
- **Cursor nos campos de texto**: setas ←/→ (e ↑/↓ em texto com várias linhas), Home/End, Ctrl+A/Ctrl+E, Ctrl+Home/Ctrl+End, Alt+←/→ ou Ctrl+←/→ (palavra), Delete/Ctrl+D, Alt+D (apaga a palavra seguinte), Ctrl+K (apaga até o fim da linha) e Ctrl+U (até o início). Digitar e colar inserem no cursor, desenhado em vídeo reverso; a caixa acompanha o cursor e mostra quanto ficou acima/abaixo. Vale para a central, o novo prompt do painel (onde PgUp/PgDn rolam a tela) e o `configure`.

## v1.1.1 (2026-12-06)

### Mudanças
- **Campos de texto como no terminal**: colar com Ctrl+Shift+V um prompt grande (com várias linhas) mantém a tela no lugar — a caixa tem altura fixa, mostra o fim do texto e quantas linhas/caracteres ficaram acima; as quebras `\r` que o XFCE cola viram quebras de linha de verdade (antes embaralhavam a tela e o objetivo virava uma linha só). Alt+Backspace e Ctrl+W apagam a palavra anterior; Ctrl+U apaga a linha. Vale para a central, o painel (novo prompt) e o `configure`.
- **Selecionar com o mouse copia**: o painel não captura mais o mouse, então selecionar texto funciona como no terminal normal (copia para a seleção do sistema); a roda continua rolando pelo próprio terminal.
- **Mini terminal sem Markdown cru**: `**negrito**`, `` `código` ``, títulos `##` e listas `-` aparecem limpos (títulos e linhas em negrito destacados) em vez de asteriscos.
- **Tempo por agente**: o `tempo:` de cada carta conta só os turnos do próprio agente (o cronômetro do Dev para enquanto o QA trabalha e vice-versa); o tempo total da tarefa fica no cabeçalho (`total 03:10`).

## v1.1.0 (2026-12-06)

Ver os agentes trabalhando: telemetria ao vivo, mini terminal em cada carta e aviso no desktop quando a tarefa termina.

### Novidades
- **Mini terminal em cada carta**: o painel mostra, ao vivo e lado a lado, o que o Dev e o QA estão fazendo: texto do agente, ações (`$ go test ./...`, `leu brief.md`, `escreveu nomes.md`), raciocínio (`· pensando · ~19.4k`, atualizado no lugar), marcos de tentativa e de fim de turno e erros. A altura acompanha o terminal (até 18 linhas lado a lado; 3 a 8 empilhado, no Termux) e encolhe quando os detalhes estão abertos; a tecla `t` esconde/mostra.
- **Notificações no desktop**: quando a tarefa termina, o Valete avisa — "♠ tarefa concluída" (com a tentativa e o tempo) ou "♥ tarefa parou" (motivo e `valete resume <id>`). Usa a biblioteca beeep, sem depender de comandos instalados: D-Bus no Linux, Central de Notificações no macOS, toast no Windows; onde não há serviço (Termux, SSH), segue em silêncio. Sair da TUI com q/Ctrl+C não avisa. Desligue com `--no-notify` ou `VALETE_NO_NOTIFY=1`.
- **Contrato do agente**: novo evento opcional `EventTool` (descrição de uma ação em uma linha), emitido pelos adapters `claude` (ferramentas do Claude Code) e `agy` (steps de ferramenta, ex.: `run_command`); as três regras do contrato não mudam.

### Correções
- **Notificações em excesso**: os testes do `cmd/valete` abriam notificações reais (uma por tarefa falsa concluída), e um agente rodando `go test ./...` no repositório enchia a tela. Os testes agora desligam as notificações no pacote inteiro, e cada tarefa avisa no máximo uma vez.
- **Painel mostra o turno ao vivo**: cada carta tem o próprio estado (quem trabalha fica `RUNNING`, o outro `WAITING`; antes as duas copiavam o estado da tarefa) e o título diz quem está trabalhando (`DEV ♥ trabalhando`). Durante o turno a carta mostra o progresso (`pensando · ~19.4k`), inclusive o raciocínio do Claude antes da primeira resposta, que antes deixava `tokens: 0` por minutos.
- **Modelo e cota atualizados após cada turno**: o orquestrador emite `EventInfo` com o `Info()` do agente depois do turno; antes o painel lia só no início, quando o `claude` ainda não sabia o modelo nem a cota (`modelo: —`, `cota: —`).
- **Sem buracos transparentes**: espaços de preenchimento do lipgloss e resets do destaque de sintaxe deixavam células sem fundo, que vazavam o conteúdo antigo do terminal (ou o fundo, em terminais com transparência). `theme.Fill` repinta cada caixa com o próprio fundo e a tela com o fundo do painel; os testes verificam cada tela em todos os tamanhos.
- **Pasta sem git**: a caixa de mudanças explica que não há diff e onde estão `brief.md`/`report.md`, em vez de `exit status 128: fatal: not a git repository`.
- **Objetivo em Markdown**: a carta mostra só o título (`ESTRATEGISTA DE NAMING…`) em vez de `# ESTRATEGISTA… ## SUA MISSÃO Você…`.

## v1.0.0 (2026-12-05)

Primeira versão estável: Dev e QA podem ser o `agy` (Antigravity) ou o `claude` (Claude Code), em qualquer combinação.

### Novidades
- **Adapter Claude Code (`internal/agent/claude`)**, Fase 3:
  - Turno único com `claude -p --output-format stream-json --verbose`, retomando a sessão com `--resume`; passa em `agenttest.RunConformance` com fixtures reais (`testdata/`) e na conformidade real opcional (`VALETE_CLAUDE_E2E=1`).
  - Modelo opcional (alias ou ID), `--effort`, `--fallback-model`, modo de permissão (padrão `acceptEdits`; `bypassPermissions` só via `--skip-permissions`) e sandbox opcional via `--settings`.
  - Comandos liberados por padrão iguais aos do `agy`, convertidos para `--allowedTools "Bash(<cmd> *)"`; `--allow` e regras no formato do Claude Code (`Bash(npm run *)`, `WebFetch`) são aceitos.
  - Erros tipados que o orquestrador reconhece: binário ausente, falha de login e permissão negada (permanentes, sem nova tentativa), sessão do `--resume` inexistente (`ConversationNotFound`), limite de turnos e timeout do turno (15 min por padrão; o `timeout` do papel substitui).
  - `Info()` não executa o binário: mostra modelo, esforço e a cota das janelas `5h`/`weekly` do último `rate_limit_event`.
  - Log por turno em `.valete/logs/`, compatível com `valete logs`.
  - Slash commands e skills no `--goal` (ex.: `/design`) funcionam: o Claude Code os executa pela ferramenta `Skill` mesmo no meio do prompt.
- **CLI (`cmd/valete`)**:
  - `run`, `resume` e `configure` aceitam `--dev claude` / `--qa claude`, inclusive misturados com `agy`; o modelo só é obrigatório no `agy`.
  - `valete configure` interativo oferece o `claude` (pula a escolha de modelo e pergunta o esforço).
  - `valete doctor` verifica o `claude` (só `--version`, sem gastar cota); o `agy` deixa de ser obrigatório quando a config usa só o `claude`.
  - Falha de login, binário ausente e permissão negada do `claude` saem com código `3`.
  - Autocompletar com `Tab` inclui o `claude`.

- **TUI mais suave e adaptada ao terminal (`internal/theme`)**:
  - Paleta única para central, assistente, painel e guia: texto creme suave e acentos dessaturados (sálvia, ocre, azul-ardósia), todos com contraste entre 4.5:1 e 13:1; o vermelho da marca saiu das faixas de título.
  - A central (`valete`) abre com a carta do valete, ao estilo do cabeçalho do Claude Code e do `agy`, mostrando versão, agentes Dev/QA e diretório; em `TERM=dumb` a carta vira ASCII.
  - Central, assistente e painel ocupam a altura real do terminal, com o rodapé preso na última linha; em terminais com menos de 26 linhas a central esconde a carta para o menu inteiro caber.
  - Emojis de largura dupla nos menus trocados por glifos de 1 célula.
- **Skills próprias do projeto (`.agents/skills/`)**: começa com `cli-tui-design`; o `.claude/skills/` aponta para elas e `.agents/README.md` explica a instalação global com `npx skills add`.

### Documentação
- `README.md` (seção "Fase 3"), `AGENTS.md` (referência do Claude Code CLI) e `docs/FASE3.md` atualizados.

## v0.9.1 (2026-12-05)

### Correções, Melhorias e Documentação de Fechamento da Fase 2
- **Múltiplos perfis sem sobrescrita acidental (`valete configure` e Central `valete`)**:
  - Quando já há perfis salvos, `valete configure` exibe todos os existentes e permite escolher entre **criar novo perfil** (sugerindo sempre um nome livre e bloqueando colisão), **alternar qual perfil existente fica ativo** ou **editar um perfil existente**, além de permitir manter o perfil atual como padrão ao salvar um novo.
  - Central Interativa `valete`: exibe a lista de perfis salvos no cabeçalho e ganha tela dedicada de perfis (`p`) para alternar o ativo com `Enter`, criar novos (`n`) ou remover (`d`).
- **Guia único para a Fase 3 (`docs/FASE3.md`) + `README.md`, `first-use` e `--help`**:
  - Roteiro completo de validação e pontos de conexão para implementação do adapter `internal/agent/claude`, além do mapeamento pós-Fase 3 (notificações nativas no Linux e extensão para VS Code).

## v0.9.0 (2026-12-05)

### Novidades
- **Central Interativa ao rodar `valete` puro**:
  - Executar `valete` sem argumentos em um terminal interativo inicializa automaticamente `.valete/{context,dev-context,qa-context}.md`, verifica se já existe tarefa pendente para retomar (`resume`) ou permite iniciar uma nova tarefa na hora, mostra perfil e estado da sessão persistente do QA, e dá acesso direto à configuração e ao guia.
  - Em pipes/scripts sem TTY (ou com `--help`), continua exibindo a ajuda completa para integração limpa com ferramentas e agentes externos (preparando a Fase 3 / adapter Claude Code).
- **Contextos separados para Projeto, Dev (`♥`) e QA (`♠`) + Refatoração por IA**:
  - `internal/handoff` e `internal/orchestrator`: suporte a `.valete/context.md` (compartilhado), `.valete/dev-context.md` (injetado só no Dev) e `.valete/qa-context.md` (injetado só no QA), ignorando templates vazios para não desperdiçar tokens.
  - `valete context` expandido com `--role all|project|dev|qa`, `add`, `edit` (`$EDITOR`) e **`ai` / `refactor`** (pede ao agente configurado para adicionar regras ou refatorar o Markdown de contexto), também acessível pela tecla `r` na Central Interativa.

## v0.8.1 (2026-12-05)

### Documentação
- `README.md`, guia `valete first-use` e `valete --help` atualizados com contexto central (`.valete/context.md`), sessão persistente do QA (`--fresh-qa`, `valete context reset-qa`), `decision` no `report.md`, scroll global, novo prompt (`i`) e quadro de mudanças da TUI.

## v0.8.0 (2026-12-05)

### Novidades
- **Sessão persistente de QA por projeto (`internal/state` + `internal/orchestrator`)**:
  - `state.QASessionStore` (`project_qa_sessions` em `.valete/state.json`) persiste a conversa do QA por agente (`agy`, `fake`, `claude`) entre tarefas consecutivas do mesmo projeto, preservando memória macro e de integrações enquanto o Dev mantém sessões isoladas por tarefa.
  - Recuperação automática quando a conversa expirar (`ConversationNotFoundError`): limpa o vínculo e recomeça usando o contexto central.
  - Flag `--fresh-qa` em `run` e `resume` para iniciar uma sessão de QA limpa sob demanda.
- **Contexto central vivo (`.valete/context.md`) e decisão no `report.md`**:
  - `internal/handoff`: adicionados `ContextPath`, `ReadContext`, `WriteContext` e campo opcional `decision` (`revert` | `rework` | `continue`) no frontmatter de `report.md`.
  - `internal/orchestrator`: Dev consulta `.valete/context.md` antes de implementar e documenta regras/contratos afetados; QA valida conformidade com o negócio e testes de integração além de unitários.
  - **`valete context`** (`show`, `init`, `reset-qa`): cria, exibe `.valete/context.md` e reinicia sessões persistentes do QA.

## v0.7.1 (2026-12-05)

### Correções e Melhorias
- **Abertura instantânea da TUI (`--tui`)**:
  - `valete run --tui` e `valete resume --tui` abrem o painel imediatamente (`estado: PREPARANDO`) sem travar o terminal esperando subprocessos do `agy`.
  - Consulta de modelos (`agy models`) e cota (`agy usage`) paralelizada e executada no máximo **uma vez cada** (antes eram até 5 chamadas sequenciais).
- **Scroll global na tela toda da TUI**: cabeçalho e rodapé permanecem fixos e o painel inteiro (cartas expandidas + mudanças + caixa de novo prompt) rola suavemente com `↑`/`↓`, `j`/`k`, `PgUp`/`PgDn`, `g`/`G` ou roda do mouse; pressionar `i` para novo prompt garante rolagem automática até a caixa de entrada e permite rolar (`↑`/`↓`) para consultar as mudanças mesmo digitando.
- **Fundo uniforme nas cartas**: preenchidos os espaços entre rótulos e valores dentro das cartas DEV e QA com a cor de superfície, eliminando lacunas escuras do terminal padrão.

## v0.7.0 (2026-12-05)

### Novidades e Correções
- **Painel TUI (`--tui`) permanece aberto ao concluir**: em vez de fechar automaticamente no `COMPLETED`/`FAILED`, o painel mantém os resultados na tela até o usuário sair com `q`/`Esc`.
- **Visualização de mudanças no painel (`✦ MUDANÇAS E RESULTADO`)**: exibe `git status`, `git diff` (excluindo `.valete/`) e prévia dos arquivos novos criados pelo Dev, com cores de diff e rolagem por `↑`/`↓` / `PgUp`/`PgDn`.
- **Novo prompt interativo direto na TUI**: ao terminar uma tarefa, pressione `i` (ou `n` / `/`) para digitar o próximo objetivo no mesmo projeto e disparar um novo ciclo Dev ↔ QA ao vivo sem sair do painel.
- **Alinhamento rigoroso nos quadros DEV e QA**: todos os campos (`tarefa`, `modelo`, `esforço`, `cota` compacta, `tokens`, `tentativas`, `erro` e `últimos`) respeitam a largura útil exata da carta e quebram linhas de forma controlada antes do preenchimento, mantendo as duas cartas alinhadas em qualquer largura de terminal.

## v0.6.1 (2026-12-05)

### Correções
- **Conflito entre modelo e `--effort` no `agy`**:
  - `internal/agent/agy`: adicionados `ModelEffort` e `ValidateModelEffort` (`ModelEffortConflictError` permanente), evitando retentativas desnecessárias e inferindo o esforço no `Info()` quando `effort` vem vazio em modelos com sufixo (`-low`, `-medium`, `-high`, `-xhigh`, `-max`).
  - `valete configure` (TUI e flags): pula automaticamente a etapa de esforço no assistente quando o modelo escolhido já define o esforço no ID, limpa `effort` obsoleto ao trocar o modelo de um perfil e rejeita conflitos explícitos (`exitUsage`).
  - `valete run` / `valete resume`: valida compatibilidade modelo/esforço antes de acionar os agentes e limpa `effort` incompatível ao trocar modelo por flag ou `fallback_model`.

## v0.6.0 (2026-12-05)

### Novidades
- **`valete configure`**: assistente interativo (Bubble Tea com filtro ao vivo de modelos via `agy models`) e modo via flags (`--profile`, `--dev`, `--qa`, `--dev-model`, `--qa-model`, `--dev-effort`, `--qa-effort`, `--activate`, `-y/--yes`, `--json`) para criar/atualizar perfis em `.valete/config.json` sem editar JSON manualmente.
- **`valete profile`**: subcomandos `list`, `use <nome>`, `show [nome]` (`--json`) e `delete <nome>` para listar e alternar entre perfis salvos (ex.: `economico` ↔ `desempenho`).
- **`--profile` em `run` e `resume`**: seleciona um perfil salvo apenas para a execução atual, com autocompletar via `Tab`.
- **`internal/config`**: escrita atômica `Save`, `DefaultPath`, `SetPreset`, `UsePreset`, `DeletePreset` e `PresetNames`.

## v0.5.0 (2026-12-05)

### Novidades
- **Guia interativo de primeiro uso (`valete first-use`)**: `FIRST_USE.md` embutido no binário, renderizado em Lipgloss com tema escuro (`#1A1A1A`, `#F5F0E6`, `#C8102E`), cartões delimitados por cor e pager rolável responsivo (`--no-pager`, `--raw`).
- **Autocompletar dinâmico (`Tab`) e `make install`**: completa subcomandos, flags, agentes, esforços, modelos (`agy models`), presets (`.valete/config.json`), IDs de tarefas (`resume`) e arquivos de log (`logs`); `make install` instala em `~/.local/bin` e `~/.local/share/bash-completion/completions`.
- **Painel `--tui` responsivo e legível**: tema escuro sem clarão, 2 colunas amplas ou empilhamento automático (`< 82` cols), títulos `♥ DEV` / `♠ QA`, cotas agrupadas em linha única, notas por linha completa (sem fragmentos de streaming), caixa `✕ ERRO` integral e tecla `a`/`e` para expandir/recolher tudo.
- **Ajuda traduzida e completa**: `--help` com resumo do ciclo Dev↔QA, exemplos e códigos de saída; aliases `h`/`ajuda` em `help`.
- **Permissões acionáveis (T16 e validação)**:
  - Coleta `CommandLine` de eventos `step_update` (`ERROR` e `DONE` sem output) e sugere `--allow` apenas para segmentos encadeados não cobertos, além de `valete resume <task-id> --allow "<cmd>"`.
  - Novos defaults locais seguros em `agy.DefaultAllowRules()` (mantendo `go get`, `go mod tidy` e `go install` bloqueados por padrão).
  - Snapshot `git status`/`git diff` no `brief.md` com exclusão de arquivos sensíveis (`.env*`, `*.pem`, `*.key`, `*.p12`, `id_rsa*`, `id_ed25519*`, `credentials*`, `secrets*` na raiz e subdiretórios), teto de 20 KB e flag `--no-diff`.
- **Robustez e testes E2E**:
  - Lock entre processos (`flock`) em `.valete/state.json.lock`, `Setpgid` + `WaitDelay` no `ExecRunner`, redação `--flag=valor` e retenção de 100 logs / 5 MiB por turno, limite OSC 52 (74 KB) com fallback nativo, `DisallowUnknownFields()` em `.valete/config.json`, checagem segura de `copilot` no `doctor` e suíte E2E compilando o binário real.

## v0.1.0 (2026-12-05)

- Fase 1 (`FakeAgent`, `orchestrator`, `handoff`, `state`, `tui`), Fase 2 (`agy` adapter, T13–T15) e revisão inicial (`config.json`, `doctor`, `models`, `logs`, `resume`, `clipboard`, `version`, códigos de saída).
