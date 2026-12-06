package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jangustavo/valete/internal/state"
)

func buildE2EBinaries(t *testing.T) (valeteBin string, mockDir string) {
	t.Helper()
	binDir := t.TempDir()
	valeteBin = filepath.Join(binDir, "valete")

	build := exec.Command("go", "build", "-o", valeteBin, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("compilar valete: %v\n%s", err, out)
	}

	mockDir = filepath.Join(binDir, "mockbin")
	if err := os.MkdirAll(mockDir, 0o755); err != nil {
		t.Fatalf("MkdirAll mockbin: %v", err)
	}
	agySrcDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(agySrcDir, "go.mod"), []byte("module fakeagy\ngo 1.22\n"), 0o644); err != nil {
		t.Fatalf("WriteFile go.mod: %v", err)
	}
	if err := os.WriteFile(filepath.Join(agySrcDir, "main.go"), []byte(fakeAgyMainSrc), 0o644); err != nil {
		t.Fatalf("WriteFile main.go: %v", err)
	}
	buildAgy := exec.Command("go", "build", "-o", filepath.Join(mockDir, "agy"), ".")
	buildAgy.Dir = agySrcDir
	if out, err := buildAgy.CombinedOutput(); err != nil {
		t.Fatalf("compilar fake agy: %v\n%s", err, out)
	}
	return valeteBin, mockDir
}

func runCLI(t *testing.T, bin, dir string, env []string, args ...string) (string, string, int) {
	t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Dir = dir
	if env == nil {
		env = os.Environ()
	}
	// O binário real nunca abre notificação de desktop nos testes.
	cmd.Env = append(env, "VALETE_NO_NOTIFY=1")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if err == nil {
		return stdout.String(), stderr.String(), 0
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return stdout.String(), stderr.String(), exitErr.ExitCode()
	}
	t.Fatalf("executar %v: %v", args, err)
	return "", "", -1
}

func initTempGitRepo(t *testing.T, dir string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git não disponível")
	}
	for _, args := range [][]string{
		{"init"},
		{"config", "user.email", "e2e@example.com"},
		{"config", "user.name", "E2E"},
	} {
		c := exec.Command("git", args...)
		c.Dir = dir
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	for _, args := range [][]string{{"add", "main.go"}, {"commit", "-m", "init"}} {
		c := exec.Command("git", args...)
		c.Dir = dir
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
}

func TestE2EBinaryFlowsAndExitCodes(t *testing.T) {
	valeteBin, mockDir := buildE2EBinaries(t)
	baseEnv := func(scenarioDir string) []string {
		return []string{
			"PATH=" + mockDir + ":" + os.Getenv("PATH"),
			"HOME=" + t.TempDir(),
			"FAKE_AGY_STATE=" + scenarioDir,
			"VALETE_NO_NOTIFY=1", // o binário real nunca abre notificação nos testes
		}
	}

	t.Run("aprova_primeira_json_e_nodiff", func(t *testing.T) {
		dir := t.TempDir()
		initTempGitRepo(t, dir)
		if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n// dirty\n"), 0o644); err != nil {
			t.Fatalf("WriteFile: %v", err)
		}

		out, errOut, code := runCLI(t, valeteBin, dir, nil, "run", "--goal", "parser", "--json", "--no-diff")
		if code != 0 {
			t.Fatalf("code = %d, quer 0\nstdout: %s\nstderr: %s", code, out, errOut)
		}
		if !strings.Contains(out, `"type":"summary"`) || !strings.Contains(out, `"status":"COMPLETED"`) {
			t.Fatalf("NDJSON sem summary COMPLETED:\n%s", out)
		}

		tasks, err := state.NewFileStore(dir).List(context.Background())
		if err != nil || len(tasks) != 1 {
			t.Fatalf("tasks = %+v, err=%v", tasks, err)
		}
		brief, err := os.ReadFile(filepath.Join(dir, ".valete", "tasks", tasks[0].ID, "brief.md"))
		if err != nil {
			t.Fatalf("ReadFile brief: %v", err)
		}
		if strings.Contains(string(brief), "Mudanças detectadas") {
			t.Fatalf("brief com --no-diff incluiu diff:\n%s", brief)
		}
	})

	t.Run("reprova_depois_aprova_via_mock_agy", func(t *testing.T) {
		dir := t.TempDir()
		env := append(baseEnv(t.TempDir()), "FAKE_AGY_SCENARIO=fail_then_pass")

		out, errOut, code := runCLI(t, valeteBin, dir, env,
			"run", "--dev", "agy", "--qa", "agy",
			"--dev-model", "gemini-4-hydrogen-low", "--qa-model", "gemini-4-hydrogen-low",
			"--goal", "corrigir", "--max-attempts", "3")
		if code != 0 {
			t.Fatalf("code = %d, quer 0\nstdout: %s\nstderr: %s", code, out, errOut)
		}
		if !strings.Contains(out, "tentativa 2") || !strings.Contains(out, "COMPLETED") {
			t.Fatalf("esperava tentativa 2 e COMPLETED:\n%s", out)
		}
	})

	t.Run("esgota_tentativas_exit_1", func(t *testing.T) {
		dir := t.TempDir()
		env := append(baseEnv(t.TempDir()), "FAKE_AGY_SCENARIO=always_fail")

		_, errOut, code := runCLI(t, valeteBin, dir, env,
			"run", "--dev", "agy", "--qa", "agy",
			"--dev-model", "gemini-4-hydrogen-low", "--qa-model", "gemini-4-hydrogen-low",
			"--goal", "falhar", "--max-attempts", "2")
		if code != 1 {
			t.Fatalf("code = %d, quer 1\nstderr: %s", code, errOut)
		}
		if !strings.Contains(errOut, "2 tentativas esgotadas") || !strings.Contains(errOut, "valete resume") {
			t.Fatalf("stderr inesperado: %s", errOut)
		}
	})

	t.Run("permissao_negada_exit_3_e_resume_com_allow_exit_0", func(t *testing.T) {
		dir := t.TempDir()
		env := append(baseEnv(t.TempDir()), "FAKE_AGY_SCENARIO=deny_unless_allow")

		_, errOut, code := runCLI(t, valeteBin, dir, env,
			"run", "--dev", "agy", "--qa", "agy",
			"--dev-model", "gemini-4-hydrogen-low", "--qa-model", "gemini-4-hydrogen-low",
			"--goal", "rodar tidy")
		if code != 3 {
			t.Fatalf("code = %d, quer 3\nstderr: %s", code, errOut)
		}
		if !strings.Contains(errOut, "comando negado: ls -la && go mod tidy") {
			t.Fatalf("stderr sem comando negado:\n%s", errOut)
		}
		if !strings.Contains(errOut, `valete resume`) || !strings.Contains(errOut, `--allow "go mod tidy"`) {
			t.Fatalf("stderr sem dica de resume --allow:\n%s", errOut)
		}

		tasks, err := state.NewFileStore(dir).List(context.Background())
		if err != nil || len(tasks) != 1 {
			t.Fatalf("tasks = %+v, err=%v", tasks, err)
		}

		out, resErr, code := runCLI(t, valeteBin, dir, env, "resume", tasks[0].ID, "--allow", "go mod tidy")
		if code != 0 {
			t.Fatalf("resume code = %d, quer 0\nstdout: %s\nstderr: %s", code, out, resErr)
		}
		if !strings.Contains(out, "COMPLETED") {
			t.Fatalf("resume out = %s", out)
		}
	})

	t.Run("erro_de_uso_exit_2", func(t *testing.T) {
		_, errOut, code := runCLI(t, valeteBin, t.TempDir(), nil, "run")
		if code != 2 {
			t.Fatalf("code = %d, quer 2\nstderr: %s", code, errOut)
		}
	})

	t.Run("sigint_exit_130", func(t *testing.T) {
		dir := t.TempDir()
		env := append(baseEnv(t.TempDir()), "FAKE_AGY_SCENARIO=sleep")

		cmd := exec.Command(valeteBin, "run", "--dev", "agy", "--qa", "agy",
			"--dev-model", "gemini-4-hydrogen-low", "--qa-model", "gemini-4-hydrogen-low",
			"--goal", "interromper")
		cmd.Dir = dir
		cmd.Env = env
		stdoutPipe, err := cmd.StdoutPipe()
		if err != nil {
			t.Fatalf("StdoutPipe: %v", err)
		}
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		if err := cmd.Start(); err != nil {
			t.Fatalf("Start: %v", err)
		}

		scanner := bufio.NewScanner(stdoutPipe)
		var outLines []string
		for scanner.Scan() {
			line := scanner.Text()
			outLines = append(outLines, line)
			if strings.Contains(line, "tentativa 1") {
				break
			}
		}
		_ = cmd.Process.Signal(os.Interrupt)
		err = cmd.Wait()
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) || exitErr.ExitCode() != 130 {
			t.Fatalf("esperava exit 130 após SIGINT, got err=%v\nstdout:%s\nstderr:%s",
				err, strings.Join(outLines, "\n"), stderr.String())
		}
	})
}

const fakeAgyMainSrc = `package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "models" {
		fmt.Println("gemini-4-hydrogen-low  Gemini 4 Hydrogen (Low)")
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "usage" {
		fmt.Println(` + "`" + `{"command":{"data":{"groups":[{"name":"Gemini Models","buckets":[{"window":"5h","remaining_fraction":0.95,"reset_time":"2026-12-05T18:00:00Z"}]}]}}}` + "`" + `)
		return
	}

	var prompt, settings string
	for i := 1; i+1 < len(os.Args); i++ {
		if os.Args[i] == "-p" {
			prompt = os.Args[i+1]
		}
		if os.Args[i] == "--settings" {
			settings = os.Args[i+1]
		}
	}

	scenario := os.Getenv("FAKE_AGY_SCENARIO")
	stateDir := os.Getenv("FAKE_AGY_STATE")
	countFile := filepath.Join(stateDir, "count")
	rawCount, _ := os.ReadFile(countFile)
	n, _ := strconv.Atoi(strings.TrimSpace(string(rawCount)))
	n++
	_ = os.WriteFile(countFile, []byte(strconv.Itoa(n)), 0o644)

	fmt.Println(` + "`" + `{"event":"init","conversation_id":"sess-e2e-1","init":{"conversation_id":"sess-e2e-1","model":"gemini-4-hydrogen-low"}}` + "`" + `)

	if scenario == "sleep" {
		time.Sleep(10 * time.Second)
		return
	}
	if scenario == "deny_unless_allow" && !strings.Contains(settings, "command(go mod tidy)") {
		fmt.Println(` + "`" + `{"event":"step_update","step_update":{"state":"ERROR","step_type":"tool","tool_name":"run_command","tool_info":{"name":"run_command","parameters":{"CommandLine":"ls -la && go mod tidy"},"error":{"type":"TOOL_ERROR","message":"permission check failed: headless mode cannot prompt"}}}}` + "`" + `)
		fmt.Println(` + "`" + `{"event":"result","result":{"conversation_id":"sess-e2e-1","status":"SUCCESS","response":"","denied_actions":[{"action":"command","display_name":"Bash"}]}}` + "`" + `)
		return
	}

	if strings.Contains(prompt, "report.md") {
		taskID := extractTaskID(prompt)
		reportPath := filepath.Join(".valete", "tasks", taskID, "report.md")
		_ = os.MkdirAll(filepath.Dir(reportPath), 0o755)
		body := "---\nstatus: passed\n---\n"
		if scenario == "always_fail" || (scenario == "fail_then_pass" && n <= 2) {
			body = "---\nstatus: failed\n---\n- erro simulado\n"
		}
		_ = os.WriteFile(reportPath, []byte(body), 0o644)
	}

	fmt.Println(` + "`" + `{"event":"step_update","step_update":{"conversation_id":"sess-e2e-1","state":"ACTIVE","step_type":"agent_response","text_delta":"ok"}}` + "`" + `)
	fmt.Println(` + "`" + `{"event":"result","result":{"conversation_id":"sess-e2e-1","status":"SUCCESS","response":"ok","usage":{"total_tokens":42}}}` + "`" + `)
}

func extractTaskID(prompt string) string {
	const prefix = ".valete/tasks/"
	idx := strings.Index(prompt, prefix)
	if idx == -1 {
		return ""
	}
	rest := prompt[idx+len(prefix):]
	if slash := strings.IndexByte(rest, '/'); slash > 0 {
		return rest[:slash]
	}
	return ""
}
`
