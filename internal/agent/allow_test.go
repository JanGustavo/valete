package agent

import "testing"

func TestSuggestRule(t *testing.T) {
	for in, want := range map[string]string{
		`sed -n '/^Tentativa/,$p' .valete/tasks/t-1/brief.md`: "sed -n",
		"grep -rn foo .":           "grep -rn",
		"git log --oneline -5":     "git log",
		"go mod tidy":              "go mod tidy",
		"rm -rf build":             "rm -rf build",
		"touch marcador.txt":       "touch",
		"npm run build":            "npm run build",
		"awk '{print $1}' f":       "awk",
		"GOFLAGS=-x go test ./...": "go test",
		"make":                     "make",
		"":                         "",
	} {
		if got := SuggestRule(in); got != want {
			t.Fatalf("SuggestRule(%q) = %q, quer %q", in, got, want)
		}
	}
}

func TestQuoteArg(t *testing.T) {
	for in, want := range map[string]string{
		"sed -n":  `"sed -n"`,
		"echo $p": `'echo $p'`,
		"it's":    `'it'\''s'`,
	} {
		if got := QuoteArg(in); got != want {
			t.Fatalf("QuoteArg(%q) = %s, quer %s", in, got, want)
		}
	}
}

func TestReadOnlyRulesNeverWrite(t *testing.T) {
	for _, r := range ReadOnlyAllowRules() {
		switch r {
		case "sed", "sed -i", "awk", "tee", "rm", "mv", "cp", "curl", "wget":
			t.Fatalf("regra %q pode escrever ou usar a rede", r)
		}
	}
}
