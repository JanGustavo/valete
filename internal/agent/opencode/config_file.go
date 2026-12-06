package opencode

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// readConfiguredModel lê o modelo padrão configurado em opencode.json /
// opencode.jsonc (primeiro no workDir, depois em $XDG_CONFIG_HOME/opencode ou
// ~/.config/opencode). Não executa subprocessos.
func readConfiguredModel(workDir string) string {
	for _, path := range configCandidatePaths(workDir) {
		if m := parseModelFromConfigFile(path); m != "" {
			return m
		}
	}
	return ""
}

func configCandidatePaths(workDir string) []string {
	var paths []string
	if strings.TrimSpace(workDir) != "" {
		paths = append(paths,
			filepath.Join(workDir, "opencode.json"),
			filepath.Join(workDir, "opencode.jsonc"),
		)
	}
	if cfgDir := openCodeUserConfigDir(); cfgDir != "" {
		paths = append(paths,
			filepath.Join(cfgDir, "opencode.json"),
			filepath.Join(cfgDir, "opencode.jsonc"),
		)
	}
	return paths
}

func openCodeUserConfigDir() string {
	if xdg := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME")); xdg != "" {
		return filepath.Join(xdg, "opencode")
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	return filepath.Join(home, ".config", "opencode")
}

func parseModelFromConfigFile(path string) string {
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	clean := stripLineComments(string(raw))
	var doc struct {
		Model json.RawMessage `json:"model"`
	}
	if err := json.Unmarshal([]byte(clean), &doc); err != nil || len(doc.Model) == 0 {
		return ""
	}
	var str string
	if err := json.Unmarshal(doc.Model, &str); err == nil {
		return strings.TrimSpace(str)
	}
	var obj struct {
		ProviderID string `json:"providerID"`
		Model      string `json:"model"`
	}
	if err := json.Unmarshal(doc.Model, &obj); err == nil && obj.ProviderID != "" && obj.Model != "" {
		return obj.ProviderID + "/" + obj.Model
	}
	return ""
}

// readConfiguredBashAllows lê regras de permissão "allow" de shell/bash já
// definidas pelo usuário em opencode.json / opencode.jsonc (global e projeto),
// para que OPENCODE_CONFIG_CONTENT não atropele permissões globais escolhidas
// explicitamente pelo usuário. Aceita os formatos v1 ("permission") e v2 ("permissions").
func readConfiguredBashAllows(workDir string) []string {
	var (
		out  []string
		seen = make(map[string]bool)
	)
	add := func(pat string) {
		pat = strings.TrimSpace(pat)
		if pat == "" || seen[pat] {
			return
		}
		seen[pat] = true
		out = append(out, pat)
	}
	// Ordem: global primeiro, projeto depois.
	paths := configCandidatePaths(workDir)
	for i := len(paths) - 1; i >= 0; i-- {
		for _, pat := range parseBashAllowsFromConfigFile(paths[i]) {
			add(pat)
		}
	}
	return out
}

func parseBashAllowsFromConfigFile(path string) []string {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	clean := stripLineComments(string(raw))
	var doc struct {
		Permission  map[string]json.RawMessage `json:"permission"`
		Permissions []struct {
			Action   string `json:"action"`
			Resource string `json:"resource"`
			Effect   string `json:"effect"`
		} `json:"permissions"`
	}
	if err := json.Unmarshal([]byte(clean), &doc); err != nil {
		return nil
	}

	var allows []string
	// Formato v1: "permission": {"*": "allow", "bash": "allow" | {"*": "allow", ...}}
	for _, key := range []string{"*", "bash", "shell"} {
		val, ok := doc.Permission[key]
		if !ok {
			continue
		}
		var s string
		if err := json.Unmarshal(val, &s); err == nil {
			if strings.EqualFold(strings.TrimSpace(s), "allow") {
				allows = append(allows, "*")
			}
			continue
		}
		if key == "*" {
			continue
		}
		var m map[string]string
		if err := json.Unmarshal(val, &m); err == nil {
			for pat, eff := range m {
				if strings.EqualFold(strings.TrimSpace(eff), "allow") {
					allows = append(allows, pat)
				}
			}
		}
	}

	// Formato v2: "permissions": [{"action":"shell","resource":"*","effect":"allow"}]
	for _, rule := range doc.Permissions {
		act := strings.ToLower(strings.TrimSpace(rule.Action))
		if act != "shell" && act != "bash" && act != "*" {
			continue
		}
		if !strings.EqualFold(strings.TrimSpace(rule.Effect), "allow") {
			continue
		}
		res := strings.TrimSpace(rule.Resource)
		if res == "" {
			res = "*"
		}
		allows = append(allows, res)
	}
	return allows
}

// stripLineComments remove comentários de linha inteira // (comum em jsonc)
// preservando URLs dentro de strings JSON (ex.: "https://...").
func stripLineComments(src string) string {
	lines := strings.Split(src, "\n")
	for i, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "//") {
			lines[i] = ""
		}
	}
	return strings.Join(lines, "\n")
}
