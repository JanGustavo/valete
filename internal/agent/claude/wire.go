package claude

import (
	"encoding/json"
	"math"
	"strings"
	"time"

	"github.com/jangustavo/valete/internal/agent"
)

// wireEvent é o envelope de uma linha do stream-json do Claude Code. Os
// campos de system, assistant, user, rate_limit_event e result convivem
// no mesmo objeto, distinguidos por Type/Subtype.
type wireEvent struct {
	Type      string `json:"type"`
	Subtype   string `json:"subtype"`
	SessionID string `json:"session_id"`

	// system/init
	Model string `json:"model"`

	// system/thinking_tokens: estimativa de tokens de raciocínio do turno.
	EstimatedTokensDelta int `json:"estimated_tokens_delta"`

	// system/permission_denied
	ToolName  string `json:"tool_name"`
	ToolUseID string `json:"tool_use_id"`

	// assistant / user
	Message *wireMessage `json:"message"`

	// rate_limit_event
	RateLimit *wireRateLimit `json:"rate_limit_info"`

	// result
	IsError           bool            `json:"is_error"`
	Result            string          `json:"result"`
	DurationMS        float64         `json:"duration_ms"`
	NumTurns          int             `json:"num_turns"`
	Usage             *wireUsage      `json:"usage"`
	PermissionDenials []wireDenial    `json:"permission_denials"`
	Errors            []string        `json:"errors"`
	TerminalReason    string          `json:"terminal_reason"`
	StartupFailure    string          `json:"startup_failure_reason"`
	APIErrorStatus    json.RawMessage `json:"api_error_status"`
}

// wireMessage é a mensagem de assistant (texto, thinking, tool_use) ou de
// user (tool_result).
type wireMessage struct {
	ID      string        `json:"id"`
	Model   string        `json:"model"`
	Content []wireContent `json:"content"`
	Usage   *wireUsage    `json:"usage"`
}

type wireContent struct {
	Type     string        `json:"type"`
	Text     string        `json:"text"`
	Thinking string        `json:"thinking"`
	ID       string        `json:"id"`
	Name     string        `json:"name"`
	Input    wireToolInput `json:"input"`
	IsError  bool          `json:"is_error"`
}

// wireToolInput traz os argumentos da ferramenta usados para descrevê-la
// (toolSummary) e para listar comandos negados.
type wireToolInput struct {
	Command     string `json:"command"`
	Description string `json:"description"`
	FilePath    string `json:"file_path"`
	Path        string `json:"path"`
	Pattern     string `json:"pattern"`
	Query       string `json:"query"`
	URL         string `json:"url"`
	Skill       string `json:"skill"`
}

// wireDenial é uma ação negada listada no result.
type wireDenial struct {
	ToolName  string        `json:"tool_name"`
	ToolUseID string        `json:"tool_use_id"`
	ToolInput wireToolInput `json:"tool_input"`
}

type wireUsage struct {
	InputTokens         int `json:"input_tokens"`
	OutputTokens        int `json:"output_tokens"`
	CacheCreationTokens int `json:"cache_creation_input_tokens"`
	CacheReadTokens     int `json:"cache_read_input_tokens"`
	OutputDetails       struct {
		ThinkingTokens int `json:"thinking_tokens"`
	} `json:"output_tokens_details"`
}

type wireRateLimit struct {
	UnifiedWindows map[string]wireWindow `json:"unifiedWindows"`
}

type wireWindow struct {
	Utilization float64 `json:"utilization"`
	ResetsAt    int64   `json:"resetsAt"`
}

// toUsage converte o usage do Claude Code. Input soma os tokens novos e os
// gravados em cache; CacheRead fica separado; Total soma tudo que o modelo
// processou (Input + CacheRead + Output).
func toUsage(u *wireUsage) *agent.Usage {
	if u == nil {
		return nil
	}
	input := u.InputTokens + u.CacheCreationTokens
	return &agent.Usage{
		Input:     input,
		Output:    u.OutputTokens,
		Thinking:  u.OutputDetails.ThinkingTokens,
		CacheRead: u.CacheReadTokens,
		Total:     input + u.CacheReadTokens + u.OutputTokens,
	}
}

// windowNames mapeia as janelas do rate limit para os rótulos do painel.
var windowNames = []struct{ key, label string }{
	{"five_hour", "5h"},
	{"seven_day", "weekly"},
}

// QuotaGroup é o grupo usado nas linhas de cota do Claude Code.
const QuotaGroup = "Claude Code"

// toQuota converte o rate_limit_event em linhas de cota.
func toQuota(rl *wireRateLimit) []agent.QuotaLine {
	if rl == nil {
		return nil
	}
	var lines []agent.QuotaLine
	for _, w := range windowNames {
		win, ok := rl.UnifiedWindows[w.key]
		if !ok {
			continue
		}
		line := agent.QuotaLine{
			Group:        QuotaGroup,
			Window:       w.label,
			RemainingPct: remainingPct(win.Utilization),
		}
		if win.ResetsAt > 0 {
			line.ResetsAt = time.Unix(win.ResetsAt, 0).UTC()
		}
		lines = append(lines, line)
	}
	return lines
}

func remainingPct(utilization float64) int {
	pct := int(math.Round((1 - utilization) * 100))
	return max(0, min(100, pct))
}

func fromMillis(ms float64) time.Duration {
	return time.Duration(ms * float64(time.Millisecond))
}

// apiStatus devolve api_error_status como texto ("" quando null).
func (ev *wireEvent) apiStatus() string {
	raw := strings.TrimSpace(string(ev.APIErrorStatus))
	if raw == "" || raw == "null" {
		return ""
	}
	return strings.Trim(raw, `"`)
}
