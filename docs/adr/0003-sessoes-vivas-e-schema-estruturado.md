# ADR 0003: Sessões Vivas (`--input-format stream-json`) e Saída Estruturada (`--json-schema`)

- **Data:** 2026-12-05
- **Status:** Proposta (observação e critérios de adoção)

## Contexto

Cada invocação inicial do `agy -p` carrega ~10.9k tokens de contexto fixo (`testdata/stream_ok.ndjson`). O Valete já reduz custo entre tentativas reutilizando `--conversation <id>`, porém cada turno inicia um novo processo `agy`.

O `agy` (v1.5.25) também oferece:
- `--input-format stream-json` (junto com `--output-format stream-json`) para manter um processo aberto recebendo um turno NDJSON por linha em `stdin`;
- `--json-schema` para impor um schema JSON (`"type": "object"`) ao resultado final do turno.

## Opções consideradas

1. **Manter processo-por-turno com `--conversation <id>`** (atual): simples, alinhado ao contrato `Send(ctx, req) (<-chan Event, error)` do `internal/agent.Agent`, funciona igualmente para `agy`, `claude` e `copilot`.
2. **Migrar o adapter `agy` para processo vivo via `--input-format stream-json`**: elimina cold-start de processo entre tentativas, mas exige gerenciar pool de processos vivos por `SessionID`, timeouts por turno sem EOF e o schema exato de entrada em `stdin` (não impresso em `agy --help`).
3. **Usar `--json-schema` no QA para substituir `report.md`**: elimina falhas de formatação Markdown, mas acopla a validação a flags específicas de CLI (nem todo adapter suporta `--json-schema` igual) e altera o fluxo baseado em arquivo `.valete/tasks/<id>/report.md`.

## Decisão

1. Manter o modelo processo-por-turno + `--conversation <id>` nesta revisão, corrigindo o bug onde `SessionID` se perdia quando o turno terminava com erro.
2. Não adotar `--input-format stream-json` sem antes capturar e validar o schema oficial de mensagem de entrada contra o `agy` real (Princípio 6).
3. Manter `report.md` como handoff canônico (com parser resiliente) e reservar `--json-schema` como otimização opcional futura por adapter (ex.: Valete sintetizar `report.md` a partir de JSON estruturado quando o adapter suportar).

## Consequências

- O contrato `internal/agent.Agent` permanece inalterado e simples para a Fase 3 (adapter Claude Code).
- A perda de sessão em erros e a falta de persistência para retomada (`valete resume`) são resolvidas imediatamente sem aumentar a complexidade de processos persistentes.
