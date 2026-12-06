package main

import (
	"context"
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/jangustavo/valete/internal/agent/agy"
	"github.com/jangustavo/valete/internal/config"
)

type cfgStep int

const (
	stepProfileName cfgStep = iota
	stepDevAgent
	stepDevModel
	stepDevEffort
	stepQAAgent
	stepQAModel
	stepQAEffort
	stepActivate
	stepConfirm
)

type configureResult struct {
	ProfileName string
	Dev         config.RoleConfig
	QA          config.RoleConfig
	Activate    bool
	Confirmed   bool
}

type configureModel struct {
	step        cfgStep
	targetPath  string
	models      []agy.ModelInfo
	width       int
	height      int
	profileName string
	devAgent    string
	devModel    string
	devEffort   string
	qaAgent     string
	qaModel     string
	qaEffort    string
	activate    bool
	confirmed   bool
	cancelled   bool

	textInput string
	filter    string
	cursor    int
	errMsg    string
}

func newConfigureModel(targetPath string, existing config.Config, models []agy.ModelInfo) configureModel {
	suggested := "economico"
	if _, exists := existing.Presets["economico"]; exists {
		suggested = "desempenho"
	}
	if _, exists := existing.Presets[suggested]; exists {
		suggested = ""
	}
	return configureModel{
		step:        stepProfileName,
		targetPath:  targetPath,
		models:      models,
		width:       92,
		height:      26,
		textInput:   suggested,
		devAgent:    "agy",
		qaAgent:     "agy",
		activate:    true,
		profileName: suggested,
	}
}

func (m configureModel) Init() tea.Cmd { return nil }

func (m configureModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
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
	case stepProfileName:
		switch key {
		case "enter":
			name := strings.TrimSpace(m.textInput)
			if strings.ContainsAny(name, `/\ `) {
				m.errMsg = "use apenas letras, números, '-' ou '_'"
				return m, nil
			}
			m.profileName = name
			m.step = stepDevAgent
			m.cursor = 0
		case "backspace":
			m.textInput = trimLastRune(m.textInput)
		default:
			if len(msg.Runes) > 0 && msg.Type == tea.KeyRunes {
				m.textInput += string(msg.Runes)
			}
		}
	case stepDevAgent, stepQAAgent:
		opts := agentChoices
		m.handleListChoice(key, len(opts), func(idx int) {
			if m.step == stepDevAgent {
				m.devAgent = opts[idx]
				if m.devAgent == "agy" {
					m.step = stepDevModel
					m.filter, m.textInput, m.cursor = "", m.devModel, 0
				} else if m.devAgent == "claude" {
					// Sem catálogo local: usa o modelo padrão e pergunta o esforço.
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
				if m.qaAgent == "agy" {
					m.step = stepQAModel
					m.filter, m.textInput, m.cursor = "", "", 0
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
		items := m.modelOptions(m.step == stepQAModel)
		if len(m.models) == 0 {
			switch key {
			case "enter":
				val := strings.TrimSpace(m.textInput)
				if val == "" {
					m.errMsg = "informe o ID do modelo (ex.: gemini-4-hydrogen-low)"
					return m, nil
				}
				m.applyModelChoice(val)
			case "backspace":
				m.textInput = trimLastRune(m.textInput)
			default:
				if len(msg.Runes) > 0 && msg.Type == tea.KeyRunes {
					m.textInput += string(msg.Runes)
				}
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
	if m.step == stepDevModel {
		m.devModel = id
		if agy.ModelEffort(m.devModel) != "" {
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
	if agy.ModelEffort(m.qaModel) != "" {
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
// índice 1 para manter a ordem histórica.
var agentChoices = []string{"agy", "fake", "claude"}

func stepBackFromRole(agent, model string, modelStep, effortStep, agentStep cfgStep) cfgStep {
	if agent == "claude" {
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
	case stepDevAgent:
		m.step = stepProfileName
		m.textInput = m.profileName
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

func (m configureModel) modelOptions(includeSameAsDev bool) []modelChoice {
	q := strings.ToLower(strings.TrimSpace(m.filter))
	var out []modelChoice
	if includeSameAsDev && m.devModel != "" && (q == "" || strings.Contains("mesmo", q)) {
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
		Activate:  m.activate,
		Confirmed: m.confirmed,
	}
}

func trimLastRune(s string) string {
	r := []rune(s)
	if len(r) == 0 {
		return ""
	}
	return string(r[:len(r)-1])
}

func runConfigureWizard(ctx context.Context, targetPath string, existing config.Config, models []agy.ModelInfo) (configureResult, error) {
	p := tea.NewProgram(newConfigureModel(targetPath, existing, models), tea.WithContext(ctx), tea.WithAltScreen())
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
