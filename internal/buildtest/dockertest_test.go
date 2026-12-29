//go:build unix

package buildtest

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// fakeDocker answers the docker commands scripts/docker-test.sh runs. FAKE_DOCKER=hang: a container of the image on a volume of 0.6.0
// without a password never exits (the regression the check is for); exit0: it exits, but with 0; norefusal: it doesn't say what to
// do; else it exits 1 and does. cpfail: docker cp fails; nonotices, oldlicense: the image lacks THIRD_PARTY_NOTICES, or holds another
// LICENSE; unhealthy: a container's health check fails; nowarning: the image says nothing about the variable. With the fake curl,
// lostsession: the image doesn't know the session of 0.6.0; lostpassword: nor its password; badpassword: nor that of set-password. The
// container on an empty volume (--mount) doesn't start, which ends the script after these checks, but for nocode, twocodes, codeagain
// and forgets: it starts and logs no setup code, two, or one more after a restart, or the restart forgets the password. FAKE_DOCKER_STATE holds a file per
// container and per volume: an anonymous one (the image declares one, which only docker rm -v removes with its container) or one with a
// name, which docker volume rm removes. FAKE_DOCKER_SLOW_RM: the cleanup's rm runs slowRM first.
// FAKE_DOCKER_LONG_RUN: a detached run becomes longRun once its container is there. FAKE_DOCKER_LOG gets each build and pull;
// nopull: a pull fails; absent: the image isn't there before it is pulled. The machine is an amd64 one, and so are the image and
// its binary, version 1.2.3; otherarch: the image is arm64; otherbinary: its binary is; otherversion: its label says 1.2.4;
// othergo: the binary is built with Go 1.27.0, not go.mod's 1.27.9.
const fakeDocker = `#!/usr/bin/env bash
args=" $* "
container() { # the container of create and run: --name, else cid
  local name=cid prev="" volume="" kind=""
  for a in "$@"; do
    [ "$prev" = --name ] && name=$a
    [ "$prev" = -v ] && volume=${a%%:*}.named
    prev=$a
  done
  : > "$FAKE_DOCKER_STATE/$name"; : > "$FAKE_DOCKER_STATE/${volume:-$name.volume}"
  # What the container is: 0.6.0, the image with the variable, or without it on a volume with a stored password or with none.
  case "$args" in
    *" --mount "*) kind=new ;;
    *"$old"*) kind=old ;;
    *" -e "*) kind=upgraded; : > "$FAKE_DOCKER_STATE/$volume.password" ;;
    *) if [ -e "$FAKE_DOCKER_STATE/$volume.password" ]; then kind=set; else kind=refused; fi ;;
  esac
  echo "$kind" > "$FAKE_DOCKER_STATE/$name"
}
old=@sha256:6f03f3271f1d
kind() { cat "$FAKE_DOCKER_STATE/$1"; }
case "$1" in
  build | pull)
    echo "$1 ${@: -1}" >> "${FAKE_DOCKER_LOG:-/dev/null}"
    if [ "$1 $FAKE_DOCKER" = "pull nopull" ]; then echo "fake docker: pull failed" >&2; exit 1; fi ;;
  volume) for a in "${@:4}"; do rm -f "$FAKE_DOCKER_STATE/$a.named" "$FAKE_DOCKER_STATE/$a.named.password"; done ;;
  port) echo "127.0.0.1:${@: -2:1}" ;; # the fake curl reads the container from it
  rm)
    if [ -n "${FAKE_DOCKER_SLOW_RM:-}" ] && [[ "$args" == *-refusal* ]]; then "$FAKE_DOCKER_SLOW_RM" || exit; fi
    for a in "$@"; do
      case "$a" in rm | -*) continue ;; esac
      [ -e "$FAKE_DOCKER_STATE/$a" ] || continue # no such container: its volume, if it was left, stays
      rm -f "$FAKE_DOCKER_STATE/$a"
      if [[ "$args" == *" -v "* ]]; then rm -f "$FAKE_DOCKER_STATE/$a.volume"; fi
    done ;;
  cp)
    if [[ "$args" == *:/licenses/* ]]; then
      file=${3##*/}
      case "$FAKE_DOCKER $file" in
        "nonotices THIRD_PARTY_NOTICES") echo "fake docker: no such file" >&2; exit 1 ;;
        "oldlicense LICENSE") echo old > "$4" ;;
        *) command cp "$file" "$4" ;;
      esac
      exit
    fi
    [ "$FAKE_DOCKER" = cpfail ] && { echo "fake docker: cp failed" >&2; exit 1; }; : > "${@: -1}" ;;
  create) container "$@"; echo cid ;;
  version) echo amd64 ;;
  image) if [[ "$FAKE_DOCKER" = absent && "$args" != *" -f "* ]]; then echo "no such image" >&2; exit 1; fi
    if [[ "$args" == *Config.User* ]]; then echo cassetta; elif [[ "$args" == *Config.Env* ]]; then echo SQLITE_TMPDIR=/data
    elif [[ "$args" == *.Architecture* ]]; then if [ "$FAKE_DOCKER" = otherarch ]; then echo arm64; else echo amd64; fi
    elif [[ "$args" == *image.version* ]]; then if [ "$FAKE_DOCKER" = otherversion ]; then echo 1.2.4; else echo 1.2.3; fi
    else echo '{"Test":["CMD","/cassetta","healthcheck"]}'; fi ;;
  run)
    if [[ "$args" == *" version " ]]; then echo "cassetta 1.2.3"; exit; fi
    if [[ "$args" == *" hash-password " ]]; then echo '$argon2id$'; exit; fi
    if [[ "$args" == *" set-password " ]]; then : > "$FAKE_DOCKER_STATE/$(sed 's/.* -v \([^:]*\):.*/\1/' <<<"$args").named.password"; exit; fi
    if [[ "$args" == *" --mount "* && " nocode twocodes codeagain forgets " != *" $FAKE_DOCKER "* ]]; then echo "fake docker: no more runs" >&2; exit 1; fi
    if [[ "$args" != *" -d "* ]]; then # in the foreground
      [ "$FAKE_DOCKER" = hang ] && exec sleep 600
      exit 1
    fi
    container "$@"
    if [ -n "${FAKE_DOCKER_LONG_RUN:-}" ]; then exec "$FAKE_DOCKER_LONG_RUN"; fi
    echo id ;;
  inspect)
    case "$args" in
      *State.Health.Status*) if [ "$FAKE_DOCKER" = unhealthy ]; then echo unhealthy; else echo healthy; fi ;;
      *State.Running*) if [[ "$FAKE_DOCKER" = hang || "$(kind "${@: -1}")" != refused ]]; then echo true; else echo false; fi ;;
      *State.ExitCode*) if [ "$FAKE_DOCKER" = exit0 ]; then echo 0; else echo 1; fi ;;
      *) exit 1 ;;
    esac ;;
  restart) echo restarted > "$FAKE_DOCKER_STATE/$2" ;;
  logs)
    line='{"level":"WARN","msg":"Cassetta is new","setupCode":"AAAA-BBBB"}'
    case "$(kind "$2") $FAKE_DOCKER" in
      "new nocode") ;;
      "new twocodes" | "restarted codeagain") echo "$line" >&2; echo "$line" >&2 ;;
      new* | restarted*) echo "$line" >&2 ;;
      refused*) [ "$FAKE_DOCKER" = norefusal ] || echo "store one with docker run --rm -it -v cassetta-data:/data <image> set-password" >&2 ;;
      "upgraded nowarning") ;;
      upgraded*) echo "CASSETTA_ADMIN_PASSWORD_HASH isn't used any more: remove it" >&2 ;;
    esac ;;
  *) exit 1 ;;
esac
`

// fakeCurl answers a sign-in with a session, and a question for the session with the admin's, of a container of fakeDocker.
const fakeCurl = `#!/usr/bin/env bash
address=${@: -1} container=${address#http://127.0.0.1:} container=${container%%/*}
kind=$(cat "$FAKE_DOCKER_STATE/$container")
if [[ " $* " == *" --data "* ]]; then
  case "$FAKE_DOCKER $kind $container" in
    "lostpassword set "*-upgrade | "badpassword set "*-refusal | "forgets restarted "*) printf 'HTTP/1.1 401 Unauthorized\r\n\r\n' ;;
    *) printf 'HTTP/1.1 200 OK\r\nSet-Cookie: session=x; Path=/\r\n\r\n{"role":"admin"}' ;;
  esac
elif [[ "$FAKE_DOCKER" = lostsession || " $* " != *" Cookie: session=x "* ]]; then echo '{"role":"guest"}'; else echo '{"role":"admin"}'; fi
`

// TestMain: the fake docker runs this binary as longRun, then as slowRM.
func TestMain(m *testing.M) {
	if groups := os.Getenv("SLEEP_GROUPS"); groups != "" { // the pre-push tests' stub sleep reports its process group
		f, err := os.OpenFile(groups, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600) //nolint:gosec // in a test's temp dir
		if err != nil {
			os.Exit(1)
		}
		_, _ = f.WriteString(strconv.Itoa(syscall.Getpgrp()) + "\n")
		_ = f.Close()
		os.Exit(0)
	}
	if started := os.Getenv("LONG_RUN_STARTED"); started != "" {
		if _, err := os.Stat(started); err != nil {
			longRun(started)
			os.Exit(1)
		}
	}
	if started := os.Getenv("SLOW_RM_STARTED"); started != "" {
		os.Exit(slowRM(started))
	}
	os.Exit(m.Run())
}

// longRun is a docker run that takes long: it makes the file, then waits for a signal, which ends it.
func longRun(started string) {
	if err := os.WriteFile(started, nil, 0o600); err == nil {
		time.Sleep(time.Minute)
	}
}

// slowRM is the start of a docker rm: it makes the file, then takes half a second. As the real client does, it stops on
// SIGINT and SIGTERM, also when it was started with them ignored.
func slowRM(started string) int {
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	if err := os.WriteFile(started, nil, 0o600); err != nil {
		return 1
	}
	select {
	case <-stop:
		return 130
	case <-time.After(500 * time.Millisecond):
		return 0
	}
}

// dockerTest is scripts/docker-test.sh with a fake docker and go. It runs from a copy in a temporary repository, so it
// writes nothing into this one, and in a process group of its own.
func dockerTest(ctx context.Context, t *testing.T, mode string, env ...string) (cmd *exec.Cmd, state string) {
	t.Helper()
	script, err := os.ReadFile(filepath.Join("..", "..", "scripts", "docker-test.sh"))
	if err != nil {
		t.Fatal(err)
	}
	repo, stubs := t.TempDir(), t.TempDir()
	state = t.TempDir()
	gitIn(t, repo, "init", "-q")
	if err := os.MkdirAll(filepath.Join(repo, "scripts"), 0o750); err != nil {
		t.Fatal(err)
	}
	copied := filepath.Join(repo, "scripts", "docker-test.sh")
	if err := os.WriteFile(copied, script, 0o700); err != nil { //nolint:gosec // an executable copy of the script
		t.Fatal(err)
	}
	for _, name := range []string{"LICENSE", "THIRD_PARTY_NOTICES"} { // what the script compares the image's with
		if err := os.WriteFile(filepath.Join(repo, name), []byte("the "+name+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(repo, "go.mod"), []byte("module x\n\ngo 1.27\n\ntoolchain go1.27.9\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(repo, "e2e"), 0o750); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"docker": fakeDocker,
		"curl":   fakeCurl,
		"npx":    "#!/usr/bin/env bash\n[ \"$CASSETTA_SETUP_CODE\" = AAAA-BBBB ] || { echo \"fake npx: no setup code\" >&2; exit 1; }\n",
		"go": "#!/usr/bin/env bash\narch=amd64; [ \"$FAKE_DOCKER\" = otherbinary ] && arch=arm64\n" +
			"go=1.27.9; [ \"$FAKE_DOCKER\" = othergo ] && go=1.27.0\n" +
			"printf 'bin/cassetta-docker-test: go%s\\n' \"$go\"\n" +
			"printf '\\tbuild\\tCGO_ENABLED=0\\n\\tbuild\\tGOARCH=%s\\n' \"$arch\"\n",
	} {
		if err := os.WriteFile(filepath.Join(stubs, name), []byte(body), 0o700); err != nil { //nolint:gosec // an executable test stub
			t.Fatal(err)
		}
	}
	cmd = exec.CommandContext(ctx, copied)
	cmd.Dir = repo
	cmd.Env = append(isolatedEnv(), "PATH="+stubs+string(os.PathListSeparator)+os.Getenv("PATH"),
		"FAKE_DOCKER="+mode, "FAKE_DOCKER_STATE="+state)
	cmd.Env = append(cmd.Env, env...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = time.Second
	return cmd, state
}

// TestDockerTestScript: scripts/docker-test.sh checks the upgrade from 0.6.0, and that `serve` refuses to start without a password on a
// volume that isn't new (ADR-0015). On that very regression the server serves forever: the check
// fails within its timeout (DOCKER_TEST_REFUSAL_TIMEOUT seconds) instead of hanging. However the script ends, it leaves
// no container and no volume behind.
func TestDockerTestScript(t *testing.T) {
	for _, c := range []struct {
		mode, want string
	}{
		{"hang", "docker-test: FAIL: the server started without a password on a volume of 0.6.0 (still running after 2 s)"},
		{"exit0", "docker-test: FAIL: the server started without a password on a volume of 0.6.0 (exit code 0)"},
		{"cpfail", "fake docker: cp failed"},
		{"nonotices", "docker-test: FAIL: the image has no /licenses/THIRD_PARTY_NOTICES"},
		{"oldlicense", "docker-test: FAIL: the image's /licenses/LICENSE isn't the repository's"},
		{"otherarch", "docker-test: FAIL: the image is for arm64, this machine is amd64"},
		{"otherbinary", "docker-test: FAIL: the image is for amd64, its binary isn't"},
		{"othergo", "docker-test: FAIL: the binary is built with go1.27.0, go.mod says go1.27.9"},
		{"otherversion", "docker-test: FAIL: the label says version 1.2.4, the binary \"cassetta 1.2.3\""},
		{"refuse", "docker-test: ok: version 1.2.3, for amd64"},
		{"refuse", "docker-test: ok: upgrades from 0.6.0, with its password and sessions"},
		{"refuse", "docker-test: ok: refuses to start without a password, until set-password stores one"},
		{"norefusal", "docker-test: FAIL: the refusal doesn't say how to set a password: "},
		{"lostsession", "docker-test: FAIL: the upgrade ended the session of 0.6.0: {\"role\":\"guest\"}"},
		{"nowarning", "docker-test: FAIL: 0 warnings about CASSETTA_ADMIN_PASSWORD_HASH after the upgrade, want 1"},
		{"lostpassword", "docker-test: FAIL: the password of 0.6.0 doesn't sign in after the upgrade"},
		{"badpassword", "docker-test: FAIL: the password of set-password doesn't sign in"},
		{"nocode", "docker-test: FAIL: 0 setup codes in the log of a new installation, want 1"},
		{"twocodes", "docker-test: FAIL: 2 setup codes in the log of a new installation, want 1"},
		{"codeagain", "docker-test: FAIL: 2 setup codes in the log after a restart, want still 1"},
		{"forgets", "docker-test: FAIL: the password of the setup doesn't sign in after a restart"},
		{"unhealthy", "docker-test: FAIL: the container is unhealthy"},
	} {
		t.Run(c.mode, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
			defer cancel()
			cmd, state := dockerTest(ctx, t, c.mode, "DOCKER_TEST_REFUSAL_TIMEOUT=2")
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
			assertNoContainers(t, state)
		})
	}
}

// TestDockerTestImage: DOCKER_TEST_IMAGE is tested instead of a new build. A digest is what a registry holds, so it is pulled;
// a tag only if it isn't here, or an image built on this machine couldn't be tested. A failed pull fails.
func TestDockerTestImage(t *testing.T) {
	const passed = "docker-test: ok: refuses to start without a password, until set-password stores one"
	const pullsOld = "pull ghcr.io/tilnp/cassetta@sha256:6f03f3271f1d54ad51b2336ed144de5d863b41a535484d9958dada33eea92a34\n"
	digest := "ghcr.io/tilnp/cassetta@sha256:" + strings.Repeat("0a", 32)
	for name, c := range map[string]struct{ mode, image, ran, want string }{
		"not set":          {"refuse", "", "build .\n" + pullsOld, passed},
		"a digest":         {"refuse", digest, "pull " + digest + "\n" + pullsOld, passed},
		"a tag here":       {"refuse", "cassetta:dev", pullsOld, passed},
		"a tag not here":   {"absent", "cassetta:dev", "pull cassetta:dev\n" + pullsOld, passed},
		"pull fails":       {"nopull", digest, "pull " + digest + "\n", "fake docker: pull failed"},
		"looks like flags": {"refuse", "--all-tags", "", "docker-test: FAIL: DOCKER_TEST_IMAGE isn't an image: --all-tags"},
	} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
			defer cancel()
			log := filepath.Join(t.TempDir(), "log")
			cmd, state := dockerTest(ctx, t, c.mode, "DOCKER_TEST_IMAGE="+c.image, "FAKE_DOCKER_LOG="+log)
			out, err := cmd.CombinedOutput()
			if err == nil || !strings.Contains(string(out), c.want) {
				t.Errorf("error %v, output doesn't say %q:\n%s", err, c.want, out)
			}
			if ran, _ := os.ReadFile(log); string(ran) != c.ran { //nolint:gosec // no file: nothing ran
				t.Errorf("docker ran %q, want %q", ran, c.ran)
			}
			assertNoContainers(t, state)
		})
	}
}

// TestDockerTestVersion: a release names the version that it is about to tag, and an image of another one fails.
func TestDockerTestVersion(t *testing.T) {
	for version, want := range map[string]string{
		"1.2.3": "docker-test: ok: version 1.2.3, for amd64",
		"1.2.5": "docker-test: FAIL: the image is version 1.2.3, not 1.2.5",
	} {
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
		cmd, state := dockerTest(ctx, t, "refuse", "DOCKER_TEST_VERSION="+version)
		out, err := cmd.CombinedOutput()
		cancel()
		if err == nil || !strings.Contains(string(out), want) {
			t.Errorf("%s: error %v, output doesn't say %q:\n%s", version, err, want, out)
		}
		assertNoContainers(t, state)
	}
}

func assertNoContainers(t *testing.T, state string) {
	t.Helper()
	if left, err := os.ReadDir(state); err != nil || len(left) > 0 {
		t.Errorf("containers and volumes left: %v (%v)", left, err)
	}
}

// TestDockerTestCleansUpAfterASignal: Ctrl-C, SIGTERM or a closed terminal while a container is there removes it and its
// volume, and a second signal during that cleanup doesn't cut it short. The first one is sent while a command surely runs:
// bash loses a SIGINT that arrives while it starts one (the new process swallows it and ends normally, so bash skips its
// trap), which failed one run in eighty under load.
func TestDockerTestCleansUpAfterASignal(t *testing.T) {
	for _, c := range []struct {
		name          string
		first, second syscall.Signal
		want          int // the exit code: 128 + the first signal
	}{
		{"INT then INT", syscall.SIGINT, syscall.SIGINT, 130},
		{"TERM then INT", syscall.SIGTERM, syscall.SIGINT, 143},
		{"HUP then TERM", syscall.SIGHUP, syscall.SIGTERM, 129},
		{"QUIT then INT", syscall.SIGQUIT, syscall.SIGINT, 131},
		{"INT then QUIT", syscall.SIGINT, syscall.SIGQUIT, 130},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
			defer cancel()
			running, cleaning := filepath.Join(t.TempDir(), "running"), filepath.Join(t.TempDir(), "cleaning")
			self, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			cmd, state := dockerTest(ctx, t, "hang", "FAKE_DOCKER_LONG_RUN="+self, "LONG_RUN_STARTED="+running,
				"FAKE_DOCKER_SLOW_RM="+self, "SLOW_RM_STARTED="+cleaning)
			var out bytes.Buffer
			cmd.Stdout, cmd.Stderr = &out, &out
			startWithSignals(t, cmd)
			waitFor(t, running)
			if _, err := os.Stat(filepath.Join(state, "cassetta-docker-test-"+strconv.Itoa(cmd.Process.Pid)+"-upgrade.named")); err != nil {
				t.Error(err)
			}
			for i, sig := range []syscall.Signal{c.first, c.second} {
				if i == 1 {
					waitFor(t, cleaning)
				}
				if err := syscall.Kill(-cmd.Process.Pid, sig); err != nil {
					t.Fatal(err)
				}
			}
			_ = cmd.Wait() // the exit code is checked below
			if got := cmd.ProcessState.ExitCode(); got != c.want {
				t.Errorf("exit code %d, want %d\n%s", got, c.want, out.String())
			}
			assertNoContainers(t, state)
		})
	}
}
