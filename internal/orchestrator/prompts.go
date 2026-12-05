package orchestrator

import (
	"fmt"
	"strings"

	"github.com/jangustavo/valete/internal/state"
)

// devPrompt monta a instrução do Dev, incluindo os problemas apontados pelo
// QA na tentativa anterior.
func devPrompt(goal string, attempt, maxAttempts int, problems []string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Tentativa %d/%d da tarefa.\nObjetivo: %s\n", attempt, maxAttempts, goal)
	if len(problems) > 0 {
		b.WriteString("\nO QA reprovou a tentativa anterior. Corrija:\n")
		for _, problem := range problems {
			fmt.Fprintf(&b, "- %s\n", problem)
		}
	}
	b.WriteString("\nImplemente a tarefa e relate o que foi feito.\n")
	return b.String()
}

// briefContent é o conteúdo gravado em brief.md a cada tentativa.
func briefContent(goal string, attempt int, text string) string {
	return fmt.Sprintf("# %s\n\nTentativa %d\n\n%s\n", goal, attempt, strings.TrimSpace(text))
}

// qaPrompt monta a instrução do QA, apontando onde ler o brief e onde gravar
// o report.md (relativo ao diretório de trabalho do agente).
func qaPrompt(task state.Task) string {
	return fmt.Sprintf(
		"Valide a tarefa %q.\n"+
			"Antes do veredito, inspecione os arquivos, compile e execute os testes (use go build e go test quando existirem).\n"+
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
