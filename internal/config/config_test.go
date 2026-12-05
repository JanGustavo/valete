package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestLoadMissingReturnsDefaults(t *testing.T) {
	cfg, path, err := Load("", t.TempDir())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if path != "" {
		t.Fatalf("path = %q, quer vazio", path)
	}
	if cfg.QuotaWarnPct != DefaultQuotaWarnPct {
		t.Fatalf("QuotaWarnPct = %d, quer %d", cfg.QuotaWarnPct, DefaultQuotaWarnPct)
	}
}

func TestLoadExplicitMissingErrors(t *testing.T) {
	_, _, err := Load(filepath.Join(t.TempDir(), "nao-existe.json"))
	if err == nil {
		t.Fatal("erro esperado quando explicitPath não existe")
	}
}

func TestLoadSearchOrderAndPresetResolution(t *testing.T) {
	workDir := t.TempDir()
	cwd := t.TempDir()

	cfgDir := filepath.Join(workDir, ".valete")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	body := `{
  "default_preset": "fast",
  "quota_warn_pct": 20,
  "dev": {
    "agent": "agy",
    "model": "gemini-4-hydrogen-medium",
    "allow": ["go test"]
  },
  "qa": {
    "agent": "agy",
    "model": "claude-sonnet-5-5-medium",
    "fallback_model": "gemini-4-hydrogen-low"
  },
  "presets": {
    "fast": {
      "dev": {"model": "gemini-4-hydrogen-low", "timeout": "10m", "allow": ["make test", "go test"]},
      "qa": {"model": "gemini-4-carbon-low"}
    }
  }
}`
	cfgPath := filepath.Join(cfgDir, "config.json")
	if err := os.WriteFile(cfgPath, []byte(body), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	cfg, found, err := Load("", workDir, cwd)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if found != cfgPath {
		t.Fatalf("found = %q, quer %q", found, cfgPath)
	}

	dev, qa, warnPct, err := cfg.Resolve("")
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if warnPct != 20 {
		t.Fatalf("warnPct = %d, quer 20", warnPct)
	}
	if dev.Model != "gemini-4-hydrogen-low" || dev.Agent != "agy" {
		t.Fatalf("dev = %+v", dev)
	}
	if !reflect.DeepEqual(dev.Allow, []string{"go test", "make test"}) {
		t.Fatalf("dev.Allow = %#v", dev.Allow)
	}
	d, err := dev.ParseTimeout()
	if err != nil || d != 10*time.Minute {
		t.Fatalf("ParseTimeout = %s, err=%v", d, err)
	}
	if qa.Model != "gemini-4-carbon-low" || qa.FallbackModel != "gemini-4-hydrogen-low" {
		t.Fatalf("qa = %+v", qa)
	}
}

func TestResolveUnknownPresetErrors(t *testing.T) {
	cfg := Config{}
	if _, _, _, err := cfg.Resolve("inexistente"); err == nil || !strings.Contains(err.Error(), "inexistente") {
		t.Fatalf("err = %v, quer preset não encontrado", err)
	}
}

func TestLoadRejectsInvalidTimeoutAndQuotaPct(t *testing.T) {
	dir := t.TempDir()
	bad := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(bad, []byte(`{"dev":{"timeout":"amanha"}}`), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if _, _, err := Load(bad); err == nil {
		t.Fatal("erro esperado para timeout inválido")
	}

	if err := os.WriteFile(bad, []byte(`{"quota_warn_pct":150}`), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if _, _, err := Load(bad); err == nil {
		t.Fatal("erro esperado para quota_warn_pct > 100")
	}
}

func TestLoadRejectsUnknownFieldsAndInvalidJSON(t *testing.T) {
	dir := t.TempDir()
	bad := filepath.Join(dir, "config.json")

	if err := os.WriteFile(bad, []byte(`{"dev_model":"typo"}`), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if _, _, err := Load(bad); err == nil || !strings.Contains(err.Error(), "unknown field") {
		t.Fatalf("err = %v, quer unknown field", err)
	}

	if err := os.WriteFile(bad, []byte(`{invalido`), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if _, _, err := Load(bad); err == nil {
		t.Fatal("erro esperado para JSON inválido")
	}
}

func TestLoadUnreadableFileErrors(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignora permissão 0000")
	}
	dir := t.TempDir()
	p := filepath.Join(dir, "secret.json")
	if err := os.WriteFile(p, []byte(`{}`), 0o000); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	defer func() { _ = os.Chmod(p, 0o644) }()

	if _, _, err := Load(p); err == nil {
		t.Fatal("erro esperado para arquivo sem permissão de leitura")
	}
}

func TestSaveAndProfileLifecycle(t *testing.T) {
	dir := t.TempDir()
	path := DefaultPath(dir)

	cfg := Config{QuotaWarnPct: DefaultQuotaWarnPct}
	if err := cfg.SetPreset("economico", Preset{
		Dev: RoleConfig{Agent: "agy", Model: "gemini-4-hydrogen-low", Effort: "low"},
		QA:  RoleConfig{Agent: "agy", Model: "gemini-4-hydrogen-low", Effort: "low"},
	}, true); err != nil {
		t.Fatalf("SetPreset economico: %v", err)
	}
	if err := cfg.SetPreset("desempenho", Preset{
		Dev: RoleConfig{Agent: "agy", Model: "claude-opus-5-5-high", Effort: "high"},
		QA:  RoleConfig{Agent: "agy", Model: "claude-sonnet-5-5-high", Effort: "high"},
	}, false); err != nil {
		t.Fatalf("SetPreset desempenho: %v", err)
	}
	if err := Save(path, cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}

	loaded, found, err := Load("", dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if found != path {
		t.Fatalf("found = %q, quer %q", found, path)
	}
	if loaded.DefaultPreset != "economico" {
		t.Fatalf("DefaultPreset = %q, quer economico", loaded.DefaultPreset)
	}
	if got := loaded.PresetNames(); !reflect.DeepEqual(got, []string{"desempenho", "economico"}) {
		t.Fatalf("PresetNames = %v", got)
	}

	// Alterna para desempenho e regrava.
	if err := loaded.UsePreset("desempenho"); err != nil {
		t.Fatalf("UsePreset: %v", err)
	}
	if err := Save(path, loaded); err != nil {
		t.Fatalf("Save after UsePreset: %v", err)
	}
	loaded2, _, err := Load("", dir)
	if err != nil {
		t.Fatalf("Load 2: %v", err)
	}
	dev, qa, _, err := loaded2.Resolve("")
	if err != nil {
		t.Fatalf("Resolve ativo: %v", err)
	}
	if dev.Model != "claude-opus-5-5-high" || qa.Model != "claude-sonnet-5-5-high" || dev.Effort != "high" {
		t.Fatalf("dev/qa resolvidos = %+v / %+v", dev, qa)
	}

	// Remove o perfil ativo e confirma limpeza de DefaultPreset.
	if err := loaded2.DeletePreset("desempenho"); err != nil {
		t.Fatalf("DeletePreset: %v", err)
	}
	if loaded2.DefaultPreset != "" {
		t.Fatalf("DefaultPreset deveria ser limpo ao remover ativo, got %q", loaded2.DefaultPreset)
	}
	if err := loaded2.UsePreset("inexistente"); err == nil {
		t.Fatal("erro esperado ao ativar perfil inexistente")
	}
}
