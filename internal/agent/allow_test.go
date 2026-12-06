package agent

import "testing"

func TestSuggestRule(t *testing.T) {
	for in, want := range map[string]string{
		`sed -n '/^Tentativa/,$p' .valete/tasks/t-1/brief.md`: "sed -n",
		"grep -rn foo .":           "grep -rn",
		"git log --oneline -5":     "git log",
		"git remote -v":            "git remote -v",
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
	rules := ReadOnlyAllowRules()
	has := make(map[string]bool, len(rules))
	for _, r := range rules {
		has[r] = true
		switch r {
		case "sed", "sed -i", "awk", "tee", "rm", "mv", "cp", "curl", "wget",
			"git remote", "git branch", "git tag", "git push":
			t.Fatalf("regra %q pode escrever ou usar a rede", r)
		}
	}
	for _, want := range []string{"which", "git remote -v", "git rev-parse"} {
		if !has[want] {
			t.Fatalf("ReadOnlyAllowRules sem %q", want)
		}
	}
}
