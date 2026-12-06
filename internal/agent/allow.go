package agent

import (
	"regexp"
	"strings"
)

// ReadOnlyAllowRules são comandos só de leitura que os adapters liberam
// por padrão além do toolchain: o QA lê o brief e o código com eles, e
// negar um sed -n derrubava a tarefa inteira. Ficam fora os que escrevem
// (sed -i, awk, tee) e os de rede.
func ReadOnlyAllowRules() []string {
	return []string{
		"head", "tail", "wc", "grep", "rg", "sed -n", "diff", "sort", "uniq",
		"cut", "tree", "file", "stat", "realpath", "basename", "dirname",
		"which", "command -v", "readlink", "uname",
		"git log", "git show", "git ls-files", "git blame", "git remote -v",
		"git rev-parse", "git branch --show-current", "git branch --list",
		"git branch -a", "git branch -v", "git tag --list", "git tag -l",
		"go doc",
	}
}

// Programas cuja regra útil inclui o subcomando ("git log", não "git").
var withSubcommand = map[string]bool{
	"git": true, "go": true, "npm": true, "pnpm": true, "yarn": true, "npx": true,
	"cargo": true, "docker": true, "kubectl": true, "gh": true, "pip": true, "uv": true,
}

// Subcomandos que só fazem sentido com mais uma palavra ("go mod tidy",
// "npm run build"): liberar "go mod" inteiro abriria o download de módulos.
var withThirdWord = map[string]bool{
	"go mod": true, "go work": true, "go tool": true, "npm run": true, "pnpm run": true,
	"yarn run": true, "docker compose": true, "gh pr": true, "gh issue": true,
	"git remote": true, "git stash": true,
}

// Programas que apagam, movem ou mudam permissões: a sugestão fica o
// comando exato, para não liberar "rm -rf" em qualquer caminho.
var exactOnly = map[string]bool{
	"rm": true, "rmdir": true, "mv": true, "chmod": true, "chown": true, "dd": true,
	"kill": true, "pkill": true, "killall": true, "shred": true, "truncate": true,
}

var simpleFlag = regexp.MustCompile(`^-{1,2}[A-Za-z][A-Za-z0-9-]*$`)

// SuggestRule reduz um comando negado à regra a sugerir em --allow: o
// programa, mais o subcomando (git log, go mod tidy → go mod) ou a primeira
// flag simples (sed -n, grep -rn). Para rm, mv, chmod e afins devolve o
// comando exato. Antes a sugestão era o comando inteiro,
// que só liberava aquela linha exata e trazia aspas e $ para o shell.
func SuggestRule(segment string) string {
	fields := strings.Fields(segment)
	for len(fields) > 0 && strings.Contains(fields[0], "=") && !strings.HasPrefix(fields[0], "-") {
		fields = fields[1:] // VAR=valor comando ...
	}
	if len(fields) == 0 {
		return ""
	}
	prog := fields[0]
	if exactOnly[prog] {
		return strings.Join(fields, " ")
	}
	if len(fields) == 1 {
		return prog
	}
	next := fields[1]
	switch {
	case withSubcommand[prog] && !strings.HasPrefix(next, "-") && isWord(next):
		if sub := prog + " " + next; withThirdWord[sub] && len(fields) > 2 {
			if (!strings.HasPrefix(fields[2], "-") && isWord(fields[2])) || simpleFlag.MatchString(fields[2]) {
				return sub + " " + fields[2]
			}
		}
		return prog + " " + next
	case simpleFlag.MatchString(next):
		return prog + " " + next
	}
	return prog
}

func isWord(s string) bool {
	for _, r := range s {
		if !(r == '-' || r == '_' || r == '.' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z') {
			return false
		}
	}
	return s != ""
}

// QuoteArg cita s para colar no shell: aspas duplas quando é seguro, senão
// aspas simples (nada de $, ` ou \ sendo interpretado).
func QuoteArg(s string) string {
	if s != "" && !strings.ContainsAny(s, "\"$`\\!'") {
		return `"` + s + `"`
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
