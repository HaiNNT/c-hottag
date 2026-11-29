package skills

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// runTrace runs a copy of trace inside a throwaway git repo whose
// scripts/dev-env is a fake: `env` prints a dev sandbox, `run status --json`
// prints statusJSON, and every other call is appended to calls. Nothing real
// (daemon, login, network) is touched.
func runTrace(t *testing.T, statusJSON string, args ...string) (stderr, calls string, code int) {
	t.Helper()
	for _, tool := range []string{"git", "python3"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s not on PATH", tool)
		}
	}
	root := t.TempDir()
	devHome := filepath.Join(root, "sandbox", ".chottag")
	write := func(rel, body string, mode os.FileMode) {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), mode); err != nil {
			t.Fatal(err)
		}
	}
	src, err := os.ReadFile(skillPath(t, "scripts", "trace"))
	if err != nil {
		t.Fatal(err)
	}
	write(".claude/skills/upstream-check/scripts/trace", string(src), 0o755)
	write(".claude/skills/upstream-check/scripts/detect", "#!/bin/sh\necho 'claude_version: 9.9.9'\n", 0o755)
	write("bin/chottag", "#!/bin/sh\nexit 1\n", 0o755)
	write("sandbox/.chottag/state.json", `{"serving":"A","accounts":[{"name":"A","dir":"`+filepath.Join(root, "slot")+`"}]}`, 0o644)
	write("status.json", statusJSON, 0o644)
	write("scripts/dev-env", `#!/bin/sh
if [ "$1" = env ]; then
	echo 'export CHOTTAG_HOME=`+devHome+`'
	echo 'export PATH="`+filepath.Join(devHome, "bin")+`:/usr/bin:/bin"'
	exit 0
fi
if [ "$1 $2 $3" = "run status --json" ]; then
	cat `+filepath.Join(root, "status.json")+`
	exit 0
fi
echo "$*" >>`+filepath.Join(root, "calls.txt")+`
exit 0
`, 0o755)
	if out, err := exec.Command("git", "-C", root, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	cmd := exec.Command("sh", append([]string{filepath.Join(root, ".claude/skills/upstream-check/scripts/trace")}, args...)...)
	cmd.Dir = root
	cmd.Env = []string{"HOME=" + root, "PATH=" + os.Getenv("PATH")}
	var errb bytes.Buffer
	cmd.Stderr = &errb
	err = cmd.Run()
	var ee *exec.ExitError
	switch {
	case err == nil:
	case errors.As(err, &ee):
		code = ee.ExitCode()
	default:
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(root, "calls.txt"))
	return errb.String(), string(b), code
}

func TestTraceFailsFastOnDeadLogin(t *testing.T) {
	cases := map[string]string{
		"needs-login":   `{"accounts":[{"name":"A","token":"needs-login"}]}`,
		"login refused": `{"accounts":[{"name":"A","token":"ok","loginRefused":"2026-09-28T13:58:12Z","loginRefusedStatus":403}]}`,
	}
	for name, js := range cases {
		t.Run(name, func(t *testing.T) {
			stderr, calls, code := runTrace(t, js)
			if code != 1 {
				t.Errorf("exit = %d, want 1; stderr: %s", code, stderr)
			}
			if !strings.Contains(stderr, "ask the owner to run scripts/dev-env run login A") {
				t.Errorf("stderr lacks the login hint: %s", stderr)
			}
			if strings.Contains(calls, "trace on") || strings.Contains(calls, "trace mark") {
				t.Errorf("a tracing step ran before the check: %s", calls)
			}
		})
	}
}

func TestTraceDeadLoginCheckIgnoresHealthyAndOtherAccounts(t *testing.T) {
	// B is dead but A (the serving account) is fine: the check passes and
	// trace goes on to start the window, then fails later with no claude shim.
	js := `{"accounts":[{"name":"B","token":"needs-login"},{"name":"A","token":"ok"}]}`
	stderr, calls, _ := runTrace(t, js)
	if strings.Contains(stderr, "login for") {
		t.Errorf("dead-login failure for a healthy account: %s", stderr)
	}
	if !strings.Contains(calls, "trace on") {
		t.Errorf("trace on never ran: %s", calls)
	}
}
