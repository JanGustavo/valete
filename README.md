# Valete

CLI em Go que orquestra agentes de IA em dois papéis — **Dev** e **QA** — por
troca de arquivos. O Valete nunca chama modelo: ele envia prompts, dita o
estado da tarefa (dev → QA → dev em caso de reprovação) e mostra telemetria.
Quem fala com o modelo é um *adapter* de `internal/agent`.

## Requisitos

- Go 1.22+
- Para a Fase 2: o CLI `agy` (Antigravity) no `PATH`, autenticado.

## Build

```sh
go build -o valete ./cmd/valete
```

## Fluxo de uma tarefa

1. O Dev implementa e responde em texto.
2. O Valete grava `.valete/tasks/<id>/brief.md`.
3. O QA lê o brief e grava `.valete/tasks/<id>/report.md`:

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

4. `passed` conclui a tarefa; `failed` devolve os problemas ao Dev na próxima
   tentativa. Ao esgotar `--max-attempts`, a tarefa termina em `FAILED` e pede
   intervenção humana.

Estados: `IDLE → RUNNING → WAITING → COMPLETED | FAILED`.

## Fase 1 — agentes fake

Sem custo e sem tocar no `agy`, os dois papéis usam `fake` (padrão):

```sh
valete run --goal "criar parser"
valete run --goal "criar parser" --tui   # painel interativo
valete status                            # lista as tarefas
```

No painel: `←/→` ou `tab` troca a carta, `enter` expande os detalhes
(modelo, esforço, cota, tokens, tentativas e últimos eventos), `q`/`esc` sai.

## Fase 2 — Antigravity (`agy`)

Pré-requisitos:

```sh
agy models    # lista "<id>  <nome>"; o esforço faz parte do ID
agy usage     # cota por grupo (weekly e 5h), sem gastar cota
```

Exemplo com os dois papéis no agy:

```sh
valete run \
  --dev agy --qa agy \
  --dev-model gemini-4-hydrogen-low \
  --qa-model claude-sonnet-5-5-high \
  --workdir . \
  --goal "implementar o parser e os testes"
```

Flags de `run`:

| Flag | Padrão | Descrição |
| --- | --- | --- |
| `--goal` | — | objetivo da tarefa (obrigatório) |
| `--dev` / `--qa` | `fake` | agente de cada papel: `fake` ou `agy` |
| `--dev-model` / `--qa-model` | — | ID do modelo do agy (obrigatório quando o papel usa `agy`) |
| `--workdir` | diretório atual | onde os agentes executam e onde ficam `brief.md`/`report.md` |
| `--max-attempts` | `3` | tentativas antes de parar e pedir humano |
| `--tui` | `false` | painel interativo |

O `state.json` (lista de tarefas do `valete status`) continua no diretório de
onde o comando foi executado; os arquivos de handoff e o `cwd` do `agy` seguem
o `--workdir`.

### Aviso de cota

Cada turno do `agy` consome cota do grupo do modelo escolhido. Dentro de um
grupo, os modelos compartilham um limite **semanal** e um limite de **5
horas**; modelos mais caros consomem mais rápido. O painel `--tui` mostra o
saldo por grupo, e `agy usage` consulta a cota sem gastá-la. Tarefas longas ou
`--max-attempts` alto podem esgotar a janela de 5 horas.

### Aviso de permissões

No modo `-p` o `agy` opera com `permission_mode` `always-proceed`: ele pode
executar comandos e escrever arquivos sem pedir confirmação. O Valete liga
`--sandbox` e `--mode accept-edits` por padrão e **nunca** usa
`--dangerously-skip-permissions`. Ainda assim:

- rode em um projeto versionado (`git`) e revise o diff antes de commitar;
- prefira um `--workdir` dedicado, não o seu home;
- trate o `brief.md`/`report.md` como entrada não confiável para automações
  externas.

## Testes

```sh
go vet ./... && go test -race ./...
```

Nenhum teste executa o `agy` real: o adapter usa um `Runner` injetável e as
fixtures de `internal/agent/agy/testdata/`. A suíte de conformidade contra o
`agy` real fica desligada por padrão porque gasta cota:

```sh
VALETE_AGY_E2E=1 go test ./internal/agent/agy -run TestConformanceReal -v
```
