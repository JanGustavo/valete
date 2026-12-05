# ADR 0001: Formato de Configuração (.valete/config.json) e Resiliência do Handoff

- **Data:** 2026-12-05
- **Status:** Aceita

## Contexto

O Valete precisa de configuração por projeto/papel (modelo, esforço, regras de permissão, timeout, fallback de modelo e presets nomeados) e hoje não possui arquivo de configuração. As regras do projeto exigem `stdlib primeiro` e limitam dependências externas a `cobra`, `bubbletea`, `lipgloss` e `fsnotify`.

Ao mesmo tempo, o `report.md` gravado pelo QA usa frontmatter Markdown (`--- ... ---`), que hoje falha em casos legítimos de saída de LLMs (aspas no campo `status`, bullets `* ` ou numerados, cerca de código ```` ```markdown ````).

## Opções consideradas

1. **YAML/TOML para configuração** (ex.: `gopkg.in/yaml.v3`): mais conciso para humanos, porém adiciona dependência externa contra a política do projeto.
2. **JSON (`.valete/config.json`) com `encoding/json` da stdlib**: zero dependências novas, esquema explícito, fácil de validar e gerar programaticamente.
3. **Substituir `report.md` por JSON exclusivo**: exigiria alterar prompts e quebrar compatibilidade com agentes/testes existentes baseados em Markdown.

## Decisão

1. Adotar `.valete/config.json` usando exclusivamente `encoding/json` da biblioteca padrão, com precedência explícita: `flags CLI > preset selecionado > perfil do papel (dev/qa) > defaults seguros`.
2. Manter `report.md` com frontmatter como formato canônico de handoff entre Dev e QA, tornando `handoff.parseReport` tolerante a variações comuns de formatação (cercas de código, aspas em `status`, bullets `* `/numerados e fallback para `Body` quando `failed` não tiver lista).

## Consequências

- Zero novas dependências em `go.mod`.
- Usuários editam `.valete/config.json` (sem suporte a comentários JSON padrão; mitigado com documentação e exemplos claros no `README.md`).
- Compatibilidade total preservada com os testes e fixtures existentes da Fase 1/2 e futura Fase 3.
