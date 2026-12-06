package claude

import (
	"path/filepath"
	"strings"
)

// maxToolSummary limita a descrição de uma ação: é uma linha de log.
const maxToolSummary = 160

// toolSummary descreve uma ferramenta do Claude Code em uma linha, no estilo
// de um terminal: "$ go test ./..." para comandos, "escreveu nomes.md" para
// arquivos. Ferramentas desconhecidas aparecem pelo nome.
func toolSummary(name string, in wireToolInput) string {
	file := firstNonEmpty(in.FilePath, in.Path)
	if file != "" {
		file = filepath.Base(file)
	}
	var s string
	switch name {
	case "Bash":
		s = "$ " + oneLine(in.Command)
	case "Read":
		s = "leu " + orName(file, name)
	case "Write":
		s = "escreveu " + orName(file, name)
	case "Edit", "MultiEdit", "NotebookEdit":
		s = "editou " + orName(file, name)
	case "Glob", "Grep":
		s = "buscou " + oneLine(firstNonEmpty(in.Pattern, name))
	case "WebSearch":
		s = "pesquisou na web: " + oneLine(in.Query)
	case "WebFetch":
		s = "abriu " + oneLine(in.URL)
	case "Skill":
		s = "skill /" + strings.TrimPrefix(oneLine(in.Skill), "/")
	default:
		s = name
		if d := oneLine(in.Description); d != "" {
			s += ": " + d
		}
	}
	if r := []rune(s); len(r) > maxToolSummary {
		s = string(r[:maxToolSummary-1]) + "…"
	}
	return s
}

func oneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func orName(s, name string) string {
	if s == "" {
		return name
	}
	return s
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
