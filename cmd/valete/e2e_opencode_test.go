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

// buildFakeOpenCode compila um binário "opencode" falso em mockDir.
// Simula tanto v2.x quanto v1.x via FAKE_OPENCODE_VERSION sem chamar modelo.
func buildFakeOpenCode(t *testing.T, mockDir string) {
	t.Helper()
	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "go.mod"), []byte("module fakeopencode\ngo 1.22\n"), 0o644); err != nil {
		t.Fatalf("WriteFile go.mod: %v", err)
	}
	if err := os.WriteFile(filepath.Join(src, "main.go"), []byte(fakeOpenCodeMainSrc), 0o644); err != nil {
		t.Fatalf("WriteFile main.go: %v", err)
	}
	build := exec.Command("go", "build", "-o", filepath.Join(mockDir, "opencode"), ".")
	build.Dir = src
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("compilar fake opencode: %v\n%s", err, out)
	}
}

func TestE2EOpenCodeAdapter(t *testing.T) {
	valeteBin, mockDir := buildE2EBinaries(t)
	buildFakeOpenCode(t, mockDir)
	env := func(version, scenario, stateDir string) []string {
		return []string{
			"PATH=" + mockDir + ":" + os.Getenv("PATH"),
			"HOME=" + t.TempDir(),
			"FAKE_OPENCODE_VERSION=" + version,
			"FAKE_OPENCODE_SCENARIO=" + scenario,
			"FAKE_OPENCODE_STATE=" + stateDir,
		}
	}

	t.Run("v2_dev_e_qa_opencode_aprovam", func(t *testing.T) {
		dir, stateDir := t.TempDir(), t.TempDir()
		out, errOut, code := runCLI(t, valeteBin, dir, env("opencode v2.4.5", "pass", stateDir),
			"run", "--dev", "opencode", "--qa", "opencode",
			"--dev-model", "opencode/deepseek-v4.1-flash-free",
			"--dev-effort", "high",
			"--goal", "criar hello.go")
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
		for _, want := range []string{"run", "--format json", "--standalone", "--model opencode/deepseek-v4.1-flash-free#high"} {
			if !strings.Contains(string(args), want) {
				t.Fatalf("args v2 sem %q:\n%s", want, args)
			}
		}
		if strings.Contains(string(args), "--variant") {
			t.Fatalf("v2 não deve passar --variant:\n%s", args)
		}
	})

	t.Run("v1_dev_e_qa_opencode_aprovam", func(t *testing.T) {
		dir, stateDir := t.TempDir(), t.TempDir()
		out, errOut, code := runCLI(t, valeteBin, dir, env("1.3.12", "pass", stateDir),
			"run", "--dev", "opencode", "--qa", "opencode",
			"--dev-model", "opencode/deepseek-v4.1-flash-free",
			"--dev-effort", "medium",
			"--goal", "criar hello.go")
		if code != 0 {
			t.Fatalf("code = %d, quer 0\nstdout: %s\nstderr: %s", code, out, errOut)
		}
		if !strings.Contains(out, "COMPLETED") {
			t.Fatalf("saída v1 inesperada:\n%s", out)
		}
		args, err := os.ReadFile(filepath.Join(stateDir, "args"))
		if err != nil {
			t.Fatalf("ler args gravados: %v", err)
		}
		for _, want := range []string{"run", "--format json", "--model opencode/deepseek-v4.1-flash-free", "--variant medium"} {
			if !strings.Contains(string(args), want) {
				t.Fatalf("args v1 sem %q:\n%s", want, args)
			}
		}
		if strings.Contains(string(args), "--standalone") {
			t.Fatalf("v1 não deve passar --standalone:\n%s", args)
		}
	})

	t.Run("permissao_negada_exit_3_e_resume_com_allow", func(t *testing.T) {
		dir, stateDir := t.TempDir(), t.TempDir()
		e := env("opencode v2.4.5", "deny_unless_allow", stateDir)

		_, errOut, code := runCLI(t, valeteBin, dir, e,
			"run", "--dev", "opencode", "--qa", "opencode", "--goal", "rodar tidy")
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
			"run", "--dev", "opencode", "--qa", "fake", "--goal", "x")
		if code != 3 || !strings.Contains(errOut, "opencode: binário não encontrado") {
			t.Fatalf("code = %d, quer 3 com binário ausente\nstderr: %s", code, errOut)
		}
	})
}

const fakeOpenCodeMainSrc = `package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "--version" {
		ver := os.Getenv("FAKE_OPENCODE_VERSION")
		if ver == "" {
			ver = "opencode v2.4.5"
		}
		fmt.Println(ver)
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "models" {
		fmt.Println("opencode/deepseek-v4.1-flash-free")
		return
	}

	var prompt, session string
	for i := 1; i < len(os.Args); i++ {
		switch os.Args[i] {
		case "--session", "-s":
			if i+1 < len(os.Args) {
				session = os.Args[i+1]
				i++
			}
		case "--":
			if i+1 < len(os.Args) {
				prompt = os.Args[i+1]
			}
		}
	}
	if stateDir := os.Getenv("FAKE_OPENCODE_STATE"); stateDir != "" {
		f, err := os.OpenFile(filepath.Join(stateDir, "args"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		if err == nil {
			fmt.Fprintln(f, strings.Join(os.Args[1:], " "))
			_ = f.Close()
		}
	}

	if session == "" {
		session = "ses_fake_dev"
		if strings.Contains(prompt, "report.md") {
			session = "ses_fake_qa"
		}
	}

	cfgEnv := os.Getenv("OPENCODE_CONFIG_CONTENT")
	scenario := os.Getenv("FAKE_OPENCODE_SCENARIO")
	if scenario == "deny_unless_allow" && !strings.Contains(cfgEnv, "go mod tidy") {
		fmt.Printf("{\"type\":\"step_start\",\"timestamp\":1000,\"sessionID\":%q}\n", session)
		fmt.Printf("{\"type\":\"tool_use\",\"timestamp\":1010,\"sessionID\":%q,\"part\":{\"partID\":\"p1\",\"tool\":\"shell\",\"state\":{\"status\":\"error\",\"input\":{\"command\":\"ls -la && go mod tidy\"},\"error\":\"This non-interactive run cannot ask the user for permission, so the request was rejected.\"}}}\n", session)
		fmt.Printf("{\"type\":\"step_finish\",\"timestamp\":1020,\"sessionID\":%q,\"part\":{\"reason\":\"stop\",\"tokens\":{\"input\":50,\"output\":5,\"reasoning\":0,\"cache\":{\"read\":0,\"write\":0}}}}\n", session)
		fmt.Fprintln(os.Stderr, "! permission requested: shell (ls -la && go mod tidy); auto-rejecting")
		return
	}

	if strings.Contains(prompt, "report.md") {
		if matches, _ := filepath.Glob(filepath.Join(".valete", "tasks", "*")); len(matches) > 0 {
			_ = os.WriteFile(filepath.Join(matches[len(matches)-1], "report.md"),
				[]byte("---\nstatus: passed\n---\nAprovado pelo QA opencode fake.\n"), 0o644)
		}
	}

	fmt.Printf("{\"type\":\"step_start\",\"timestamp\":1000,\"sessionID\":%q}\n", session)
	fmt.Printf("{\"type\":\"text\",\"timestamp\":1010,\"sessionID\":%q,\"part\":{\"id\":\"t1\",\"messageID\":\"m1\",\"text\":\"feito\"}}\n", session)
	fmt.Printf("{\"type\":\"step_finish\",\"timestamp\":1020,\"sessionID\":%q,\"part\":{\"reason\":\"stop\",\"tokens\":{\"input\":100,\"output\":10,\"reasoning\":0,\"cache\":{\"read\":20,\"write\":0}}}}\n", session)
}
`
