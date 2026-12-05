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
