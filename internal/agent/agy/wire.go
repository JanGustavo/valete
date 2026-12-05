package agy

import (
	"fmt"
	"time"

	"github.com/jangustavo/valete/internal/agent"
)

func toUsage(u *wireUsage) *agent.Usage {
	if u == nil {
		return nil
	}
	return &agent.Usage{
		Input:     u.InputTokens,
		Output:    u.OutputTokens,
		Thinking:  u.ThinkingTokens,
		CacheRead: u.CacheReadTokens,
		Total:     u.TotalTokens,
	}
}

func fromSeconds(v float64) time.Duration {
	return time.Duration(v * float64(time.Second))
}

func formatTimeout(d time.Duration) string {
	if d > 0 && d%time.Minute == 0 {
		return fmt.Sprintf("%dm", int(d/time.Minute))
	}
	return d.String()
}

// wireEvent é o envelope NDJSON do agy.
type wireEvent struct {
	Event          string          `json:"event"`
	ConversationID string          `json:"conversation_id"`
	Init           *wireInit       `json:"init"`
	StepUpdate     *wireStepUpdate `json:"step_update"`
	Result         *wireResult     `json:"result"`
}

type wireInit struct {
	ConversationID string `json:"conversation_id"`
	Model          string `json:"model"`
	Cwd            string `json:"cwd"`
}

type wireStepUpdate struct {
	ConversationID  string        `json:"conversation_id"`
	StepIndex       int           `json:"step_index"`
	State           string        `json:"state"`
	StepType        string        `json:"step_type"`
	TextDelta       string        `json:"text_delta"`
	DurationSeconds float64       `json:"duration_seconds"`
	Usage           *wireUsage    `json:"usage"`
	ToolName        string        `json:"tool_name"`
	ToolInfo        *wireToolInfo `json:"tool_info"`
}

// wireToolInfo detalha a chamada de ferramenta de um step.
type wireToolInfo struct {
	Name       string             `json:"name"`
	Parameters wireToolParameters `json:"parameters"`
	Output     string             `json:"output"`
	Error      *wireToolError     `json:"error"`
}

// wireToolParameters traz os argumentos da ferramenta; só o comando interessa.
type wireToolParameters struct {
	CommandLine string `json:"CommandLine"`
}

// wireToolError descreve a falha da ferramenta (ex.: permissão negada).
type wireToolError struct {
	Type    string `json:"type"`
	Message string `json:"message"`
}

type wireResult struct {
	ConversationID  string             `json:"conversation_id"`
	Status          string             `json:"status"`
	Response        string             `json:"response"`
	DurationSeconds float64            `json:"duration_seconds"`
	NumTurns        int                `json:"num_turns"`
	Usage           *wireUsage         `json:"usage"`
	FinishedReason  string             `json:"finished_reason"`
	Error           string             `json:"error"`
	DeniedActions   []wireDeniedAction `json:"denied_actions"`
}

// wireDeniedAction é uma ação negada pelo modo headless.
type wireDeniedAction struct {
	Action      string `json:"action"`
	DisplayName string `json:"display_name"`
}

type wireUsage struct {
	InputTokens     int `json:"input_tokens"`
	OutputTokens    int `json:"output_tokens"`
	ThinkingTokens  int `json:"thinking_tokens"`
	CacheReadTokens int `json:"cache_read_tokens"`
	TotalTokens     int `json:"total_tokens"`
}
