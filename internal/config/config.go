// Package config carrega e resolve .valete/config.json por papel e preset.
package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// DefaultQuotaWarnPct é o limiar padrão (%) para avisar cota baixa.
const DefaultQuotaWarnPct = 15

// Config representa a configuração do projeto em .valete/config.json.
type Config struct {
	DefaultPreset string            `json:"default_preset,omitempty"`
	QuotaWarnPct  int               `json:"quota_warn_pct,omitempty"`
	Dev           RoleConfig        `json:"dev,omitempty"`
	QA            RoleConfig        `json:"qa,omitempty"`
	Presets       map[string]Preset `json:"presets,omitempty"`
}

// Preset agrupa configurações de Dev e QA sob um nome reutilizável.
type Preset struct {
	Dev RoleConfig `json:"dev,omitempty"`
	QA  RoleConfig `json:"qa,omitempty"`
}

// RoleConfig define opções por papel (dev ou qa).
type RoleConfig struct {
	Agent         string   `json:"agent,omitempty"`
	Model         string   `json:"model,omitempty"`
	Effort        string   `json:"effort,omitempty"`
	FallbackModel string   `json:"fallback_model,omitempty"`
	Mode          string   `json:"mode,omitempty"`
	Sandbox       *bool    `json:"sandbox,omitempty"`
	Timeout       string   `json:"timeout,omitempty"`
	Allow         []string `json:"allow,omitempty"`
}

// ParseTimeout interpreta Timeout como time.Duration. Vazio retorna 0.
func (r RoleConfig) ParseTimeout() (time.Duration, error) {
	if strings.TrimSpace(r.Timeout) == "" {
		return 0, nil
	}
	d, err := time.ParseDuration(strings.TrimSpace(r.Timeout))
	if err != nil {
		return 0, fmt.Errorf("config: timeout inválido %q: %w", r.Timeout, err)
	}
	if d < 0 {
		return 0, fmt.Errorf("config: timeout negativo %q", r.Timeout)
	}
	return d, nil
}

// Load lê explicitPath (se informado) ou o primeiro .valete/config.json
// encontrado nos diretórios de busca. Quando nenhum arquivo existe e
// explicitPath está vazio, devolve a configuração padrão e caminho vazio.
func Load(explicitPath string, searchDirs ...string) (Config, string, error) {
	if explicitPath != "" {
		cfg, err := readFile(explicitPath)
		if err != nil {
			return Config{}, "", err
		}
		return cfg, explicitPath, nil
	}

	seen := make(map[string]bool, len(searchDirs))
	for _, dir := range searchDirs {
		if strings.TrimSpace(dir) == "" {
			continue
		}
		abs, err := filepath.Abs(dir)
		if err != nil {
			abs = dir
		}
		if seen[abs] {
			continue
		}
		seen[abs] = true

		candidate := filepath.Join(abs, ".valete", "config.json")
		cfg, err := readFile(candidate)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return Config{}, "", err
		}
		return cfg, candidate, nil
	}

	return Config{QuotaWarnPct: DefaultQuotaWarnPct}, "", nil
}

func readFile(path string) (Config, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("config: ler %s: %w", path, err)
	}
	var cfg Config
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&cfg); err != nil {
		return Config{}, fmt.Errorf("config: decodificar %s: %w", path, err)
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return Config{}, fmt.Errorf("config: decodificar %s: conteúdo extra após JSON", path)
	}
	if cfg.QuotaWarnPct == 0 {
		cfg.QuotaWarnPct = DefaultQuotaWarnPct
	}
	if err := cfg.validate(); err != nil {
		return Config{}, fmt.Errorf("config: %s: %w", path, err)
	}
	return cfg, nil
}

func (c Config) validate() error {
	if c.QuotaWarnPct < 0 || c.QuotaWarnPct > 100 {
		return fmt.Errorf("quota_warn_pct deve ficar entre 0 e 100 (atual %d)", c.QuotaWarnPct)
	}
	for role, rc := range map[string]RoleConfig{"dev": c.Dev, "qa": c.QA} {
		if _, err := rc.ParseTimeout(); err != nil {
			return fmt.Errorf("%s: %w", role, err)
		}
	}
	for name, p := range c.Presets {
		if _, err := p.Dev.ParseTimeout(); err != nil {
			return fmt.Errorf("preset %q dev: %w", name, err)
		}
		if _, err := p.QA.ParseTimeout(); err != nil {
			return fmt.Errorf("preset %q qa: %w", name, err)
		}
	}
	return nil
}

// Resolve devolve as configurações efetivas de Dev e QA aplicando o preset
// informado (ou DefaultPreset se vazio).
func (c Config) Resolve(presetName string) (RoleConfig, RoleConfig, int, error) {
	dev := cloneRole(c.Dev)
	qa := cloneRole(c.QA)

	name := strings.TrimSpace(presetName)
	if name == "" {
		name = strings.TrimSpace(c.DefaultPreset)
	}
	if name != "" {
		preset, ok := c.Presets[name]
		if !ok {
			return RoleConfig{}, RoleConfig{}, 0, fmt.Errorf("config: preset %q não encontrado", name)
		}
		dev = mergeRole(dev, preset.Dev)
		qa = mergeRole(qa, preset.QA)
	}

	warnPct := c.QuotaWarnPct
	if warnPct <= 0 {
		warnPct = DefaultQuotaWarnPct
	}
	return dev, qa, warnPct, nil
}

func cloneRole(r RoleConfig) RoleConfig {
	out := r
	if r.Sandbox != nil {
		v := *r.Sandbox
		out.Sandbox = &v
	}
	out.Allow = append([]string(nil), r.Allow...)
	return out
}

func mergeRole(base, over RoleConfig) RoleConfig {
	out := cloneRole(base)
	if over.Agent != "" {
		out.Agent = over.Agent
	}
	if over.Model != "" {
		out.Model = over.Model
	}
	if over.Effort != "" {
		out.Effort = over.Effort
	}
	if over.FallbackModel != "" {
		out.FallbackModel = over.FallbackModel
	}
	if over.Mode != "" {
		out.Mode = over.Mode
	}
	if over.Sandbox != nil {
		v := *over.Sandbox
		out.Sandbox = &v
	}
	if over.Timeout != "" {
		out.Timeout = over.Timeout
	}
	if len(over.Allow) > 0 {
		out.Allow = appendUnique(out.Allow, over.Allow...)
	}
	return out
}

func appendUnique(base []string, extra ...string) []string {
	seen := make(map[string]bool, len(base)+len(extra))
	var out []string
	for _, s := range base {
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	for _, s := range extra {
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}
