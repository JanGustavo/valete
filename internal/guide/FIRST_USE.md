# Valete — Guia de Primeiro Uso

Bem-vindo ao **Valete**! Ele orquestra dois agentes de IA em ciclo — **Dev (`♥`)** e **QA (`♠`)** — por troca de arquivos, sem chamar modelos diretamente.

> **Regra de ouro:** O Valete só roteia prompts, guarda o estado da tarefa e mostra telemetria. Quem executa código e testes é o CLI configurado (`fake` ou `agy`).

## 1. Como funciona o fluxo

```text
Você (--goal)
   │
   ▼
[♥ DEV] implementa a tarefa ──▶ .valete/tasks/<id>/brief.md (+ git diff seguro)
   ▲                                      │
   │                                      ▼
   └─── reprovou (failed) ◀── .valete/tasks/<id>/report.md ◀── [♠ QA] valida e testa
                                          │
                                          ▼
                                 aprovou (passed) ──▶ COMPLETED
```

- Se o QA reprovar, os problemas listados em `report.md` voltam para o Dev na tentativa seguinte.
- Ao atingir `--max-attempts` ou erro de permissão, a tarefa para e preserva as sessões para você retomar com `valete resume`.

## 2. Teste agora sem gastar cota (`fake`)

Rode um ciclo completo simulado com o painel interativo (`--tui`):

```sh
valete doctor
valete run --goal "criar parser" --tui
```

Na TUI:
- `←` / `→` ou `Tab`: alterna entre a carta **DEV** e **QA**
- `Enter`: expande detalhes (`modelo`, `cota`, `tokens`, `últimos`)
- `a`: expande ou recolhe todas as cartas
- `y`: copia o erro ou a última saída da carta selecionada
- `Y`: copia o `report.md` completo
- `↑` / `↓`, `PgUp` / `PgDn` ou roda do mouse: rola a tela inteira
- `i`: ao terminar, digita um **novo prompt** e roda outro ciclo sem sair
- `q` / `Esc`: sai do painel

Ao concluir, o painel continua aberto mostrando **MUDANÇAS E RESULTADO** (arquivos alterados e diff).

## 3. Rodando com o Antigravity (`agy`) real

Antes de rodar, confira modelos disponíveis e saldo de cota:

```sh
valete models
```

Prepare um repositório com `git init` e `go mod init` (em projetos Go, ter `go.mod` prévio evita bloqueios de escrita no `--sandbox`) e execute:

```sh
valete run \
  --dev agy --qa agy \
  --dev-model gemini-4-hydrogen-low \
  --qa-model gemini-4-hydrogen-low \
  --workdir /caminho/do/projeto \
  --tui \
  --goal "implementar função soma e testes"
```

## 4. Permissões headless e `valete resume`

Por segurança, o Valete liga `--sandbox` e `--mode accept-edits` e libera apenas comandos locais seguros (`go build`, `go test`, `go vet`, `go run`, `go fmt`, `gofmt`, `go version`, `go env`, `go list`, `go mod init`, `mkdir`, `pwd`, `ls`, `cat`, `find`, `git status`, `git diff`).

Comandos de rede (`go get`, `go mod tidy`, `go install`) ficam bloqueados por padrão. Se algum comando for negado, o Valete mostra exatamente qual comando falhou e como retomar **sem perder o trabalho do Dev**:

```sh
valete resume <task-id> --allow "go mod tidy"
```

> **Atenção:** `--allow "go"` libera o toolchain Go inteiro (incluindo rede). Prefira regras específicas como `--allow "go mod tidy"`.

## 5. Automatize com `valete configure` e `valete profile`

Sem editar JSON na mão, você pode criar vários perfis nomeados (como `economico`, `desempenho`, `rapido`) sem sobrescrever os existentes e alternar entre eles a qualquer momento (ou pela tecla `p` dentro do `valete`):

```sh
valete configure                    # cria novo perfil, alterna ativo ou edita existente
valete profile                      # lista todos os perfis salvos
valete profile use desempenho       # alterna o perfil padrão ativo
valete run --profile economico --tui --goal "sua tarefa aqui"
```

O comando grava `.valete/config.json` na raiz do projeto:

```json
{
  "default_preset": "economico",
  "quota_warn_pct": 15,
  "dev": { "agent": "agy", "model": "gemini-4-hydrogen-low" },
  "qa":  { "agent": "agy", "model": "gemini-4-hydrogen-low" },
  "presets": {
    "economico": {
      "dev": { "model": "gemini-4-hydrogen-low", "timeout": "10m" },
      "qa":  { "model": "gemini-4-hydrogen-low" }
    }
  }
}
```

Depois basta rodar:

```sh
valete run --tui --goal "sua tarefa aqui"
```

## 6. Central Interativa (`valete`) e Contextos (Projeto, Dev e QA)

Rode apenas `valete` na pasta do projeto para abrir a **Central do Projeto**: ela cria automaticamente `context.md`, `dev-context.md` e `qa-context.md` em `.valete/`, detecta tarefas pendentes para retomar, inicia novas tarefas, alterna perfis salvos (`p`) e permite editar ou pedir à IA para refatorar cada contexto (`c` → `r`).

Pelo terminal você também pode gerenciar direto:

```sh
valete context init                                    # cria context.md, dev-context.md e qa-context.md
valete context add --role dev "Sem estado global"      # adiciona regra rápida ao Dev (♥)
valete context ai --role qa "Cobrar idempotência"      # pede ao agente para refatorar/adicionar regras
valete context show                                    # mostra contextos e sessão de QA salva
valete context reset-qa                                # apaga a memória do QA e começa do zero
```

- O **QA lembra das entregas anteriores** do projeto (sessão persistente) e cobra regressões entre módulos; o Dev começa limpo a cada tarefa.
- Ao reprovar, o QA pode sugerir `decision: rework` (corrigir) ou `decision: revert` (voltar atrás).
- Use `--fresh-qa` em `valete run` para ignorar a memória só uma vez.

## 7. Comandos do dia a dia

- `valete doctor` — checa `agy`, cota, modelos, permissões, clipboard e `git`
- `valete models` — lista modelos e cota restante por grupo
- `valete status` — lista tarefas salvas e seus estados
- `valete logs --last` — mostra o log completo do último turno
- `valete resume` — retoma a última tarefa que falhou ou foi interrompida
