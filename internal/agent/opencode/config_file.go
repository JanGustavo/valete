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
