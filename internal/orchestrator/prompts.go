package orchestrator

import (
	"fmt"
	"strings"

	"github.com/jangustavo/valete/internal/state"
)

const maxPromptContextRunes = 4000

// devPrompt monta a instrução do Dev, incluindo os problemas apontados pelo
// QA ou erro da tentativa anterior.
func devPrompt(goal string, attempt, maxAttempts int, problems []string, prevErr string) string {
	return devPromptWithContext(goal, attempt, maxAttempts, problems, prevErr, "")
}

func devPromptWithContext(goal string, attempt, maxAttempts int, problems []string, prevErr, projectCtx string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Tentativa %d/%d da tarefa.\nObjetivo: %s\n", attempt, maxAttempts, goal)
	b.WriteString("\n" + devTaskKindGuidance + "\n")
	if block := formatProjectContextBlock(projectCtx); block != "" {
		b.WriteString("\n" + block + "\n")
		b.WriteString("Consulte e respeite essas regras centrais de negócio e contratos antes de alterar o código.\n")
	}
	if len(problems) > 0 {
		b.WriteString("\nO QA reprovou a tentativa anterior. Corrija:\n")
		for _, problem := range problems {
			fmt.Fprintf(&b, "- %s\n", problem)
		}
	}
	if prevErr != "" {
		fmt.Fprintf(&b, "\nA tentativa anterior falhou com o erro:\n%s\n", prevErr)
	}
	b.WriteString("\n" + devDeliveryGuidance + "\n")
	return b.String()
}

// briefContent monta o conteúdo gravado em brief.md a cada tentativa,
// incluindo resumo do Dev, problemas anteriores e snapshot opcional do git.
func briefContent(goal string, attempt int, text string, prevProblems []string, diffSummary string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\nTentativa %d\n\n", goal, attempt)

	if len(prevProblems) > 0 {
		b.WriteString("## Problemas anteriores sendo corrigidos\n")
		for _, problem := range prevProblems {
			fmt.Fprintf(&b, "- %s\n", problem)
		}
		b.WriteString("\n")
	}

	b.WriteString("## Resumo do Dev\n")
	if trimmed := strings.TrimSpace(text); trimmed != "" {
		b.WriteString(trimmed)
	} else {
		b.WriteString("(sem resposta textual do Dev)")
	}
	b.WriteString("\n")

	if trimmed := strings.TrimSpace(diffSummary); trimmed != "" {
		b.WriteString("\n## Mudanças detectadas no workspace\n")
		b.WriteString(trimmed)
		b.WriteString("\n")
	}
	return b.String()
}

// qaPrompt monta a instrução do QA, apontando onde ler o brief e onde gravar
// o report.md (relativo ao diretório de trabalho do agente).
func qaPrompt(task state.Task) string {
	return qaPromptWithContext(task, "", false)
}

func qaPromptWithContext(task state.Task, projectCtx string, continuedSession bool) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Valide a tarefa %q.\n", task.Goal)
	if continuedSession {
		b.WriteString("Você está em uma sessão contínua de QA deste projeto: use a memória das entregas anteriores junto com o estado atual dos arquivos para cobrar impactos colaterais e regressões entre módulos.\n")
	}
	if block := formatProjectContextBlock(projectCtx); block != "" {
		b.WriteString("\n" + block + "\n")
	} else {
		b.WriteString("Se existir .valete/context.md no workspace, leia-o antes de validar.\n")
	}
	fmt.Fprintf(&b,
		"Se a tarefa não envolver código (texto, pesquisa, naming, documento), valide a entrega do Dev, registrada no brief, contra cada exigência do objetivo e NÃO rode build nem testes.\n"+
			"Se envolver código, verifique usando somente: go build, go vet, go test, gofmt -l, ls, cat, grep, head, tail. Para ler arquivos (inclusive o brief) prefira a ferramenta de leitura do próprio agente ou cat; não use sed, awk nem pipes. Rode comandos simples, um por vez. Se um comando for negado, diga no report qual foi e use status: failed.\n"+
			"Avalie conformidade com as regras de negócio, integrações entre módulos e testes (unitários e de integração). Se algo violar a regra de negócio ou quebrar contrato existente, reprove.\n"+
			"Brief: .valete/tasks/%s/brief.md\n"+
			"Escreva o veredito em .valete/tasks/%s/report.md seguindo EXATAMENTE este formato:\n"+
			"---\n"+
			"status: passed\n"+
			"---\n"+
			"\n"+
			"O frontmatter é delimitado por uma linha \"---\" no início e outra no fim.\n"+
			"O campo status deve ser exatamente \"passed\" ou \"failed\".\n"+
			"Quando status for \"failed\", você pode incluir opcionalmente `decision: rework` ou `decision: revert` no frontmatter e listar uma linha \"- problema\" para cada falha.\n"+
			"Se status for \"passed\", não liste problemas.\n"+
			"Não escreva nada fora do frontmatter e da lista de problemas.\n",
		task.ID, task.ID)
	return b.String()
}

func composePromptContext(projectCtx, roleTitle, roleCtx string) string {
	proj := stripEmptyTemplate(projectCtx)
	role := stripEmptyTemplate(roleCtx)
	if proj == "" && role == "" {
		return ""
	}
	if role == "" {
		return proj
	}
	if proj == "" {
		return roleTitle + "\n" + role
	}
	return proj + "\n\n" + roleTitle + "\n" + role
}

func stripEmptyTemplate(raw string) string {
	clean := stripHTMLComments(raw)
	var activeLines []string
	for _, line := range strings.Split(clean, "\n") {
		t := strings.TrimSpace(line)
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		activeLines = append(activeLines, t)
	}
	if len(activeLines) == 0 {
		return ""
	}
	return strings.TrimSpace(clean)
}

func stripHTMLComments(s string) string {
	for {
		start := strings.Index(s, "<!--")
		if start < 0 {
			return s
		}
		end := strings.Index(s[start+4:], "-->")
		if end < 0 {
			return s[:start]
		}
		s = s[:start] + s[start+4+end+3:]
	}
}

func formatProjectContextBlock(projectCtx string) string {
	trimmed := stripEmptyTemplate(projectCtx)
	if trimmed == "" {
		return ""
	}
	runes := []rune(trimmed)
	truncatedNote := ""
	if len(runes) > maxPromptContextRunes {
		trimmed = string(runes[:maxPromptContextRunes]) + "\n..."
		truncatedNote = "\n(Contexto truncado no prompt; leia .valete/context.md, dev-context.md ou qa-context.md com `cat` se precisar de detalhes.)"
	}
	return "## Contexto central do projeto (.valete/context.md)\n" + trimmed + truncatedNote
}

// devTaskKindGuidance separa tarefas de código das demais: antes o Dev
// sempre ouvia "comece pelo código, crie go.mod", até numa tarefa de naming.
const devTaskKindGuidance = "Se a tarefa for de código: comece pelo código, não explore o ambiente com comandos desnecessários e, num projeto Go sem go.mod, crie com `go mod init`.\n" +
	"Se não for de código (texto, pesquisa, naming, documento, análise): não altere arquivos do projeto nem rode build/testes; a sua resposta é a entrega."

// devDeliveryGuidance pede a entrega completa na resposta final, que o
// painel mostra em RESULTADO e o QA lê no brief.
const devDeliveryGuidance = "Na resposta final, entregue o resultado completo pedido no objetivo (não só um resumo). " +
	"Em tarefas de código, valide localmente com build/testes quando aplicável e relate para o QA o que foi alterado, quais regras/módulos foram afetados e se recomenda continuar ou rever alguma decisão. " +
	"Não comente sobre o Valete, permissões ou erros de outros agentes."
