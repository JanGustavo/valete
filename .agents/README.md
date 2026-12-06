# Skills do Valete

Este diretório reúne as skills próprias mantidas junto ao repositório do **Valete** (além do link em `.claude/skills/` para compatibilidade com Claude Code).

## Ativação automática no projeto

Ao clonar e abrir o repositório:
- **Antigravity (`agy`)**: descobre automaticamente `.agents/skills/*/SKILL.md`.
- **Claude Code (`claude`)**: descobre automaticamente `.claude/skills/*/SKILL.md`.

## Instalar globalmente (para usar em outros projetos)

Na raiz do repositório clonado:

```sh
npx skills add . -g -a claude-code antigravity antigravity-cli -y
```

Ou diretamente pelo GitHub (após o push deste diretório):

```sh
npx skills add <owner>/valete -g -a claude-code antigravity antigravity-cli -y
```

Para instalar apenas uma skill específica (ex.: `cli-tui-design`):

```sh
npx skills add . -g -a claude-code antigravity antigravity-cli -s cli-tui-design -y
```

Para só listar as skills disponíveis sem instalar: `npx skills add . -l`.

## Onde cada agente procura

| Agente | No projeto | Global (`-g`) |
| --- | --- | --- |
| Antigravity (`agy`, IDE) | `.agents/skills/` | `~/.gemini/config/skills/` |
| Claude Code | `.claude/skills/` | `~/.claude/skills/` |

O `agy` não lê `~/.agents/skills` fora de um workspace; para usar a skill em
outros projetos, instale com `-g` como acima.

## Adicionar uma skill nova

1. Crie `.agents/skills/<nome>/SKILL.md` (frontmatter com `name` e
   `description`; arquivos de apoio em `references/`).
2. Crie o link para o Claude Code:
   `ln -s ../../.agents/skills/<nome> .claude/skills/<nome>`

No Windows, o git só cria o link de `.claude/skills/` com
`git config core.symlinks true` e permissão de criar links; sem isso, use a
instalação via `npx skills add` acima.
