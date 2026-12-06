package opencode

import (
	"strings"
	"time"

	"github.com/jangustavo/valete/internal/agent"
)

// wireEvent é o envelope de uma linha NDJSON emitida por `opencode run --format json`
// tanto no v1.x quanto no v2.x.
type wireEvent struct {
	Type         string     `json:"type"`
	Timestamp    int64      `json:"timestamp"`
	SessionID    string     `json:"sessionID"`
	SessionIDAlt string     `json:"session_id"`
	Part         *wirePart  `json:"part"`
	Error        *wireError `json:"error"`
}

func (ev *wireEvent) session() string {
	if ev.SessionID != "" {
		return ev.SessionID
	}
	if ev.SessionIDAlt != "" {
		return ev.SessionIDAlt
	}
	if ev.Part != nil && ev.Part.SessionID != "" {
		return ev.Part.SessionID
	}
	return ""
}

// wirePart representa o payload de step_start, text, reasoning, tool_use e step_finish.
type wirePart struct {
	ID        string         `json:"id"`
	PartID    string         `json:"partID"` // v2 usa partID em tool_use
	SessionID string         `json:"sessionID"`
	MessageID string         `json:"messageID"`
	Type      string         `json:"type"`
	Text      string         `json:"text"`
	Tool      string         `json:"tool"`
	Reason    string         `json:"reason"`
	Cost      float64        `json:"cost"`
	Tokens    *wireTokens    `json:"tokens"`
	State     *wireToolState `json:"state"`
	Time      *wireTime      `json:"time"`
}

func (p *wirePart) uniqueID() string {
	if p == nil {
		return ""
	}
	if p.PartID != "" {
		return p.PartID
	}
	return p.ID
}

type wireToolState struct {
	Status string        `json:"status"`
	Input  wireToolInput `json:"input"`
	Output string        `json:"output"`
	Title  string        `json:"title"`
	Error  string        `json:"error"`
	Time   *wireTime     `json:"time"`
}

// wireToolInput cobre os campos de entrada das ferramentas do OpenCode v1 e v2.
type wireToolInput struct {
	Command     string `json:"command"`
	Description string `json:"description"`
	Path        string `json:"path"`     // v2 (read, write, edit, glob)
	FilePath    string `json:"filePath"` // v1 (read, write, edit)
	FilePathAlt string `json:"file_path"`
	Pattern     string `json:"pattern"`
	Query       string `json:"query"`
	URL         string `json:"url"`
	Code        string `json:"code"`
}

type wireTime struct {
	Start int64 `json:"start"`
	End   int64 `json:"end"`
}

type wireTokens struct {
	Input     int `json:"input"`
	Output    int `json:"output"`
	Reasoning int `json:"reasoning"`
	Cache     struct {
		Read  int `json:"read"`
		Write int `json:"write"`
	} `json:"cache"`
}

// wireError acomoda o objeto `error` tanto do v2 (type/message/status/retryAfterMs)
// quanto do v1 (name/data.message/data.statusCode).
type wireError struct {
	Type         string `json:"type"`
	Name         string `json:"name"`
	Message      string `json:"message"`
	Status       int    `json:"status"`
	RetryAfterMS int64  `json:"retryAfterMs"`
	Data         *struct {
		Message    string `json:"message"`
		StatusCode int    `json:"statusCode"`
	} `json:"data"`
}

func (e *wireError) code() string {
	if e == nil {
		return ""
	}
	if e.Type != "" {
		return e.Type
	}
	return e.Name
}

func (e *wireError) msg() string {
	if e == nil {
		return ""
	}
	if strings.TrimSpace(e.Message) != "" {
		return strings.TrimSpace(e.Message)
	}
	if e.Data != nil && strings.TrimSpace(e.Data.Message) != "" {
		return strings.TrimSpace(e.Data.Message)
	}
	return e.code()
}

func (e *wireError) statusCode() int {
	if e == nil {
		return 0
	}
	if e.Status != 0 {
		return e.Status
	}
	if e.Data != nil {
		return e.Data.StatusCode
	}
	return 0
}

// toUsage converte o bloco tokens de um step_finish para agent.Usage.
// Input soma tokens de entrada novos e cache write; CacheRead fica separado.
func toUsage(t *wireTokens) *agent.Usage {
	if t == nil {
		return nil
	}
	input := t.Input + t.Cache.Write
	return &agent.Usage{
		Input:     input,
		Output:    t.Output,
		Thinking:  t.Reasoning,
		CacheRead: t.Cache.Read,
		Total:     input + t.Cache.Read + t.Output + t.Reasoning,
	}
}

func addUsage(dst *agent.Usage, src *agent.Usage) {
	if dst == nil || src == nil {
		return
	}
	dst.Input += src.Input
	dst.Output += src.Output
	dst.Thinking += src.Thinking
	dst.CacheRead += src.CacheRead
	dst.Total += src.Total
}

func durationFromTimestamps(startMS, endMS int64) time.Duration {
	if startMS <= 0 || endMS < startMS {
		return 0
	}
	return time.Duration(endMS-startMS) * time.Millisecond
}
