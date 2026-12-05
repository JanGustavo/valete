# Validação Independente — Valete (`agy/validacao`)

Relatório de auditoria técnica e revisão adversarial após a conclusão da **T16** e do merge de `agy/review` em `master` (`v0.1.0`).

---

## 1. Tabela de Achados

| ID | Gravidade | Área | Evidência | Status |
| --- | --- | --- | --- | --- |
| V-01 | **Crítica** | `agy` / permissões | No log real `/tmp/valete-sandbox/.valete/logs/qa-20261205T171031.500009210-001.log` (linhas 32–34), `agy` negou `go build ... && rm -f hello && ...` emitindo `step_update` `state: "DONE"` **sem `output` e sem `tool_info.error`**, seguido de `result.denied_actions`. A T16 original só olhava `state: "ERROR"`, retornando vazio (`Bash`) nesse caso real. | **Corrigido** em `internal/agent/agy/{wire.go,stream.go}` + fixture `denied_done_no_output.ndjson` + teste |
| V-02 | **Alta** | `orchestrator` / testes T16 | `TestQAPromptAsksToInspectAndTest` em `internal/orchestrator/orchestrator_test.go` falhava após alteração do `qaPrompt` na T16. | **Corrigido** em `orchestrator_test.go` (adicionado `TestDevPromptGuidance`) |
| V-03 | **Alta** | `orchestrator` / `gitdiff` | Verificado com `git` real: `:(exclude).env*` não exclui arquivos em subdiretórios (`sub/.env`, `sub/secrets.yaml`, `sub/credentials.db`). | **Corrigido** em `internal/orchestrator/gitdiff.go` adicionando `:(exclude,glob)**/<padrão>` + teste `TestGitDiffSnapshotExcludesSensitiveFilesInBrief` |
| V-04 | **Média** | `agy` / `errors.go` | `splitCommand` usava `strings.FieldsFunc` em todo `&`, quebrando redirecionamentos como `2>&1` em `["2>", "1"]`. | **Corrigido** em `internal/agent/agy/errors.go` + teste `TestSplitCommandPreservesRedirects` |
| V-05 | **Média** | `agy` / `stream.go` | `emitResult` ignorava `exitCode != 0` caso o último evento `result` viesse com `status: "SUCCESS"`. Também coletava qualquer `step_update` `ERROR` sem filtrar se era erro de permissão. | **Corrigido** em `internal/agent/agy/stream.go` + testes em `adversarial_test.go` e `permission_test.go` |
| V-06 | **Média** | `agy` / `runner.go` | `ExecRunner` matava apenas o PID direto ao cancelar `ctx`, podendo deixar subprocessos filhos (ex.: `sh -c "sleep 5 & wait"`) segurando `stdout`. | **Corrigido** com `Setpgid: true`, `kill(-pgid, SIGKILL)` e `WaitDelay = 2s` (`runner_unix.go`/`runner_other.go`) + teste em `runner_test.go` |
| V-07 | **Média** | `state` / concorrência | `FileStore` usava apenas `sync.Mutex` em memória; dois processos `valete` simultâneos na mesma pasta podiam sobrescrever `state.json` via `rename`. | **Corrigido** com `syscall.Flock` em `state.json.lock` (`lock_unix.go`/`lock_other.go`) + teste multi-instância |
| V-08 | **Média** | `clipboard` / OSC 52 | Terminais (xterm/tmux/etc.) descartam sequências OSC 52 acima de ~74 KB brutos (100 KB base64). | **Corrigido** com limite `maxOSC52Bytes = 74 * 1024` caindo para fallback nativo (`wl-copy`/`xclip`/`xsel`/`pbcopy`) + testes |
| V-09 | **Média** | `config` / validação | `.valete/config.json` ignorava silenciosamente campos desconhecidos (typos como `dev_model`). | **Corrigido** com `DisallowUnknownFields()` em `internal/config/config.go` + teste |
| V-10 | **Baixa** | `agy` / `log.go` | `formatArgs` não mascarava flags no formato `--token=valor` e logs em `.valete/logs` cresciam sem rotação/limite. | **Corrigido** com redação de `--flag=valor`, teto de 5 MiB por turno e poda mantendo os 100 logs mais recentes + testes |
| V-11 | **Baixa** | `orchestrator` / `resume` | `newTaskID()` podia colidir no mesmo nanossegundo em tarefas concorrentes com mesmo objetivo; `Resume` descartava `LastError` (ex.: timeout no Dev) quando existia `report.md` antigo de reprovação. | **Corrigido** com contador atômico em `newTaskID()` e preservação seletiva de `LastError` no `Resume` + `adversarial_test.go` |
| V-12 | **Baixa** | `cmd/valete` / CLI | `--skip-model-check` imprimia placeholder `agy models` no `--help` por crases; `doctor` não checava `copilot` no `PATH`; `--timeout` não considerava `timeout` do `config.json`. | **Corrigido** em `run.go`, `resume.go`, `doctor.go`, `exec.go` + teste `TestE2EBinaryFlowsAndExitCodes` |
| V-13 | **Info** | `handoff` | BOM UTF-8 no início de `report.md` fazia falhar a detecção de `---` na linha 0. | **Corrigido** em `internal/handoff/handoff.go` + testes adversariais |
| V-14 | **Info** | `agy` / sandbox real | No log real `/tmp/valete-sandbox/.valete/logs/dev-20261205T171013.666372375-001.log` (linha 21), `go mod init` dentro de `run_command` falhou com `open /tmp/valete-sandbox/go.mod: read-only file system` sob `--sandbox`, enquanto `write_file` gravou normalmente. | **Aberto (comportamento do sandbox do `agy`)** — documentado nas instruções de smoke test e mitigado quando o projeto já possui `go.mod` ou o Dev usa `write_file` |

---

## 2. Verificado vs. Hipótese

### Verificado diretamente
- Todo o fluxo de permissões, `splitCommand`, `DefaultAllowRules`, `--settings` JSON com entrada hostil, pathspecs de exclusão em `git` real (`/tmp`), truncamento a 20 KB, `--no-diff`, códigos de saída (`0`, `1`, `2`, `3`, `130`), `resume`, `--json` e `SIGINT` no binário compilado (`cmd/valete/e2e_test.go`).
- Estrutura real de eventos do `agy` nos logs de `/tmp/valete-sandbox/.valete/logs/` (leitura somente): tanto `state: "DONE"` sem `output` quanto `denied_actions` e `cache_read_tokens`.
- Presença de `/usr/bin/copilot` como symlink para `/usr/share/code/bin/copilot-shim/copilot` (sem executar).
- Suite completa verde com `gofmt -l`, `go vet ./...` e `go test -race -count=1 ./...`.

### Hipóteses / pendências fora de escopo
- O comportamento exato do flag `--json` do GitHub Copilot CLI oficial (campos JSONL e momento de emissão do `session_id`) permanece não verificado localmente porque o binário oficial do Copilot CLI não está instalado nesta máquina (apenas o shim instalador do VS Code). A restrição arquitetural correspondente foi registrada em [docs/FASE3.md](file:///home/jandersongustavo/Projetos/asSoftware/valete/docs/FASE3.md).
- Como o modelo LLM em `agy` pode ou não reagir ao novo `devPrompt` ("Se não existir go.mod, crie com `go mod init`") dentro do `--sandbox` em `/tmp` depende de validação manual com o `agy` real pelo usuário.
