//go:build unix

package buildtest

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// fakeDocker answers the docker commands scripts/docker-test.sh runs. FAKE_DOCKER=hang: a container started without
// the admin's password hash never exits (the regression the check is for); exit0: it exits, but with 0; cpfail: docker
// cp fails; else it exits 1 and names the variable. The run with the hash (-e) fails, which ends the script after the
// refusal check. FAKE_DOCKER_STATE holds a file per container and per anonymous volume (the image declares one, which
// only docker rm -v removes with its container).
const fakeDocker = `#!/usr/bin/env bash
args=" $* "
container() { # the container of create and run: --name, else cid
  local name=cid prev=""
  for a in "$@"; do [ "$prev" = --name ] && name=$a; prev=$a; done
  : > "$FAKE_DOCKER_STATE/$name"; : > "$FAKE_DOCKER_STATE/$name.volume"
}
case "$1" in
  build) ;;
  rm)
    for a in "$@"; do
      case "$a" in rm | -*) continue ;; esac
      rm -f "$FAKE_DOCKER_STATE/$a"
      if [[ "$args" == *" -v "* ]]; then rm -f "$FAKE_DOCKER_STATE/$a.volume"; fi
    done ;;
  cp) [ "$FAKE_DOCKER" = cpfail ] && { echo "fake docker: cp failed" >&2; exit 1; }; : > "${@: -1}" ;;
  create) container "$@"; echo cid ;;
  image) if [[ "$args" == *Config.User* ]]; then echo cassetta; else echo '{"Test":["CMD","/cassetta","healthcheck"]}'; fi ;;
  run)
    if [[ "$args" == *" -e "* ]]; then echo "fake docker: no healthy run" >&2; exit 1; fi
    if [[ "$args" != *" -d "* ]]; then # in the foreground
      [ "$FAKE_DOCKER" = hang ] && exec sleep 600
      echo "CASSETTA_ADMIN_PASSWORD_HASH is required" >&2; exit 1
    fi
    container "$@"; echo id ;;
  inspect)
    case "$args" in
      *State.Running*) if [ "$FAKE_DOCKER" = hang ]; then echo true; else echo false; fi ;;
      *State.ExitCode*) if [ "$FAKE_DOCKER" = exit0 ]; then echo 0; else echo 1; fi ;;
      *) exit 1 ;;
    esac ;;
  logs) echo "CASSETTA_ADMIN_PASSWORD_HASH is required" >&2 ;;
  *) exit 1 ;;
esac
`

// TestDockerTestScript: scripts/docker-test.sh checks that `serve` refuses to start without
// CASSETTA_ADMIN_PASSWORD_HASH (ADR-0015, ADR-0024). On that very regression the server serves forever: the check
// fails within its timeout (DOCKER_TEST_REFUSAL_TIMEOUT seconds) instead of hanging. However the script ends, it leaves
// no container and no volume behind. A fake docker and go stand in; the script runs from a copy in a temporary
// repository, so it writes nothing into this one.
func TestDockerTestScript(t *testing.T) {
	script, err := os.ReadFile(filepath.Join("..", "..", "scripts", "docker-test.sh"))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		mode, want string
	}{
		{"hang", "docker-test: FAIL: the server started without CASSETTA_ADMIN_PASSWORD_HASH (still running after 2 s)"},
		{"exit0", "docker-test: FAIL: the server started without CASSETTA_ADMIN_PASSWORD_HASH (exit code 0)"},
		{"cpfail", "fake docker: cp failed"},
		{"refuse", "docker-test: ok: refuses to start without CASSETTA_ADMIN_PASSWORD_HASH"},
	} {
		t.Run(c.mode, func(t *testing.T) {
			repo, stubs, state := t.TempDir(), t.TempDir(), t.TempDir()
			gitIn(t, repo, "init", "-q")
			if err := os.MkdirAll(filepath.Join(repo, "scripts"), 0o750); err != nil {
				t.Fatal(err)
			}
			copied := filepath.Join(repo, "scripts", "docker-test.sh")
			if err := os.WriteFile(copied, script, 0o700); err != nil { //nolint:gosec // an executable copy of the script
				t.Fatal(err)
			}
			for name, body := range map[string]string{
				"docker": fakeDocker,
				"go":     "#!/usr/bin/env bash\nprintf '\\tbuild\\tCGO_ENABLED=0\\n'\n",
			} {
				if err := os.WriteFile(filepath.Join(stubs, name), []byte(body), 0o700); err != nil { //nolint:gosec // an executable test stub
					t.Fatal(err)
				}
			}
			ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, copied)
			cmd.Dir = repo
			cmd.Env = append(isolatedEnv(), "PATH="+stubs+string(os.PathListSeparator)+os.Getenv("PATH"),
				"FAKE_DOCKER="+c.mode, "FAKE_DOCKER_STATE="+state, "DOCKER_TEST_REFUSAL_TIMEOUT=2")
			cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
			cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
			cmd.WaitDelay = time.Second
			start := time.Now()
			out, err := cmd.CombinedOutput()
			if ctx.Err() != nil {
				t.Fatalf("the script hung (killed after %s):\n%s", time.Since(start).Round(time.Second), out)
			}
			if err == nil {
				t.Fatalf("the script passed with a fake docker:\n%s", out)
			}
			if !strings.Contains(string(out), c.want) {
				t.Errorf("output doesn't say %q:\n%s", c.want, out)
			}
			if left, err := os.ReadDir(state); err != nil || len(left) > 0 {
				t.Errorf("containers and volumes left: %v (%v)", left, err)
			}
		})
	}
}
