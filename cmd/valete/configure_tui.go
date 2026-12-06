package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/jangustavo/valete/internal/agent/agy"
	"github.com/jangustavo/valete/internal/agent/opencode"
	"github.com/jangustavo/valete/internal/config"
	"github.com/jangustavo/valete/internal/textedit"
)

type cfgStep int

const (
	stepProfileAction cfgStep = iota
	stepSelectExisting
	stepProfileName
	stepDevAgent
	stepDevModel
	stepDevEffort
	stepQAAgent
	stepQAModel
	stepQAEffort
	stepActivate
	stepConfirm
)

type cfgActionMode int

const (
	modeCreate cfgActionMode = iota
	modeSwitch
	modeEdit
)

type configureResult struct {
	ProfileName string
	Dev         config.RoleConfig
	QA          config.RoleConfig
	Activate    bool
	SwitchOnly  bool
	Confirmed   bool
}

type configureCatalogLoader func(context.Context) ([]agy.ModelInfo, []opencode.ModelInfo)

type configureCatalogLoadedMsg struct {
	agy      []agy.ModelInfo
	opencode []opencode.ModelInfo
}

type configureModel struct {
	ctx             context.Context
	step            cfgStep
	actionMode      cfgActionMode
	editingExisting bool
	existing        config.Config
	targetPath      string
	models          []agy.ModelInfo
	opencodeModels  []opencode.ModelInfo
	catalogLoader   configureCatalogLoader
	loadingCatalog  bool
	width           int
	height          int
	profileName     string
	devAgent        string
	devModel        string
	devEffort       string
	qaAgent         string
	qaModel         string
	qaEffort        string
	activate        bool
	switchOnly      bool
	confirmed       bool
	cancelled       bool

	textInput string
	textAfter int // runas depois do cursor em textInput
	filter    string
	cursor    int
	errMsg    string
}

func newConfigureModel(targetPath string, existing config.Config, models []agy.ModelInfo, ocModels ...[]opencode.ModelInfo) configureModel {
	suggested := suggestNextProfileName(existing)
	initialStep := stepProfileName
	if len(existing.Presets) > 0 {
		initialStep = stepProfileAction
	}
	var oc []opencode.ModelInfo
	if len(ocModels) > 0 {
		oc = ocModels[0]
	}
	return configureModel{
		step:           initialStep,
		actionMode:     modeCreate,
		existing:       existing,
		targetPath:     targetPath,
		models:         models,
		opencodeModels: oc,
		width:          92,
		height:         26,
		textInput:      suggested,
		devAgent:       "agy",
		qaAgent:        "agy",
		activate:       true,
		profileName:    suggested,
	}
}

func suggestNextProfileName(existing config.Config) string {
	for _, cand := range []string{"economico", "desempenho", "rapido", "revisao"} {
		if _, ok := existing.Presets[cand]; !ok {
			return cand
		}
	}
	for i := len(existing.Presets) + 1; ; i++ {
		cand := fmt.Sprintf("perfil-%d", i)
		if _, ok := existing.Presets[cand]; !ok {
			return cand
		}
	}
}

func (m configureModel) Init() tea.Cmd {
	if m.catalogLoader == nil || !m.loadingCatalog {
		return nil
	}
	loader := m.catalogLoader
	parentCtx := m.ctx
	if parentCtx == nil {
		parentCtx = context.Background()
	}
	return func() tea.Msg {
		qCtx, cancel := context.WithTimeout(parentCtx, 5*time.Second)
		defer cancel()
		agyModels, ocModels := loader(qCtx)
		return configureCatalogLoadedMsg{agy: agyModels, opencode: ocModels}
	}
}

func (m configureModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil
	case configureCatalogLoadedMsg:
		m.loadingCatalog = false
		m.models = msg.agy
		m.opencodeModels = msg.opencode
		if m.step == stepDevModel || m.step == stepQAModel {
			m.cursor = 0
		}
		return m, nil
	case tea.KeyMsg:
		m.errMsg = ""
		switch msg.String() {
		case "ctrl+c", "esc":
			m.cancelled = true
			return m, tea.Quit
		case "ctrl+b":
			m.prevStep()
			return m, nil
		}
		return m.handleStepKey(msg)
	}
	return m, nil
}

func (m configureModel) handleStepKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	switch m.step {
	case stepProfileAction:
		var quit bool
		m.handleListChoice(key, 3, func(idx int) {
			switch idx {
			case 0:
				m.actionMode = modeCreate
				m.editingExisting = false
				m.textInput = suggestNextProfileName(m.existing)
				m.step = stepProfileName
				m.cursor = 0
			case 1:
				m.actionMode = modeSwitch
				m.step = stepSelectExisting
				m.cursor = 0
			case 2:
				m.actionMode = modeEdit
				m.step = stepSelectExisting
				m.cursor = 0
			}
		})
		if quit {
			return m, tea.Quit
		}
	case stepSelectExisting:
		names := m.existing.PresetNames()
		var quit bool
		m.handleListChoice(key, len(names), func(idx int) {
			chosen := names[idx]
			m.profileName = chosen
			if m.actionMode == modeSwitch {
				m.switchOnly = true
				m.confirmed = true
				quit = true
				return
			}
			m.editingExisting = true
			p := m.existing.Presets[chosen]
			m.devAgent = firstNonEmpty(p.Dev.Agent, "agy")
			m.devModel = p.Dev.Model
			m.devEffort = p.Dev.Effort
			m.qaAgent = firstNonEmpty(p.QA.Agent, "agy")
			m.qaModel = p.QA.Model
			m.qaEffort = p.QA.Effort
			m.activate = m.existing.DefaultPreset == "" || m.existing.DefaultPreset == chosen
			m.step = stepDevAgent
			m.cursor = 0
		})
		if quit {
			return m, tea.Quit
		}
	case stepProfileName:
		switch key {
		case "enter":
			name := strings.TrimSpace(m.textInput)
			if name == "" {
				m.errMsg = "informe um nome para o perfil (ex.: economico, desempenho)"
				return m, nil
			}
			if strings.ContainsAny(name, `/\ `) {
				m.errMsg = "use apenas letras, números, '-' ou '_'"
				return m, nil
			}
			if !m.editingExisting {
				if _, exists := m.existing.Presets[name]; exists {
					m.errMsg = fmt.Sprintf("perfil %q já existe; escolha outro nome ou volte (Ctrl+B) para editar/ativar", name)
					return m, nil
				}
			}
			m.profileName = name
			m.step = stepDevAgent
			m.cursor = 0
		default:
			m.editText(msg)
		}
	case stepDevAgent, stepQAAgent:
		opts := agentChoices
		m.handleListChoice(key, len(opts), func(idx int) {
			if m.step == stepDevAgent {
				m.devAgent = opts[idx]
				if m.devAgent == "agy" || m.devAgent == "opencode" {
					m.step = stepDevModel
					m.filter, m.textInput, m.textAfter, m.cursor = "", m.devModel, 0, 0
				} else if m.devAgent == "claude" {
					// Usa o modelo padrão do CLI (ajustável via --dev-model) e pergunta o esforço.
					m.devModel = ""
					m.step = stepDevEffort
					m.cursor = 0
				} else {
					m.devModel, m.devEffort = "", ""
					m.step = stepQAAgent
					m.cursor = 0
				}
			} else {
				m.qaAgent = opts[idx]
				if m.qaAgent == "agy" || m.qaAgent == "opencode" {
					m.step = stepQAModel
					m.filter, m.textInput, m.textAfter, m.cursor = "", m.qaModel, 0, 0
				} else if m.qaAgent == "claude" {
					m.qaModel = ""
					m.step = stepQAEffort
					m.cursor = 0
				} else {
					m.qaModel, m.qaEffort = "", ""
					m.advanceToActivateOrConfirm()
				}
			}
		})
	case stepDevModel, stepQAModel:
		if m.loadingCatalog {
			return m, nil
		}
		isQA := m.step == stepQAModel
		items := m.modelOptions(isQA)
		if !m.hasModelCatalog(isQA) {
			switch key {
			case "enter":
				val := strings.TrimSpace(m.textInput)
				if val == "" && m.modelAgent(isQA) == "agy" {
					m.errMsg = "informe o ID do modelo (ex.: gemini-4-hydrogen-low)"
					return m, nil
				}
				m.applyModelChoice(val)
			default:
				m.editText(msg)
			}
			return m, nil
		}
		switch key {
		case "up", "k":
			if m.cursor > 0 {
				m.cursor--
			}
		case "down", "j":
			if m.cursor+1 < len(items) {
				m.cursor++
			}
		case "backspace":
			m.filter = trimLastRune(m.filter)
			m.cursor = 0
		case "enter":
			if len(items) == 0 {
				m.errMsg = "nenhum modelo corresponde ao filtro"
				return m, nil
			}
			m.applyModelChoice(items[m.cursor].id)
		default:
			if len(msg.Runes) > 0 && msg.Type == tea.KeyRunes {
				m.filter += string(msg.Runes)
				m.cursor = 0
			}
		}
	case stepDevEffort, stepQAEffort:
		efforts := []string{"", "low", "medium", "high", "xhigh", "max"}
		m.handleListChoice(key, len(efforts), func(idx int) {
			if m.step == stepDevEffort {
				m.devEffort = efforts[idx]
				m.step = stepQAAgent
				m.cursor = 0
			} else {
				m.qaEffort = efforts[idx]
				m.advanceToActivateOrConfirm()
			}
		})
	case stepActivate:
		m.handleListChoice(key, 2, func(idx int) {
			m.activate = idx == 0
			m.step = stepConfirm
		})
	case stepConfirm:
		switch key {
		case "enter", "s", "y":
			m.confirmed = true
			return m, tea.Quit
		case "left", "n":
			m.prevStep()
		}
	}
	return m, nil
}

func (m *configureModel) handleListChoice(key string, total int, onSelect func(int)) {
	switch key {
	case "up", "k":
		if m.cursor > 0 {
			m.cursor--
		}
	case "down", "j":
		if m.cursor+1 < total {
			m.cursor++
		}
	case "enter":
		onSelect(m.cursor)
	}
}

func (m *configureModel) applyModelChoice(id string) {
	if id == "__default__" {
		id = ""
	}
	if m.step == stepDevModel {
		m.devModel = id
		if m.devAgent == "agy" && agy.ModelEffort(m.devModel) != "" {
			m.devEffort = ""
			m.step = stepQAAgent
		} else {
			m.step = stepDevEffort
		}
		m.cursor = 0
		return
	}
	if id == "__same__" {
		m.qaModel = m.devModel
	} else {
		m.qaModel = id
	}
	if m.qaAgent == "agy" && agy.ModelEffort(m.qaModel) != "" {
		m.qaEffort = ""
		m.advanceToActivateOrConfirm()
	} else {
		m.step = stepQAEffort
	}
	m.cursor = 0
}

func (m *configureModel) advanceToActivateOrConfirm() {
	if m.profileName != "" {
		m.step = stepActivate
		m.cursor = 0
		return
	}
	m.step = stepConfirm
}

// agentChoices são os agentes oferecidos no assistente; fake fica no
// índice 1 e claude no índice 2 para manter a ordem histórica.
var agentChoices = []string{"agy", "fake", "claude", "opencode"}

func stepBackFromRole(agent, model string, modelStep, effortStep, agentStep cfgStep) cfgStep {
	if agent == "claude" || agent == "opencode" {
		return effortStep
	}
	if agent != "agy" {
		return agentStep
	}
	if agy.ModelEffort(model) != "" {
		return modelStep
	}
	return effortStep
}

func (m *configureModel) prevStep() {
	m.cursor = 0
	switch m.step {
	case stepSelectExisting:
		m.step = stepProfileAction
	case stepProfileName:
		if len(m.existing.Presets) > 0 {
			m.step = stepProfileAction
		}
	case stepDevAgent:
		if m.editingExisting {
			m.step = stepSelectExisting
		} else {
			m.step = stepProfileName
			m.textInput = m.profileName
		}
	case stepDevModel:
		m.step = stepDevAgent
	case stepDevEffort:
		m.step = stepDevModel
		if m.devAgent == "claude" {
			m.step = stepDevAgent
		}
	case stepQAAgent:
		m.step = stepBackFromRole(m.devAgent, m.devModel, stepDevModel, stepDevEffort, stepDevAgent)
	case stepQAModel:
		m.step = stepQAAgent
	case stepQAEffort:
		m.step = stepQAModel
		if m.qaAgent == "claude" {
			m.step = stepQAAgent
		}
	case stepActivate:
		m.step = stepBackFromRole(m.qaAgent, m.qaModel, stepQAModel, stepQAEffort, stepQAAgent)
	case stepConfirm:
		if m.profileName != "" {
			m.step = stepActivate
		} else {
			m.step = stepBackFromRole(m.qaAgent, m.qaModel, stepQAModel, stepQAEffort, stepQAAgent)
		}
	}
}

type modelChoice struct {
	id    string
	label string
}

func (m configureModel) modelAgent(isQA bool) string {
	if isQA {
		return m.qaAgent
	}
	return m.devAgent
}

func (m configureModel) hasModelCatalog(isQA bool) bool {
	if m.modelAgent(isQA) == "opencode" {
		return len(m.opencodeModels) > 0
	}
	return len(m.models) > 0
}

func (m configureModel) modelOptions(includeSameAsDev bool) []modelChoice {
	q := strings.ToLower(strings.TrimSpace(m.filter))
	var out []modelChoice
	if m.modelAgent(includeSameAsDev) == "opencode" {
		if q == "" || strings.Contains("padrao padrão default opencode", q) {
			out = append(out, modelChoice{
				id:    "__default__",
				label: "(padrão do opencode.json)",
			})
		}
		if includeSameAsDev && m.devAgent == "opencode" && m.devModel != "" && (q == "" || strings.Contains("mesmo", q)) {
			out = append(out, modelChoice{
				id:    "__same__",
				label: fmt.Sprintf("Usar o mesmo do Dev (%s)", m.devModel),
			})
		}
		for _, item := range m.opencodeModels {
			text := strings.ToLower(item.ID + " " + item.Provider + " " + item.Name)
			if q != "" && !strings.Contains(text, q) {
				continue
			}
			out = append(out, modelChoice{id: item.ID, label: item.ID})
		}
		return out
	}

	if includeSameAsDev && m.devAgent == "agy" && m.devModel != "" && (q == "" || strings.Contains("mesmo", q)) {
		out = append(out, modelChoice{
			id:    "__same__",
			label: fmt.Sprintf("Usar o mesmo do Dev (%s)", m.devModel),
		})
	}
	for _, item := range m.models {
		text := strings.ToLower(item.ID + " " + item.Name)
		if q != "" && !strings.Contains(text, q) {
			continue
		}
		label := item.ID
		if item.Name != "" {
			label = fmt.Sprintf("%s  (%s)", item.ID, item.Name)
		}
		out = append(out, modelChoice{id: item.ID, label: label})
	}
	return out
}

func (m configureModel) result() configureResult {
	return configureResult{
		ProfileName: m.profileName,
		Dev: config.RoleConfig{
			Agent:  m.devAgent,
			Model:  m.devModel,
			Effort: m.devEffort,
		},
		QA: config.RoleConfig{
			Agent:  m.qaAgent,
			Model:  m.qaModel,
			Effort: m.qaEffort,
		},
		Activate:   m.activate,
		SwitchOnly: m.switchOnly,
		Confirmed:  m.confirmed,
	}
}

func trimLastRune(s string) string {
	r := []rune(s)
	if len(r) == 0 {
		return ""
	}
	return string(r[:len(r)-1])
}

func runConfigureWizard(ctx context.Context, targetPath string, existing config.Config, models []agy.ModelInfo, ocModels ...[]opencode.ModelInfo) (configureResult, error) {
	return runConfigureProgram(ctx, newConfigureModel(targetPath, existing, models, ocModels...))
}

func runConfigureWizardAsync(ctx context.Context, targetPath string, existing config.Config, loader configureCatalogLoader) (configureResult, error) {
	m := newConfigureModel(targetPath, existing, nil)
	m.ctx = ctx
	m.catalogLoader = loader
	m.loadingCatalog = loader != nil
	return runConfigureProgram(ctx, m)
}

func runConfigureProgram(ctx context.Context, initial configureModel) (configureResult, error) {
	p := tea.NewProgram(initial, tea.WithContext(ctx), tea.WithAltScreen())
	final, err := p.Run()
	if err != nil {
		return configureResult{}, fmt.Errorf("configure: executar assistente: %w", err)
	}
	model, ok := final.(configureModel)
	if !ok || model.cancelled {
		return configureResult{}, nil
	}
	return model.result(), nil
}

// editText aplica a tecla ao campo de linha única (nome do perfil, ID do
// modelo) com cursor, Home/End e atalhos de palavra.
func (m *configureModel) editText(msg tea.KeyMsg) {
	f := textedit.Field{Text: m.textInput, After: m.textAfter}
	f.Apply(msg, false)
	m.textInput, m.textAfter = f.Text, f.After
}
