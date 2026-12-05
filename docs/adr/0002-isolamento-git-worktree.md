# ADR 0002: Isolamento do Ciclo Dev↔QA com Git Worktree

- **Data:** 2026-12-05
- **Status:** Proposta (não implementada nesta revisão)

## Contexto

Atualmente Dev e QA operam diretamente sobre o diretório `--workdir`. Se uma tarefa falha após `--max-attempts` ou sofre timeout, o working tree do usuário permanece parcialmente modificado, misturado com alterações locais prévias e com artefatos de `.valete/` quando não ignorados.

## Opções consideradas

1. **Execução direta no `--workdir`** (atual): simples, funciona fora de repositórios Git e acessa imediatamente arquivos não rastreados (`.env`, dependências locais), mas deixa o repo sujo em falhas.
2. **Worktree automático por tarefa** (`.valete/worktrees/<task-id>` em branch `valete/<task-id>`): isola completamente cada tarefa do working tree principal e permite inspecionar/aplicar o diff final apenas quando o QA aprova.
3. **Worktree opt-in (`--worktree`)**: preserva o fluxo simples para repositórios pequenos/sem Git e habilita isolamento quando desejado.

## Decisão

Documentar o desenho para implementação futura como **opt-in (`--worktree`)**:
- Criar worktree em `.valete/worktrees/<task-id>` a partir de `HEAD` (exigindo working tree limpo ou aviso explícito de que mudanças não commitadas não serão copiadas).
- Gravar `brief.md`/`report.md` e logs fora do diff versionado (ou manter `.valete/` no `.gitignore`).
- Ao finalizar com `COMPLETED`, manter a branch/worktree ou oferecer `--worktree-merge` / instrução explícita de merge; nunca dar `git reset --hard` ou apagar alterações sem confirmação do usuário.

## Consequências

- Evita introduzir risco de perda de trabalho local ou quebra de projetos com arquivos ignorados (`.env`, `node_modules`) durante esta revisão.
- O enriquecimento de `brief.md` com `git status`/`git diff` implementado agora já prepara o fluxo para trabalhar naturalmente sobre worktrees no futuro.
