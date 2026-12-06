package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jangustavo/valete/internal/state"
)

// buildFakeClaude compila um binário "claude" falso em mockDir. Ele imita
// o stream-json do Claude Code e nunca chama modelo.
func buildFakeClaude(t *testing.T, mockDir string) {
	t.Helper()
	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "go.mod"), []byte("module fakeclaude\ngo 1.22\n"), 0o644); err != nil {
		t.Fatalf("WriteFile go.mod: %v", err)
	}
	if err := os.WriteFile(filepath.Join(src, "main.go"), []byte(fakeClaudeMainSrc), 0o644); err != nil {
		t.Fatalf("WriteFile main.go: %v", err)
	}
	build := exec.Command("go", "build", "-o", filepath.Join(mockDir, "claude"), ".")
	build.Dir = src
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("compilar fake claude: %v\n%s", err, out)
	}
}

func TestE2EClaudeAdapter(t *testing.T) {
	valeteBin, mockDir := buildE2EBinaries(t)
	buildFakeClaude(t, mockDir)
	env := func(scenario, stateDir string) []string {
		return []string{
			"PATH=" + mockDir + ":" + os.Getenv("PATH"),
			"HOME=" + t.TempDir(),
			"FAKE_CLAUDE_SCENARIO=" + scenario,
			"FAKE_CLAUDE_STATE=" + stateDir,
		}
	}

	t.Run("dev_e_qa_claude_aprovam_qa_sem_modelo", func(t *testing.T) {
		dir, stateDir := t.TempDir(), t.TempDir()
		out, errOut, code := runCLI(t, valeteBin, dir, env("pass", stateDir),
			"run", "--dev", "claude", "--qa", "claude", "--dev-model", "sonnet", "--goal", "criar hello.go")
		if code != 0 {
			t.Fatalf("code = %d, quer 0\nstdout: %s\nstderr: %s", code, out, errOut)
		}
		if !strings.Contains(out, "COMPLETED") || !strings.Contains(out, "[dev] feito") {
			t.Fatalf("saída inesperada:\n%s", out)
		}

		args, err := os.ReadFile(filepath.Join(stateDir, "args"))
		if err != nil {
			t.Fatalf("ler args gravados: %v", err)
		}
		for _, want := range []string{"--output-format stream-json", "--verbose", "--model sonnet",
			"--permission-mode acceptEdits", "Bash(go test *)"} {
			if !strings.Contains(string(args), want) {
				t.Fatalf("args do claude sem %q:\n%s", want, args)
			}
		}
		if strings.Contains(string(args), "--dangerously-skip-permissions") {
			t.Fatalf("skip-permissions não deveria estar ligado:\n%s", args)
		}
	})

	t.Run("permissao_negada_exit_3_e_resume_com_allow", func(t *testing.T) {
		dir, stateDir := t.TempDir(), t.TempDir()
		e := env("deny_unless_allow", stateDir)

		_, errOut, code := runCLI(t, valeteBin, dir, e,
			"run", "--dev", "claude", "--qa", "claude", "--goal", "rodar tidy")
		if code != 3 {
			t.Fatalf("code = %d, quer 3\nstderr: %s", code, errOut)
		}
		if !strings.Contains(errOut, "comando negado: ls -la && go mod tidy") ||
			!strings.Contains(errOut, `--allow "go mod tidy"`) || !strings.Contains(errOut, "valete resume") {
			t.Fatalf("stderr sem negação/dica de resume:\n%s", errOut)
		}

		tasks, err := state.NewFileStore(dir).List(context.Background())
		if err != nil || len(tasks) != 1 {
			t.Fatalf("tasks = %+v, err=%v", tasks, err)
		}
		out, resErr, code := runCLI(t, valeteBin, dir, e, "resume", tasks[0].ID, "--allow", "go mod tidy")
		if code != 0 || !strings.Contains(out, "COMPLETED") {
			t.Fatalf("resume code = %d\nstdout: %s\nstderr: %s", code, out, resErr)
		}
	})

	t.Run("sem_binario_exit_3", func(t *testing.T) {
		emptyBin := t.TempDir()
		e := []string{"PATH=" + emptyBin, "HOME=" + t.TempDir()}
		_, errOut, code := runCLI(t, valeteBin, t.TempDir(), e,
			"run", "--dev", "claude", "--qa", "fake", "--goal", "x")
		if code != 3 || !strings.Contains(errOut, "claude: binário não encontrado") {
			t.Fatalf("code = %d, quer 3 com binário ausente\nstderr: %s", code, errOut)
		}
	})
}

const fakeClaudeMainSrc = `package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	var prompt, tools, resume string
	for i := 1; i+1 < len(os.Args); i++ {
		switch os.Args[i] {
		case "-p":
			prompt = os.Args[i+1]
		case "--allowedTools":
			tools = os.Args[i+1]
		case "--resume":
			resume = os.Args[i+1]
		}
	}
	stateDir := os.Getenv("FAKE_CLAUDE_STATE")
	if stateDir != "" {
		f, _ := os.OpenFile(filepath.Join(stateDir, "args"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
		fmt.Fprintln(f, strings.Join(os.Args[1:], " "))
		f.Close()
	}

	session := "sess-claude-1"
	if resume != "" {
		session = resume
	}
	fmt.Printf("{\"type\":\"system\",\"subtype\":\"init\",\"session_id\":%q,\"model\":\"claude-fake\"}\n", session)

	if os.Getenv("FAKE_CLAUDE_SCENARIO") == "deny_unless_allow" && !strings.Contains(tools, "Bash(go mod tidy *)") {
		fmt.Printf("{\"type\":\"assistant\",\"message\":{\"id\":\"m1\",\"content\":[{\"type\":\"tool_use\",\"id\":\"t1\",\"name\":\"Bash\",\"input\":{\"command\":\"ls -la && go mod tidy\"}}]},\"session_id\":%q}\n", session)
		fmt.Printf("{\"type\":\"result\",\"subtype\":\"success\",\"is_error\":false,\"result\":\"não consegui\",\"session_id\":%q,\"permission_denials\":[{\"tool_name\":\"Bash\",\"tool_use_id\":\"t1\",\"tool_input\":{\"command\":\"ls -la && go mod tidy\"}}]}\n", session)
		return
	}

	if strings.Contains(prompt, "report.md") {
		const prefix = ".valete/tasks/"
		if idx := strings.Index(prompt, prefix); idx >= 0 {
			rest := prompt[idx+len(prefix):]
			if slash := strings.IndexByte(rest, '/'); slash > 0 {
				path := filepath.Join(".valete", "tasks", rest[:slash], "report.md")
				_ = os.MkdirAll(filepath.Dir(path), 0o755)
				_ = os.WriteFile(path, []byte("---\nstatus: passed\n---\n"), 0o644)
			}
		}
	}

	fmt.Printf("{\"type\":\"assistant\",\"message\":{\"id\":\"m2\",\"content\":[{\"type\":\"text\",\"text\":\"feito\"}],\"usage\":{\"input_tokens\":5,\"output_tokens\":2}},\"session_id\":%q}\n", session)
	fmt.Printf("{\"type\":\"result\",\"subtype\":\"success\",\"is_error\":false,\"result\":\"feito\",\"duration_ms\":10,\"session_id\":%q,\"usage\":{\"input_tokens\":5,\"output_tokens\":2,\"cache_read_input_tokens\":3}}\n", session)
}
`
