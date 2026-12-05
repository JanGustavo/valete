package orchestrator

import (
	"fmt"
	"strings"

	"github.com/jangustavo/valete/internal/state"
)

// devPrompt monta a instrução do Dev, incluindo os problemas apontados pelo
// QA ou erro da tentativa anterior.
func devPrompt(goal string, attempt, maxAttempts int, problems []string, prevErr string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Tentativa %d/%d da tarefa.\nObjetivo: %s\n", attempt, maxAttempts, goal)
	if len(problems) > 0 {
		b.WriteString("\nO QA reprovou a tentativa anterior. Corrija:\n")
		for _, problem := range problems {
			fmt.Fprintf(&b, "- %s\n", problem)
		}
	}
	if prevErr != "" {
		fmt.Fprintf(&b, "\nA tentativa anterior falhou com o erro:\n%s\n", prevErr)
	}
	b.WriteString("\nImplemente a tarefa, valide localmente com build/testes quando aplicável e relate o que foi feito.\n")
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
	return fmt.Sprintf(
		"Valide a tarefa %q.\n"+
			"Antes do veredito, inspecione os arquivos, compile e execute os testes (use go build e go test quando existirem).\n"+
			"Execute também go vet ./... quando aplicável e revise o diff real contra o objetivo da tarefa.\n"+
			"Se algum comando de verificação falhar ou for bloqueado por permissão, reprove com status \"failed\" e descreva exatamente o comando e a causa.\n"+
			"Brief: .valete/tasks/%s/brief.md\n"+
			"Escreva o veredito em .valete/tasks/%s/report.md seguindo EXATAMENTE este formato:\n"+
			"---\n"+
			"status: passed\n"+
			"---\n"+
			"\n"+
			"O frontmatter é delimitado por uma linha \"---\" no início e outra no fim.\n"+
			"O campo status deve ser exatamente \"passed\" ou \"failed\".\n"+
			"Se status for \"passed\", não liste problemas.\n"+
			"Se status for \"failed\", escreva no corpo uma linha \"- problema\" para cada problema encontrado.\n"+
			"Não escreva nada fora do frontmatter e da lista de problemas.\n",
		task.Goal, task.ID, task.ID)
}
