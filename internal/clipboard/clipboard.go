// Package clipboard copia texto para a área de transferência de forma
// multiplataforma: OSC 52 como primeira opção e fallback para wl-copy, xclip,
// xsel e pbcopy.
package clipboard

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// ErrUnavailable indica que nenhum mecanismo de clipboard está disponível.
var ErrUnavailable = errors.New("clipboard: nenhum mecanismo disponível")

// maxOSC52Bytes limita o payload enviado via OSC 52 (~74 KB bruto -> 100 KB base64)
// para evitar descarte silencioso por terminais com buffer limitado.
const maxOSC52Bytes = 74 * 1024

// Env descreve o ambiente de terminal e sessão gráfica.
type Env struct {
	GOOS           string
	WaylandDisplay string
	Display        string
	TMUX           string
	PreferNative   bool
	IsTTY          bool
	TTYWriter      io.Writer
}

// DefaultEnv detecta o ambiente atual do processo.
func DefaultEnv() Env {
	return Env{
		GOOS:           runtime.GOOS,
		WaylandDisplay: os.Getenv("WAYLAND_DISPLAY"),
		Display:        os.Getenv("DISPLAY"),
		TMUX:           os.Getenv("TMUX"),
		PreferNative:   strings.EqualFold(os.Getenv("VALETE_CLIPBOARD"), "native"),
		IsTTY:          isCharDevice(os.Stdout),
		TTYWriter:      os.Stdout,
	}
}

func isCharDevice(f *os.File) bool {
	if f == nil {
		return false
	}
	info, err := f.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0
}

// Runner abstrai busca e execução de binários externos de clipboard.
type Runner interface {
	LookPath(file string) (string, error)
	Run(ctx context.Context, name string, args []string, stdin string) error
}

// ExecRunner executa comandos reais do sistema.
type ExecRunner struct{}

// LookPath verifica se file existe no PATH.
func (ExecRunner) LookPath(file string) (string, error) {
	return exec.LookPath(file)
}

// Run executa name com stdin e descarta stdout/stderr para evitar travamento
// com daemons de clipboard (como wl-copy em Wayland).
func (ExecRunner) Run(ctx context.Context, name string, args []string, stdin string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdin = strings.NewReader(stdin)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

// Copier copia textos usando OSC 52 e ferramentas nativas como fallback.
type Copier struct {
	env    Env
	runner Runner
}

// New cria um Copier com Env e Runner explícitos.
func New(env Env, runner Runner) *Copier {
	if runner == nil {
		runner = ExecRunner{}
	}
	return &Copier{env: env, runner: runner}
}

// NewDefault cria um Copier configurado para o ambiente atual.
func NewDefault() *Copier {
	return New(DefaultEnv(), ExecRunner{})
}

type nativeTool struct {
	name string
	args []string
}

// Copy copia text para a área de transferência, devolvendo o método utilizado.
func (c *Copier) Copy(ctx context.Context, text string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", fmt.Errorf("clipboard: %w", err)
	}

	var errs []string
	tryOSC := func() (string, bool) {
		if !c.env.IsTTY || c.env.TTYWriter == nil {
			return "", false
		}
		if len(text) > maxOSC52Bytes {
			errs = append(errs, fmt.Sprintf("osc52: payload de %d bytes excede limite de %d bytes", len(text), maxOSC52Bytes))
			return "", false
		}
		if err := writeOSC52(c.env.TTYWriter, text, c.env.TMUX != ""); err != nil {
			errs = append(errs, fmt.Sprintf("osc52: %v", err))
			return "", false
		}
		return "osc52", true
	}

	tryNative := func() (string, bool) {
		for _, tool := range c.candidateTools() {
			if _, err := c.runner.LookPath(tool.name); err != nil {
				continue
			}
			if err := c.runner.Run(ctx, tool.name, tool.args, text); err != nil {
				errs = append(errs, err.Error())
				continue
			}
			return tool.name, true
		}
		return "", false
	}

	if c.env.PreferNative {
		if method, ok := tryNative(); ok {
			return method, nil
		}
		if method, ok := tryOSC(); ok {
			return method, nil
		}
	} else {
		if method, ok := tryOSC(); ok {
			return method, nil
		}
		if method, ok := tryNative(); ok {
			return method, nil
		}
	}

	if len(errs) > 0 {
		return "", fmt.Errorf("%w (%s)", ErrUnavailable, strings.Join(errs, "; "))
	}
	return "", ErrUnavailable
}

// AvailableTools lista os mecanismos detectados para diagnóstico (ex.: doctor).
func (c *Copier) AvailableTools() []string {
	var avail []string
	if c.env.IsTTY && c.env.TTYWriter != nil {
		avail = append(avail, "osc52")
	}
	for _, tool := range c.candidateTools() {
		if _, err := c.runner.LookPath(tool.name); err == nil {
			avail = append(avail, tool.name)
		}
	}
	return avail
}

func (c *Copier) candidateTools() []nativeTool {
	var tools []nativeTool
	if c.env.WaylandDisplay != "" {
		tools = append(tools, nativeTool{name: "wl-copy"})
	}
	if c.env.Display != "" {
		tools = append(tools,
			nativeTool{name: "xclip", args: []string{"-selection", "clipboard"}},
			nativeTool{name: "xsel", args: []string{"--clipboard", "--input"}},
		)
	}
	if c.env.GOOS == "darwin" {
		tools = append(tools, nativeTool{name: "pbcopy"})
	}
	return tools
}

func writeOSC52(w io.Writer, text string, inTmux bool) error {
	encoded := base64.StdEncoding.EncodeToString([]byte(text))
	seq := "\x1b]52;c;" + encoded + "\x07"
	if inTmux {
		seq = "\x1bPtmux;\x1b" + seq + "\x1b\\"
	}
	_, err := io.WriteString(w, seq)
	return err
}
