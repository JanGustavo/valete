# Valete

CLI em Go que orquestra agentes de IA em dois papéis — **Dev** e **QA** — por
troca de arquivos. O Valete nunca chama modelo: ele envia prompts, dita o
estado da tarefa (dev → QA → dev em caso de reprovação) e mostra telemetria.
Quem fala com o modelo é um *adapter* de `internal/agent`.

## Requisitos

- Go 1.22+
- Para a Fase 2: o CLI `agy` (Antigravity) no `PATH`, autenticado.
- Para a Fase 3: o CLI `claude` (Claude Code) no `PATH`, autenticado (`claude` e `/login`).

## Build

```sh
make build
# ou:
go build -o valete ./cmd/valete
```

### Instalar no `PATH` e ativar autocompletar (`Tab`)

Para usar `valete` de qualquer pasta (sem `./valete`) e completar subcomandos,
flags, modelos, presets, tarefas e logs com `Tab`:

```sh
make install
source ~/.local/share/bash-completion/completions/valete   # só na sessão atual do bash
valete first-use                                         # abre o guia visual de primeiro uso
```

Para Zsh ou Fish, gere o script correspondente com `valete completion zsh` ou
`valete completion fish`.

## Fluxo de uma tarefa

1. O Dev implementa e responde em texto.
2. O Valete grava `.valete/tasks/<id>/brief.md` (incluindo resumo do Dev,
   problemas anteriores sendo corrigidos e snapshot `git status`/`git diff`,
   excluindo arquivos sensíveis como `.env*`/`*.pem`/`*.key` e limitado a 20 KB;
   use `--no-diff` para desativar).
3. O QA lê o brief, inspeciona os arquivos/testes e grava
   `.valete/tasks/<id>/report.md`:

   ```md
   ---
   status: passed
   ---
   ```

   Para reprovar:

   ```md
   ---
   status: failed
   ---
   - problema 1
   - problema 2
   ```

   Ao reprovar, o QA pode indicar no frontmatter `decision: rework` (corrigir) ou
   `decision: revert` (desfazer a abordagem); a decisão volta ao Dev junto com os problemas.

4. `passed` conclui a tarefa; `failed` devolve os problemas ao Dev na próxima
   tentativa. Ao esgotar `--max-attempts`, a tarefa termina em `FAILED` e pede
   intervenção humana (podendo ser retomada com `valete resume`).

Estados: `IDLE → RUNNING → WAITING → COMPLETED | FAILED`.

### Contexto por papel (Projeto, Dev e QA), refatoração via IA e memória do QA

- **Três arquivos de contexto em `.valete/`** (criados automaticamente ao rodar `valete` ou com `valete context init`):
  - `.valete/context.md`: regras de negócio globais e contratos compartilhados.
  - `.valete/dev-context.md`: convenções de código, arquitetura e padrões só do **Dev (♥)**.
  - `.valete/qa-context.md`: critérios de aceite e cenários de integração só do **QA (♠)**.
- **Edição e refatoração com IA**: adicione regras rápido com `valete context add --role dev|qa|project "..."`, abra no `$EDITOR` com `valete context edit` ou peça para o agente refatorar/acrescentar regras com `valete context ai --role dev|qa|project|all "<instrução>"` (ou tecla `r` na Central Interativa do `valete`).
- **Sessão persistente de QA**: o QA reaproveita a mesma conversa entre tarefas
  do mesmo projeto (por agente, salva em `.valete/state.json`), lembrando de
  entregas anteriores para cobrar regressões. O Dev sempre começa limpo por tarefa.
  Se a conversa expirar, o Valete recria automaticamente.
- `--fresh-qa` em `run`/`resume` ignora a memória só nesta execução;
  `valete context reset-qa` apaga a memória salva.

## Comandos

```sh
valete                                # abre a Central Interativa (detecta sessão pendente, inicia tarefa, edita/refatora contextos Dev/QA)
valete first-use                      # abre o guia visual interativo de primeiro uso (aliases: first_use, guia)
valete configure                      # assistente interativo para criar/editar perfis (economico, desempenho...)
valete profile [list|use|show|delete] # lista e alterna o perfil ativo em .valete/config.json
valete context [show|init|add|edit|ai|reset-qa] # contextos (Projeto, Dev ♥, QA ♠), refatoração por IA e memória do QA
valete doctor                         # diagnostica agy, claude, uso, modelos, permissões, clipboard, config e copilot
valete models                         # lista modelos do agy com grupo e cota atual
valete run --goal "criar parser"      # executa com agentes fake (padrão)
valete run --goal "criar parser" --tui --copy
valete resume [task-id]               # retoma tarefa interrompida ou falhada
valete status [--json]                # lista tarefas e estados
valete logs [--last] [--tail 50]      # lista ou exibe logs em .valete/logs
valete version [--json]               # exibe versão, commit e data de build
```

### Painel interativo (`--tui`)

- `←/→` ou `tab` (e `h/l`): troca a carta (Dev ♥ / QA ♠)
- `enter`: expande/recolhe detalhes da carta selecionada (modelo, esforço, cota, tokens + cache, tentativas e últimas linhas)
- `a` (ou `e`): expande/recolhe todas as cartas de uma vez
- `y`: copia o último erro ou a última saída completa da carta selecionada
- `Y`: copia o conteúdo integral de `report.md` da tarefa atual
- `↑/↓`, `j/k`, `PgUp/PgDn`, `g/G` ou roda do mouse: rola a tela inteira (cabeçalho e rodapé fixos)
- `i` (ou `n`, `/`): após concluir, abre a caixa **NOVO PROMPT** para disparar outro ciclo no mesmo painel (`Enter` envia, `Esc` volta)
- `q` / `esc` / `ctrl+c`: encerra o painel e cancela a execução pendente

O painel abre imediatamente (`estado: PREPARANDO`) enquanto consulta modelos e
cota do `agy` em paralelo. Ao terminar, **não fecha sozinho**: mostra o quadro
**MUDANÇAS E RESULTADO** (`git status`, `git diff` sem `.valete/` e prévia de
arquivos novos) até você sair.

O clipboard tenta **OSC 52** primeiro (com suporte a `tmux`) e usa `wl-copy`,
`xclip`, `xsel` ou `pbcopy` como fallback. Defina `VALETE_CLIPBOARD=native` para
priorizar a ferramenta nativa do sistema (útil no Wayland/COSMIC caso o terminal
não interprete OSC 52).

### Exemplo rápido de ponta a ponta (sem gastar cota)

```sh
tmp=$(mktemp -d)
./valete run --workdir "$tmp" --goal "criar parser" --json
./valete status
./valete logs --workdir "$tmp"
```

## Configuração (`.valete/config.json`) e Perfis

Crie, edite e alterne entre vários perfis nomeados sem sobrescrever os anteriores usando o assistente interativo (ou a tecla `p` dentro da Central `valete`):

```sh
valete configure
```

Quando já houver perfis salvos, o assistente pergunta se você quer **criar um novo perfil** (sugerindo um nome livre e bloqueando colisão), **alternar qual perfil fica ativo** ou **editar um existente**, permitindo manter o perfil atual como padrão se preferir.

Via flags (por exemplo, criando um perfil econômico e outro de desempenho):

```sh
valete configure --profile economico  --dev agy --qa agy --dev-model gemini-4-hydrogen-low  --qa-model gemini-4-hydrogen-low  --dev-effort low
valete configure --profile desempenho --dev agy --qa agy --dev-model claude-opus-5-5-high   --qa-model claude-sonnet-5-5-high --dev-effort high --activate=false
```

Liste e alterne perfis com `valete profile`:

```sh
valete profile                 # lista perfis e marca o ativo (*)
valete profile use desempenho  # torna "desempenho" o perfil padrão
valete profile show economico  # inspeciona a configuração efetiva
valete run --profile economico --goal "criar parser"   # sobrescreve só nesta execução
```

Você também pode editar `.valete/config.json` diretamente:

```json
{
  "default_preset": "economico",
  "quota_warn_pct": 15,
  "dev": {
    "agent": "agy",
    "model": "gemini-4-hydrogen-medium",
    "allow": ["go test"]
  },
  "qa": {
    "agent": "agy",
    "model": "claude-sonnet-5-5-low",
    "fallback_model": "gemini-4-hydrogen-low"
  },
  "presets": {
    "economico": {
      "dev": { "model": "gemini-4-hydrogen-low", "timeout": "10m" },
      "qa": { "model": "gemini-4-carbon-low" }
    }
  }
}
```

Precedência: flags da linha de comando > `--preset` > configuração do papel >
defaults seguros.

## Fase 2 — Antigravity (`agy`)

Exemplo com os dois papéis no `agy`:

```sh
valete run \
  --dev agy --qa agy \
  --dev-model gemini-4-hydrogen-low \
  --qa-model claude-sonnet-5-5-high \
  --workdir . \
  --goal "implementar o parser e os testes"
```

Flags principais de `run` (e `resume`):

| Flag | Padrão | Descrição |
| --- | --- | --- |
| `--goal` | — | objetivo da tarefa (obrigatório em `run`) |
| `--dev` / `--qa` | `fake` | agente de cada papel: `fake`, `agy` ou `claude` |
| `--dev-model` / `--qa-model` | — | `agy`: ID obrigatório (validado contra `agy models`); `claude`: alias ou ID opcional |
| `--dev-effort` / `--qa-effort` | — | esforço (`low\|medium\|high\|xhigh\|max`) |
| `--preset` / `--config` | — | seleciona preset ou caminho de `config.json` |
| `--workdir` | diretório atual | onde os agentes executam e onde ficam `brief.md`/`report.md` |
| `--max-attempts` | `3` | tentativas antes de parar e pedir humano |
| `--timeout` | `30m` | timeout da tarefa inteira |
| `--tui` | `false` | painel interativo |
| `--json` | `false` | eventos e resumo em NDJSON |
| `--copy` | `false` | copia o resultado final para o clipboard |
| `--allow` | — | libera comando literal adicional no modo headless (repetível) |
| `--no-diff` | `false` | não inclui o snapshot `git status`/`git diff` no `brief.md` |
| `--skip-permissions` | `false` | opt-in inseguro para `--dangerously-skip-permissions` |
| `--skip-model-check` | `false` | pula validação de modelo contra `agy models` (só `agy`) |

### Códigos de saída

- `0`: tarefa concluída (`COMPLETED`) ou comando de consulta bem-sucedido
- `1`: tarefa terminou em `FAILED` ou erro interno de execução
- `2`: erro de uso, flag inválida ou `.valete/config.json` inválido
- `3`: agente indisponível (binário ausente, permissão headless negada, falha de login do `claude`, `doctor` reprovado)
- `130`: execução interrompida (`SIGINT` / cancelamento)

### Aviso de cota e permissões

Cada turno do `agy` consome cota do grupo do modelo escolhido (`Gemini Models`
ou `Claude and GPT models`). O Valete avisa quando a janela de 5h ou semanal
atinge `<= quota_warn_pct` e aplica `fallback_model` se estiver em `0%`.

No modo `-p`, o Valete liga `--sandbox` e `--mode accept-edits` por padrão e
**nunca** usa `--dangerously-skip-permissions` sem `--skip-permissions`.

Por padrão, o adapter `agy` libera apenas comandos locais seguros:
`go build`, `go test`, `go vet`, `go run`, `go fmt`, `gofmt`, `go version`,
`go env`, `go list`, `go mod init`, `mkdir`, `pwd`, `ls`, `cat`, `find`,
`git status` e `git diff`.

- Comandos que acessam rede (`go get`, `go mod tidy`, `go install`) ficam
  bloqueados por padrão; libere-os explicitamente via `--allow "<comando>"`
  (inclusive em `valete resume <task-id> --allow "<comando>"`) ou no
  `.valete/config.json`.
- **Atenção:** passar `--allow "go"` libera o toolchain Go inteiro, incluindo
  comandos de rede (`go get`, `go mod tidy`, `go install`). Prefira regras
  específicas como `--allow "go mod tidy"`.

## Fase 3 — Claude Code (`claude`)

O adapter `claude` roda um turno por chamada com
`claude -p "<prompt>" --output-format stream-json --verbose`, retomando a
sessão com `--resume <session-id>`. Os papéis podem misturar agentes:

```sh
# os dois papéis no Claude Code (modelo opcional; vazio usa o padrão do claude)
valete run --dev claude --qa claude --dev-model opus --qa-model sonnet --goal "implementar o parser"

# Dev no Claude Code, QA no Antigravity
valete run --dev claude --qa agy --qa-model gemini-4-hydrogen-low --goal "implementar o parser"

# perfil salvo
valete configure --profile claude --dev claude --qa claude --dev-model opus --dev-effort high
```

- **Modelo e esforço**: `--dev-model`/`--qa-model` aceitam alias (`opus`,
  `sonnet`, `haiku`) ou ID completo e são opcionais. O esforço vai em
  `--effort` (`low|medium|high|xhigh|max`); não há sufixo no ID como no `agy`.
  `fallback_model` do config vira `--fallback-model`.
- **Permissões**: modo `acceptEdits` por padrão (`mode` no config aceita
  `accept-edits`, `auto`, `plan`, `dont-ask` e `default`). Os mesmos comandos
  locais liberados no `agy` viram `--allowedTools "Bash(go test *),…"`;
  `--allow "go mod tidy"` vira `Bash(go mod tidy *)`. Regras já no formato do
  Claude Code (`Bash(npm run *)`, `WebFetch`) passam sem mudança. Ações
  negadas (`permission_denials`) param a tarefa com exit `3` e sugerem
  `valete resume <task-id> --allow "<cmd>"`. `--skip-permissions` continua
  opt-in explícito.
- **Sandbox**: desligado por padrão (o sandbox do Claude Code bloqueia escrita
  fora do projeto, como o cache do `go build`); ligue com `"sandbox": true` no
  papel.
- **Timeout**: cada turno tem limite de 15 minutos; o `timeout` do papel no
  config substitui esse valor.
- **Cota**: não há comando local de cota. O painel mostra as janelas `5h` e
  `weekly` do último `rate_limit_event` recebido no stream (vazio antes do
  primeiro turno). `valete models` continua listando só o `agy`.
- **Slash commands e skills**: um `--goal` com `/nome` (ex.: `/design`,
  `/frontend-design:frontend-design`) funciona. O Claude Code reconhece o
  comando mesmo no meio do prompt montado pelo Valete e o executa pela
  ferramenta `Skill`. Use o nome exato da lista do seu `claude`.
- **Logs**: um arquivo por turno em `.valete/logs/` (`dev-…`/`qa-…`), visível
  em `valete logs`.

## Documentação adicional

- [docs/INVESTIGACAO.md](docs/INVESTIGACAO.md): revisão técnica (fluxo, modelos, Copilot CLI, usabilidade)
- [docs/FASE3.md](docs/FASE3.md): guia único de validação, contrato do adapter Claude Code (Fase 3) e roadmap pós-Fase 3 (notificações Linux e extensão VS Code)
- [docs/adr/](docs/adr/): decisões arquiteturais registradas

## Testes

```sh
make check
# equivalente a:
gofmt -l cmd internal && go vet ./... && go test -race ./...
```

Nenhum teste executa o `agy` ou o `claude` reais: os adapters usam `Runner`
injetável e as fixtures reais de `internal/agent/agy/testdata/` e
`internal/agent/claude/testdata/`. As suítes de conformidade contra os
binários reais ficam desligadas por padrão porque gastam cota:

```sh
VALETE_AGY_E2E=1 go test ./internal/agent/agy -run TestConformanceReal -v
VALETE_CLAUDE_E2E=1 go test ./internal/agent/claude -run TestConformanceReal -v
```

A conformidade real do `claude` roda num diretório temporário vazio, em modo
`plan`, sem regras de Bash e sem repassar `VALETE_CLAUDE_E2E` ao processo
filho (senão um `go test` rodado pelo agente dispararia o teste de novo).
