package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// DefaultPath devolve o caminho padrão .valete/config.json sob dir.
func DefaultPath(dir string) string {
	return filepath.Join(dir, ".valete", "config.json")
}

// Save valida e grava cfg atomicamente no caminho informado.
func Save(path string, cfg Config) error {
	if strings.TrimSpace(path) == "" {
		return fmt.Errorf("config: salvar: caminho vazio")
	}
	if cfg.QuotaWarnPct == 0 {
		cfg.QuotaWarnPct = DefaultQuotaWarnPct
	}
	if err := cfg.validate(); err != nil {
		return fmt.Errorf("config: salvar %s: %w", path, err)
	}

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("config: criar diretório %s: %w", dir, err)
	}

	raw, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("config: codificar %s: %w", path, err)
	}
	raw = append(raw, '\n')

	tmp, err := os.CreateTemp(dir, "config-*.tmp")
	if err != nil {
		return fmt.Errorf("config: criar temporário em %s: %w", dir, err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)

	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return fmt.Errorf("config: escrever temporário: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("config: sincronizar temporário: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("config: fechar temporário: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("config: renomear temporário: %w", err)
	}
	return nil
}

// SetPreset cria ou atualiza um perfil nomeado e, se activate for true,
// define-o como perfil padrão ativo.
func (c *Config) SetPreset(name string, preset Preset, activate bool) error {
	name = strings.TrimSpace(name)
	if err := validateProfileName(name); err != nil {
		return err
	}
	if c.Presets == nil {
		c.Presets = make(map[string]Preset)
	}
	c.Presets[name] = preset
	if activate {
		c.DefaultPreset = name
	}
	return c.validate()
}

// UsePreset ativa um perfil já salvo como default_preset.
func (c *Config) UsePreset(name string) error {
	name = strings.TrimSpace(name)
	if err := validateProfileName(name); err != nil {
		return err
	}
	if _, ok := c.Presets[name]; !ok {
		return fmt.Errorf("config: perfil %q não encontrado (disponíveis: %s)", name, formatAvailableProfiles(c.PresetNames()))
	}
	c.DefaultPreset = name
	return nil
}

// DeletePreset remove um perfil salvo e limpa default_preset se era o ativo.
func (c *Config) DeletePreset(name string) error {
	name = strings.TrimSpace(name)
	if err := validateProfileName(name); err != nil {
		return err
	}
	if _, ok := c.Presets[name]; !ok {
		return fmt.Errorf("config: perfil %q não encontrado (disponíveis: %s)", name, formatAvailableProfiles(c.PresetNames()))
	}
	delete(c.Presets, name)
	if c.DefaultPreset == name {
		c.DefaultPreset = ""
	}
	return nil
}

// PresetNames devolve os nomes dos perfis salvos em ordem alfabética.
func (c Config) PresetNames() []string {
	if len(c.Presets) == 0 {
		return nil
	}
	names := make([]string, 0, len(c.Presets))
	for name := range c.Presets {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func validateProfileName(name string) error {
	if name == "" {
		return fmt.Errorf("config: nome do perfil não pode ser vazio")
	}
	if strings.ContainsAny(name, `/\ `) {
		return fmt.Errorf("config: nome de perfil inválido %q (evite espaços e barras)", name)
	}
	return nil
}

func formatAvailableProfiles(names []string) string {
	if len(names) == 0 {
		return "nenhum"
	}
	return strings.Join(names, ", ")
}
