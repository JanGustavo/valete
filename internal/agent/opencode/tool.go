package opencode

import (
	"path/filepath"
	"strings"
)

// maxToolSummary limita a descrição de uma ação no mini terminal da TUI.
const maxToolSummary = 160

// toolSummary descreve uma ferramenta do OpenCode (v1 ou v2) em uma linha,
// no estilo de um terminal: "$ go test ./..." para comandos, "leu main.go"
// para arquivos. Ferramentas desconhecidas aparecem pelo nome.
func toolSummary(name string, in wireToolInput) string {
	file := firstNonEmpty(in.Path, in.FilePath, in.FilePathAlt)
	if file != "" {
		file = filepath.Base(file)
	}
	lower := strings.ToLower(strings.TrimSpace(name))
	var s string
	switch lower {
	case "shell", "bash":
		s = "$ " + oneLine(in.Command)
	case "read":
		s = "leu " + orName(file, name)
	case "write":
		s = "escreveu " + orName(file, name)
	case "edit", "multiedit", "patch", "apply_patch":
		s = "editou " + orName(file, name)
	case "glob", "grep", "list":
		s = "buscou " + oneLine(firstNonEmpty(in.Pattern, file, name))
	case "websearch":
		s = "pesquisou na web: " + oneLine(in.Query)
	case "webfetch":
		s = "abriu " + oneLine(in.URL)
	case "execute":
		s = "executou script"
		if d := oneLine(in.Description); d != "" {
			s += ": " + d
		}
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
