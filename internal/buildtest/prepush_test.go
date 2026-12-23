//go:build unix

package buildtest

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// prePush is a repository whose pushes run .githooks/pre-push, with a stub `make` on PATH that stands in for the
// real gate: `make check` runs the committed gate.sh in the directory it is run in, which fails unless lib.txt
// exists and BROKEN doesn't. It also records what the real gate's npm rules would find in web/ and e2e/: no
// node_modules ("none", they run npm ci), node_modules that make sees as installed after the lockfile and
// package.json ("fresh", copied from the checkout: it holds the checkout's marker file) or older ones ("stale").
type prePush struct {
	repo, remote string
	calls        string // one line per make call: its working directory and arguments
	deps         string // one line per npm directory and make call: "web fresh", "e2e none", …
	tmp          string // TMPDIR
	cache        string // XDG_CACHE_HOME: the hook's worktrees go into its cassetta/
	hooks        string
	env          []string
	stdout       *os.File // the hook's output, when started; nil: started.out
}

func newPrePush(t *testing.T) *prePush {
	t.Helper()
	hook, err := filepath.Abs(filepath.Join("..", "..", ".githooks", "pre-push"))
	if err != nil {
		t.Fatal(err)
	}
	p := &prePush{repo: t.TempDir(), remote: t.TempDir(), tmp: t.TempDir(), hooks: t.TempDir()}
	// Behind a symlink, as macOS's temp directory is: git lists its worktrees by their real path.
	p.cache = filepath.Join(t.TempDir(), "cache")
	if err := os.Symlink(t.TempDir(), p.cache); err != nil {
		t.Fatal(err)
	}
	stubs := t.TempDir()
	p.calls, p.deps = filepath.Join(stubs, "calls"), filepath.Join(stubs, "deps")
	stub := `#!/usr/bin/env bash
echo "$PWD $*" >> '` + p.calls + `'
[ "$*" = check ] || exit 2
for d in web e2e; do
  stamp=$d/node_modules/.package-lock.json
  if [ ! -e $d/node_modules ]; then s=none
  elif [ -f $d/node_modules/marker ] && [ $stamp -nt $d/package-lock.json ] && [ $stamp -nt $d/package.json ]; then s=fresh
  else s=stale
  fi
  echo "$d $s" >> '` + p.deps + `'
done
exec sh ./gate.sh
`
	if err := os.WriteFile(filepath.Join(stubs, "make"), []byte(stub), 0o700); err != nil { //nolint:gosec // an executable test stub
		t.Fatal(err)
	}
	if err := os.Symlink(hook, filepath.Join(p.hooks, "pre-push")); err != nil {
		t.Fatal(err)
	}
	p.env = append(isolatedEnv(), "PATH="+stubs+string(os.PathListSeparator)+os.Getenv("PATH"), "TMPDIR="+p.tmp,
		"XDG_CACHE_HOME="+p.cache)
	gitIn(t, p.remote, "init", "-q", "--bare")
	gitIn(t, p.repo, "init", "-q", "-b", "main")
	gitIn(t, p.repo, "remote", "add", "origin", p.remote)
	p.commit(t, "gate", map[string]string{
		"gate.sh": "test -f lib.txt && test ! -e BROKEN\n", "lib.txt": "lib\n", ".gitignore": "node_modules/\n",
		"web/package.json": "{}\n", "web/package-lock.json": "{\"web\": 1}\n",
		"e2e/package.json": "{}\n", "e2e/package-lock.json": "{\"e2e\": 1}\n",
	})
	return p
}

// install puts node_modules into the checkout's dir as npm ci does, installed at the given time: a marker file
// and npm's stamp, node_modules/.package-lock.json.
func (p *prePush) install(t *testing.T, dir string, at time.Time) {
	t.Helper()
	for _, name := range []string{"marker", ".package-lock.json"} {
		path := filepath.Join(p.repo, dir, "node_modules", name)
		writeIn(t, p.repo, filepath.Join(dir, "node_modules", name), []byte("x\n"))
		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatal(err)
		}
	}
}

// TestPrePushReusesNodeModules: the hook copies the checkout's web/node_modules and e2e/node_modules into the
// worktree when they are fresh and their lockfile and package.json are the pushed commit's; else it copies nothing and
// make check's own rule runs npm ci there (question 46).
func TestPrePushReusesNodeModules(t *testing.T) {
	later, earlier := time.Now().Add(time.Hour), time.Now().Add(-time.Hour)
	for _, c := range []struct {
		name  string
		setup func(t *testing.T, p *prePush) []string // the push's arguments
		want  string
	}{
		{"the same lockfiles", func(t *testing.T, p *prePush) []string {
			p.install(t, "web", later)
			p.install(t, "e2e", later)
			return []string{"main"}
		}, "web fresh\ne2e fresh\n"},
		// As they are after a normal install: the files just checked out in the worktree are newer than npm's stamp.
		{"installed an hour ago", func(t *testing.T, p *prePush) []string {
			before := earlier.Add(-time.Hour)
			for _, dir := range []string{"web", "e2e"} {
				p.install(t, dir, earlier)
				for _, name := range []string{"package.json", "package-lock.json"} {
					if err := os.Chtimes(filepath.Join(p.repo, dir, name), before, before); err != nil {
						t.Fatal(err)
					}
				}
			}
			return []string{"main"}
		}, "web fresh\ne2e fresh\n"},
		{"a changed lockfile", func(t *testing.T, p *prePush) []string {
			gitIn(t, p.repo, "switch", "-q", "-c", "other")
			p.commit(t, "deps", map[string]string{"web/package-lock.json": "{\"web\": 2}\n"})
			gitIn(t, p.repo, "switch", "-q", "main")
			p.install(t, "web", later)
			p.install(t, "e2e", later)
			return []string{"other"}
		}, "web none\ne2e fresh\n"},
		// npm ci refuses a package.json that its lockfile doesn't match: a commit that forgot the lockfile must reach it.
		{"a changed package.json, the lockfile forgotten", func(t *testing.T, p *prePush) []string {
			gitIn(t, p.repo, "switch", "-q", "-c", "other")
			p.commit(t, "deps", map[string]string{"web/package.json": "{\"a\": 1}\n"})
			gitIn(t, p.repo, "switch", "-q", "main")
			p.install(t, "web", later)
			p.install(t, "e2e", later)
			return []string{"other"}
		}, "web none\ne2e fresh\n"},
		{"node_modules older than the checkout's lockfile (web) or package.json (e2e)", func(t *testing.T, p *prePush) []string {
			p.install(t, "web", earlier)
			p.install(t, "e2e", earlier)
			long := earlier.Add(-time.Hour) // the other file of each is older than node_modules
			for _, name := range []string{"web/package.json", "e2e/package-lock.json"} {
				if err := os.Chtimes(filepath.Join(p.repo, name), long, long); err != nil {
					t.Fatal(err)
				}
			}
			return []string{"main"}
		}, "web none\ne2e none\n"},
		{"no node_modules in the checkout", func(t *testing.T, p *prePush) []string {
			p.install(t, "e2e", later)
			return []string{"main"}
		}, "web none\ne2e fresh\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := newPrePush(t)
			out, err := p.push(t, c.setup(t, p)...)
			if err != nil {
				t.Fatalf("push: %v\n%s", err, out)
			}
			got, err := os.ReadFile(p.deps)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != c.want {
				t.Errorf("node_modules in the worktree:\n%swant:\n%s", got, c.want)
			}
			p.assertCleanedUp(t)
		})
	}
}

// commit writes the files (an empty content deletes one) and commits them, skipping the hooks.
func (p *prePush) commit(t *testing.T, msg string, files map[string]string) {
	t.Helper()
	for name, data := range files {
		if data == "" {
			gitIn(t, p.repo, "rm", "-q", "--", name)
			continue
		}
		stage(t, p.repo, map[string][]byte{name: []byte(data)})
	}
	gitIn(t, p.repo, "commit", "-q", "--no-verify", "-m", msg)
}

// push runs git push with the hook and returns its output and error.
func (p *prePush) push(t *testing.T, args ...string) (string, error) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", append([]string{
		"-C", p.repo, "-c", "core.hooksPath=" + p.hooks,
		"push", "-q", "origin",
	}, args...)...)
	cmd.Env = p.env
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// makeDirs are the directories `make` ran in, one per call, each checked to have run `make check`.
func (p *prePush) makeDirs(t *testing.T) []string {
	t.Helper()
	data, err := os.ReadFile(p.calls)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var dirs []string
	for _, line := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
		dir, args, _ := strings.Cut(line, " ")
		if args != "check" {
			t.Errorf("make called with %q, want check", args)
		}
		dirs = append(dirs, dir)
	}
	return dirs
}

// logs are the logs of failed runs that the hook kept, oldest first.
func (p *prePush) logs(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(p.cache, "cassetta", "logs", "*"))
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// assertCleanedUp: every make call ran in a worktree under the user's cache directory, and no worktree or temporary
// directory is left, only the logs of failed runs. Never the checkout, and never the temp directory: npm puts the node_modules/.bin of every parent
// directory first on PATH, so in the world-writable /tmp another user's /tmp/node_modules/.bin/node would run.
func (p *prePush) assertCleanedUp(t *testing.T) {
	t.Helper()
	worktrees := filepath.Join(p.cache, "cassetta")
	for _, dir := range p.makeDirs(t) {
		if !strings.HasPrefix(dir, worktrees+string(filepath.Separator)) {
			t.Errorf("make check ran in %s, not in a worktree under %s", dir, worktrees)
		}
	}
	for _, dir := range []string{p.tmp, worktrees} {
		left, err := os.ReadDir(dir)
		if dir == worktrees {
			left = slices.DeleteFunc(left, func(e os.DirEntry) bool { return e.Name() == "logs" })
		}
		if (err != nil && !os.IsNotExist(err)) || len(left) > 0 {
			t.Errorf("left in %s: %v (%v)", dir, left, err)
		}
	}
	// git's own directory of each worktree, which also holds the running gate's log.
	if left, err := os.ReadDir(filepath.Join(p.repo, ".git", "worktrees")); (err != nil && !os.IsNotExist(err)) || len(left) > 0 {
		t.Errorf("left in .git/worktrees: %v (%v)", left, err)
	}
	cmd := exec.CommandContext(t.Context(), "git", "-C", p.repo, "worktree", "list", "--porcelain")
	cmd.Env = isolatedEnv()
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(out), "worktree "); n != 1 {
		t.Errorf("%d worktrees left, want only the checkout:\n%s", n, out)
	}
}

// TestPrePushChecksThePushedCommits: .githooks/pre-push runs `make check` on a clean checkout of each pushed ref's tip
// (a temporary git worktree), not on the working tree, and blocks the push when it fails (ADR-0023). Finding A14b
// (the hook checked the working tree), and A14a's push half (cfcheck read the working tree).
func TestPrePushChecksThePushedCommits(t *testing.T) {
	info, err := os.Stat(filepath.Join("..", "..", ".githooks", "pre-push"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode()&0o111 == 0 {
		t.Error(".githooks/pre-push is not executable")
	}
	for _, c := range []struct {
		name    string
		setup   func(t *testing.T, p *prePush) []string // the push's arguments
		wantErr bool
	}{
		{"a passing commit is pushed", func(_ *testing.T, _ *prePush) []string {
			return []string{"main"}
		}, false},
		{"code that needs an untracked file", func(t *testing.T, p *prePush) []string {
			p.commit(t, "untrack lib", map[string]string{"lib.txt": ""})
			writeIn(t, p.repo, "lib.txt", []byte("lib\n")) // passes here, not in the commit
			return []string{"main"}
		}, true},
		{"a failure fixed only in the working tree", func(t *testing.T, p *prePush) []string {
			p.commit(t, "break", map[string]string{"BROKEN": "x\n"})
			if err := os.Remove(filepath.Join(p.repo, "BROKEN")); err != nil {
				t.Fatal(err)
			}
			return []string{"main"}
		}, true},
		{"another branch than the one checked out", func(t *testing.T, p *prePush) []string {
			gitIn(t, p.repo, "switch", "-q", "-c", "other")
			p.commit(t, "break", map[string]string{"BROKEN": "x\n"})
			gitIn(t, p.repo, "switch", "-q", "main")
			return []string{"other"}
		}, true},
		{"an older commit", func(t *testing.T, p *prePush) []string {
			p.commit(t, "break", map[string]string{"BROKEN": "x\n"})
			p.commit(t, "fix", map[string]string{"BROKEN": ""})
			p.commit(t, "more", map[string]string{"more.txt": "more\n"})
			return []string{"HEAD~2:refs/heads/x"}
		}, true},
		// git writes the source as it was given, spaces included, as the line's first field: a word of it must not be
		// taken for the pushed object, here a 0 for a deletion's all-zeros id.
		{"a source with spaces that names a failing commit", func(t *testing.T, p *prePush) []string {
			p.commit(t, "a 0 b", map[string]string{"BROKEN": "x\n"})
			return []string{"HEAD^{/a 0 b}:refs/heads/x"}
		}, true},
		{"a source with spaces that names a passing commit", func(t *testing.T, p *prePush) []string {
			p.commit(t, "a good one", map[string]string{"more.txt": "more\n"})
			return []string{"HEAD^{/a good one}:refs/heads/x"}
		}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := newPrePush(t)
			args := c.setup(t, p)
			out, err := p.push(t, args...)
			if (err != nil) != c.wantErr {
				t.Fatalf("push error = %v, want error %v\n%s", err, c.wantErr, out)
			}
			if c.wantErr && !strings.Contains(out, "make check failed") {
				t.Errorf("a blocked push doesn't say why:\n%s", out)
			}
			if got := len(p.makeDirs(t)); got != 1 {
				t.Errorf("make check ran %d times, want 1", got)
			}
			p.assertCleanedUp(t)
		})
	}
}

// started is the hook run by itself, as git push runs it, in a process group of its own.
type started struct {
	cmd  *exec.Cmd
	gate int // the gate's process, which leads a process group of its own
	out  output
	done chan struct{} // closed when it has exited
}

// output collects what a running process writes.
type output struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (o *output) Write(p []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.b.Write(p)
}

func (o *output) String() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.b.String()
}

// start runs the hook for a push of main and waits until its make check runs: gate.sh is committed as the gate, after
// a line that tells it has started and its process id. The gate ends with this process, however that ends: it inherits the
// read end of a pipe (file descriptor 3) whose write end only this process holds, and a background reader kills the
// gate's process group when that closes. Its output goes nowhere: with the hook's, waiting for the hook would wait for it too.
func (p *prePush) start(t *testing.T, gate string) *started {
	t.Helper()
	p.commit(t, "gate", map[string]string{"gate.sh": "(read -r _ <&3; kill -KILL 0) >/dev/null 2>&1 &\n" +
		"echo $$ > '" + p.calls + ".pid' && mv '" + p.calls + ".pid' '" + p.calls + ".started'\n" + gate + "\n"})
	s := p.run(t)
	waitFor(t, p.calls+".started")
	s.gate = pidIn(t, p.calls+".started")
	return s
}

// run starts the hook for a push of main, in a process group of its own.
func (p *prePush) run(t *testing.T) *started {
	t.Helper()
	inherited, held, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = held.Close() })
	head := strings.TrimSpace(gitOut(t, p.repo, "rev-parse", "HEAD"))
	s := &started{done: make(chan struct{})}
	s.cmd = exec.CommandContext(t.Context(), filepath.Join(p.hooks, "pre-push"), "origin", p.remote)
	s.cmd.Dir = p.repo
	s.cmd.Env = p.env
	s.cmd.Stdin = strings.NewReader("refs/heads/main " + head + " refs/heads/main " + strings.Repeat("0", len(head)) + "\n")
	s.cmd.Stdout, s.cmd.Stderr = &s.out, &s.out
	if p.stdout != nil {
		s.cmd.Stdout, s.cmd.Stderr = p.stdout, p.stdout
	}
	s.cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	s.cmd.ExtraFiles = []*os.File{inherited}
	startWithSignals(t, s.cmd)
	_ = inherited.Close()
	t.Cleanup(func() { _ = syscall.Kill(-s.cmd.Process.Pid, syscall.SIGKILL) })
	go func() { _ = s.cmd.Wait(); close(s.done) }()
	return s
}

// pidIn reads the process id a gate wrote into the file.
func pidIn(t *testing.T, path string) int {
	t.Helper()
	data, err := os.ReadFile(path) //nolint:gosec // in the test's temp dir
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil || pid <= 1 {
		t.Fatalf("process id %q in %s: %v", data, path, err)
	}
	return pid
}

// assertGone waits for the end of a process, or of a process group by its negative id: one that was killed is there until
// its new parent has collected it.
func assertGone(t *testing.T, what string, pid int) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); syscall.Kill(pid, 0) == nil; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Errorf("%s is still there", what)
			_ = syscall.Kill(pid, syscall.SIGKILL)
			return
		}
	}
}

// startWithSignals starts cmd with the default action for the signals the tests send it. A signal that is ignored when
// a process starts (SIGHUP under nohup) is ignored in its children too, and bash can't trap one; one that this process
// handles while it starts the child is not.
func startWithSignals(t *testing.T, cmd *exec.Cmd) {
	t.Helper()
	handled := make(chan os.Signal, 1)
	signal.Notify(handled, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT)
	defer signal.Stop(handled)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
}

// waitFor waits until the file exists.
func waitFor(t *testing.T, path string) {
	t.Helper()
	for deadline := time.Now().Add(30 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if _, err := os.Stat(path); err == nil {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s didn't appear", path)
		}
	}
}

// fifo makes a named pipe and holds both its ends, so that neither side's open waits for the other.
func fifo(t *testing.T, path string) *os.File {
	t.Helper()
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(path, os.O_RDWR, 0) //nolint:gosec // in the test's temp dir
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	return f
}

// waitForLine waits until something was written to the pipe, or fails once the hook has exited without it.
func (s *started) waitForLine(t *testing.T, pipe *os.File) {
	t.Helper()
	got := make(chan error, 1)
	go func() { _, err := pipe.Read(make([]byte, 1)); got <- err }()
	select {
	case err := <-got:
		if err != nil {
			t.Fatal(err)
		}
	case <-s.done:
		t.Fatalf("the hook exited with %d first\n%s", s.cmd.ProcessState.ExitCode(), s.out.String())
	case <-time.After(time.Minute):
		t.Fatal("neither the report nor the hook's exit came")
	}
}

// signal sends sig to the hook's process group, as the terminal does.
func (s *started) signal(t *testing.T, sig syscall.Signal) {
	t.Helper()
	if err := syscall.Kill(-s.cmd.Process.Pid, sig); err != nil {
		t.Fatal(err)
	}
}

// wait returns the hook's exit code.
func (s *started) wait(t *testing.T) int {
	t.Helper()
	select {
	case <-s.done:
		return s.cmd.ProcessState.ExitCode()
	case <-time.After(30 * time.Second):
		t.Fatal("the hook didn't stop")
		return 0
	}
}

// TestPrePushCleansUpAfterASignal: Ctrl-C (SIGINT to the foreground process group), SIGTERM or a closed terminal
// (SIGHUP) during `make check` stops the hook and removes its worktree, and a second one during that cleanup doesn't
// cut it short: a stub rm reports that the cleanup runs and waits until the second signal has been sent. The gate execs
// its sleep: dash drops a SIGINT that arrives while it starts a child, so `sleep 60` alone lived on in one run of ten under
// load, and the hook, which waits for the gate, with it (issue 59).
func TestPrePushCleansUpAfterASignal(t *testing.T) {
	rm, err := exec.LookPath("rm")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name          string
		first, second syscall.Signal // second 0: none
		want          int            // the exit code: 128 + the first signal
		ignored       bool           // the first is ignored in the test's process, as under nohup
	}{
		{"INT", syscall.SIGINT, 0, 130, false},
		{"TERM", syscall.SIGTERM, 0, 143, false},
		{"HUP", syscall.SIGHUP, 0, 129, false},
		{"HUP, the tests run under nohup", syscall.SIGHUP, 0, 129, true},
		{"QUIT", syscall.SIGQUIT, 0, 131, false},
		{"INT then INT", syscall.SIGINT, syscall.SIGINT, 130, false},
		{"INT then TERM", syscall.SIGINT, syscall.SIGTERM, 130, false},
		{"INT then HUP", syscall.SIGINT, syscall.SIGHUP, 130, false},
		{"INT then QUIT", syscall.SIGINT, syscall.SIGQUIT, 130, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			if c.ignored {
				signal.Ignore(c.first)
				t.Cleanup(func() { signal.Reset(c.first) })
			}
			p := newPrePush(t)
			var cleaning, signaled *os.File // the stub rm writes to the first, then reads from the second
			if c.second != 0 {
				cleaning, signaled = fifo(t, p.calls+".cleaning"), fifo(t, p.calls+".signaled")
				stub := "#!/usr/bin/env bash\necho > '" + cleaning.Name() + "'\nread -r _ < '" + signaled.Name() + "'\nexec '" + rm + "' \"$@\"\n"
				if err := os.WriteFile(filepath.Join(filepath.Dir(p.calls), "rm"), []byte(stub), 0o700); err != nil { //nolint:gosec // an executable test stub
					t.Fatal(err)
				}
			}
			s := p.start(t, "exec sleep 60")
			s.signal(t, c.first)
			if c.second != 0 {
				s.waitForLine(t, cleaning)
				s.signal(t, c.second)
				if _, err := signaled.WriteString("\n"); err != nil {
					t.Fatal(err)
				}
			}
			if got := s.wait(t); got != c.want {
				t.Errorf("exit code %d, want %d\n%s", got, c.want, s.out.String())
			}
			p.assertCleanedUp(t)
		})
	}
}

// TestPrePushEndsWhatTheGateLeaves: a process that make check leaves behind, here one that holds its output open, ends with
// it, so the push neither waits for it nor leaves it running. The hook returns make check's status.
func TestPrePushEndsWhatTheGateLeaves(t *testing.T) {
	const ignoresTERM = `sh -c 'trap "" TERM; echo > "$0"; while :; do sleep 1; done' READY &
echo $! > LEFT
while [ ! -e READY ]; do sleep 0.05; done
`
	for _, c := range []struct {
		name, gate string // LEFT gets the child's process id, READY is there once the child ignores the signal
		want       int
	}{
		{"a passing check", "sleep 60 &\necho $! > LEFT\n", 0},
		{"a failing check", "sleep 60 &\necho $! > LEFT\n", 7},
		{"a child that ignores TERM", ignoresTERM, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := newPrePush(t)
			left := p.calls + ".left"
			start := time.Now()
			gate := strings.NewReplacer("LEFT", "'"+left+"'", "READY", "'"+p.calls+".ready'").Replace(c.gate)
			s := p.start(t, gate+"exit "+strconv.Itoa(c.want))
			if got := s.wait(t); got != c.want {
				t.Errorf("exit code %d, want %d\n%s", got, c.want, s.out.String())
			}
			if took := time.Since(start); took > 10*time.Second {
				t.Errorf("the push took %v", took)
			}
			assertGone(t, "the child", pidIn(t, left))
			assertGone(t, "the gate's process group", -s.gate)
			p.assertCleanedUp(t)
		})
	}
}

// TestPrePushPassesASignalOnToTheGate: the gate has a process group of its own, so the terminal's Ctrl-C reaches only the
// hook, which passes the signal on and waits for the gate, but not for ever.
func TestPrePushPassesASignalOnToTheGate(t *testing.T) {
	const loop = "\necho > READY\nwhile :; do sleep 0.05; done"
	for _, c := range []struct {
		name string
		sig  syscall.Signal
		gate string // READY is there once its trap is set, OUT is a file it may write to
		want int
		out  string
	}{
		{"INT", syscall.SIGINT, "exec sleep 60", 130, ""},
		{"TERM", syscall.SIGTERM, "exec sleep 60", 143, ""},
		{"HUP", syscall.SIGHUP, "exec sleep 60", 129, ""},
		{"QUIT", syscall.SIGQUIT, "exec sleep 60", 131, ""},
		{"a gate that cleans up", syscall.SIGINT, "trap 'sleep 0.5; echo cleaned > OUT; exit 1' INT" + loop, 130, "cleaned\n"},
		{"a gate that ignores it", syscall.SIGINT, "trap '' INT TERM" + loop, 130, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := newPrePush(t)
			out, ready := p.calls+".out", p.calls+".ready"
			s := p.start(t, strings.NewReplacer("OUT", "'"+out+"'", "READY", "'"+ready+"'").Replace(c.gate))
			if strings.Contains(c.gate, "READY") {
				waitFor(t, ready)
			}
			if pgid, err := syscall.Getpgid(s.gate); err != nil || pgid != s.gate {
				t.Errorf("the gate's process group %d (%v), want its own, %d", pgid, err, s.gate)
			}
			s.signal(t, c.sig)
			if got := s.wait(t); got != c.want {
				t.Errorf("exit code %d, want %d\n%s", got, c.want, s.out.String())
			}
			assertGone(t, "the gate's process group", -s.gate)
			if got, _ := os.ReadFile(out); string(got) != c.out {
				t.Errorf("the gate wrote %q, want %q", got, c.out)
			}
			p.assertCleanedUp(t)
		})
	}
}

// TestPrePushKeepsTheLogOfAFailedRun: a failed check's whole output, stdout and stderr, is kept in a file only its owner
// can read, and the push says where; a passing check's isn't, nor that of one a signal stopped.
func TestPrePushKeepsTheLogOfAFailedRun(t *testing.T) {
	const lines = "i=0; while [ $i -lt 5000 ]; do echo out $i; echo err $i >&2; i=$((i+1)); done\n"
	var want strings.Builder
	for i := range 5000 {
		fmt.Fprintf(&want, "out %d\nerr %d\n", i, i)
	}
	t.Run("failed", func(t *testing.T) {
		p := newPrePush(t)
		p.commit(t, "gate", map[string]string{"gate.sh": lines + "exit 3\n"})
		out, err := p.push(t, "main")
		if err == nil {
			t.Fatalf("the push went out:\n%s", out)
		}
		logs := p.logs(t)
		if len(logs) != 1 {
			t.Fatalf("logs %v, want one", logs)
		}
		data, err := os.ReadFile(logs[0])
		if err != nil {
			t.Fatal(err)
		}
		if string(data) != want.String() {
			t.Errorf("the log has %d bytes, want the gate's %d", len(data), want.Len())
		}
		if !strings.Contains(out, want.String()) || !strings.Contains(out, logs[0]) {
			t.Errorf("the push's output lacks the gate's or the log's path %s; it ends:\n%s", logs[0], out[max(0, len(out)-400):])
		}
		tip := strings.TrimSpace(gitOut(t, p.repo, "rev-parse", "--short", "HEAD"))
		if name := filepath.Base(logs[0]); !strings.HasPrefix(name, "pre-push-2") || !strings.Contains(name, "Z-"+tip+"-") {
			t.Errorf("the log's name %s lacks the time or the commit %s", name, tip)
		}
		if info, err := os.Stat(logs[0]); err != nil || info.Mode().Perm() != 0o600 {
			t.Errorf("the log's mode: %v (%v), want 0600", info.Mode(), err)
		}
		p.assertCleanedUp(t)
	})
	t.Run("passed", func(t *testing.T) {
		p := newPrePush(t)
		p.commit(t, "gate", map[string]string{"gate.sh": lines})
		out, err := p.push(t, "main")
		if err != nil || !strings.Contains(out, want.String()) {
			t.Fatalf("push: %v, %d bytes of output", err, len(out))
		}
		if logs := p.logs(t); len(logs) != 0 {
			t.Errorf("logs %v, want none", logs)
		}
		p.assertCleanedUp(t)
	})
	t.Run("a signal", func(t *testing.T) {
		p := newPrePush(t)
		s := p.start(t, "echo running\nexec sleep 60")
		s.signal(t, syscall.SIGINT)
		if got := s.wait(t); got != 130 {
			t.Errorf("exit code %d, want 130", got)
		}
		if logs := p.logs(t); len(logs) != 0 {
			t.Errorf("logs %v, want none", logs)
		}
		p.assertCleanedUp(t)
	})
}

// TestPrePushShowsTheOutputAsItComes: a run takes minutes, so its output isn't held back for the log.
func TestPrePushShowsTheOutputAsItComes(t *testing.T) {
	p := newPrePush(t)
	release := p.calls + ".release"
	s := p.start(t, "echo first line\nwhile [ ! -e '"+release+"' ]; do sleep 0.05; done")
	for deadline := time.Now().Add(20 * time.Second); !strings.Contains(s.out.String(), "first line"); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("the running gate's output isn't shown:\n%s", s.out.String())
		}
	}
	if err := os.WriteFile(release, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := s.wait(t); got != 0 {
		t.Errorf("exit code %d, want 0\n%s", got, s.out.String())
	}
	p.assertCleanedUp(t)
}

// TestPrePushKeepsTheNewestTenLogs: old logs go, other files in the directory stay.
func TestPrePushKeepsTheNewestTenLogs(t *testing.T) {
	p := newPrePush(t)
	dir := filepath.Join("cassetta", "logs")
	for i := range 12 {
		writeIn(t, p.cache, filepath.Join(dir, fmt.Sprintf("pre-push-202501%02dT000000Z-abc-1.log", i+1)), []byte("x\n"))
	}
	writeIn(t, p.cache, filepath.Join(dir, "notes.txt"), []byte("x\n"))
	p.commit(t, "break", map[string]string{"BROKEN": "x\n"})
	if out, err := p.push(t, "main"); err == nil {
		t.Fatalf("the push went out:\n%s", out)
	}
	logs := p.logs(t)
	if len(logs) != 11 || filepath.Base(logs[0]) != "notes.txt" || filepath.Base(logs[1]) != "pre-push-20250104T000000Z-abc-1.log" ||
		strings.Contains(logs[10], "-2025") {
		t.Errorf("logs %v, want the notes, the newest nine of the old ones and the new one", logs)
	}
}

// TestPrePushKeepsTheNewLogOverLaterDatedOnes: the clock ran ahead when the kept logs were made.
func TestPrePushKeepsTheNewLogOverLaterDatedOnes(t *testing.T) {
	p := newPrePush(t)
	for i := range 11 {
		writeIn(t, p.cache, filepath.Join("cassetta", "logs", fmt.Sprintf("pre-push-209901%02dT000000Z-abc-1.log", i+1)), []byte("x\n"))
	}
	p.commit(t, "break", map[string]string{"BROKEN": "x\n"})
	out, err := p.push(t, "main")
	if err == nil {
		t.Fatalf("the push went out:\n%s", out)
	}
	logs := p.logs(t)
	if len(logs) != 10 || strings.Contains(logs[0], "-2099") || !strings.Contains(out, logs[0]) {
		t.Errorf("logs %v, want ten, the new one among them\n%s", logs, out)
	}
}

// TestPrePushWaitsForItsReader: someone who reads the output in a pager reads slower than the gate writes. Nothing of it is
// lost, neither shown nor in the log.
func TestPrePushWaitsForItsReader(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	// More than the pipe to the reader holds and less than two of them: what another pipe could still hold.
	full := 0
	for chunk := make([]byte, 512); ; full += len(chunk) {
		_ = w.SetWriteDeadline(time.Now().Add(100 * time.Millisecond))
		if _, err := w.Write(chunk); err != nil {
			break
		}
	}
	if _, err := io.ReadFull(r, make([]byte, full)); err != nil {
		t.Fatal(err)
	}
	lines := full * 3 / 2 / 64
	var want strings.Builder
	for i := range lines {
		fmt.Fprintf(&want, "%063d\n", i)
	}
	p := newPrePush(t)
	p.stdout = w
	s := p.start(t, "i=0; while [ $i -lt "+strconv.Itoa(lines)+" ]; do printf '%063d\\n' $i; i=$((i+1)); done\nexit 7")
	_ = w.Close()
	assertGone(t, "the gate", s.gate)
	select {
	case <-s.done:
		t.Error("the hook ended before its output was read")
	case <-time.After(3 * time.Second): // longer than the hook waits for anything
	}
	shown, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	if got := s.wait(t); got != 7 {
		t.Errorf("exit code %d, want 7", got)
	}
	if !strings.Contains(string(shown), want.String()) {
		t.Errorf("%d bytes shown, the gate's %d are not all among them", len(shown), want.Len())
	}
	logs := p.logs(t)
	if len(logs) != 1 {
		t.Fatalf("logs %v, want one", logs)
	}
	if data, err := os.ReadFile(logs[0]); err != nil || string(data) != want.String() {
		t.Errorf("the log has %d bytes (%v), want the gate's %d", len(data), err, want.Len())
	}
	p.assertCleanedUp(t)
}

// TestPrePushSaysThatALogIsIncomplete: as on a disk that fills up, where tee writes a part, goes on and fails at the end.
func TestPrePushSaysThatALogIsIncomplete(t *testing.T) {
	p := newPrePush(t)
	stub := "#!/bin/sh\nread -r line; echo \"$line\" >\"$1\"; cat >/dev/null\nexit 1\n"
	if err := os.WriteFile(filepath.Join(filepath.Dir(p.calls), "tee"), []byte(stub), 0o700); err != nil { //nolint:gosec // an executable test stub
		t.Fatal(err)
	}
	s := p.start(t, "echo one\necho two\nexit 7")
	if got := s.wait(t); got != 7 {
		t.Errorf("exit code %d, want 7", got)
	}
	if out := s.out.String(); strings.Contains(out, "the whole output") || !strings.Contains(out, "incomplete") {
		t.Errorf("the hook doesn't say that the log is incomplete:\n%s", out)
	}
	p.assertCleanedUp(t)
}

// TestPrePushEndsWhenItCannotEndTheLog: nothing can be made or renamed beside the log any more, as on a full disk.
func TestPrePushEndsWhenItCannotEndTheLog(t *testing.T) {
	p := newPrePush(t)
	s := p.start(t, "own=$(git rev-parse --absolute-git-dir)\nchmod 500 \"$own\"\necho \"$own\"\nexit 7")
	got := s.wait(t)
	dirs, err := filepath.Glob(filepath.Join(p.repo, ".git", "worktrees", "*"))
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range dirs {
		if err := os.Chmod(dir, 0o700); err != nil { //nolint:gosec // a directory: the test's own can be deleted again
			t.Error(err)
		}
	}
	if got != 7 {
		t.Errorf("exit code %d, want 7\n%s", got, s.out.String())
	}
}

// TestPrePushInterruptedWithoutJobControl: a signal can come while the hook has job control on, to start the gate. What it runs
// from then on stays in its own process group: with job control bash would hand the terminal to each command and take it
// back, from the shell that has it by then. The hook here is a copy that sends itself the signal at that point, and the stub
// sleep, which the hook waits with, reports its process group.
func TestPrePushInterruptedWithoutJobControl(t *testing.T) {
	p := newPrePush(t)
	hook, err := os.ReadFile(filepath.Join(p.hooks, "pre-push"))
	if err != nil {
		t.Fatal(err)
	}
	ready, groups := p.calls+".ready", p.calls+".groups"
	const off, run = "\n    set +m\n", "exec make check"
	text := string(hook)
	if strings.Count(text, off) != 1 || strings.Count(text, run) != 1 {
		t.Fatal("the hook has changed: this test needs its one `set +m` in main and its one `exec make check`")
	}
	text = strings.Replace(text, off, "\n    until [ -e '"+ready+"' ]; do :; done; kill -INT $$"+off, 1)
	text = strings.Replace(text, run, "trap '' INT; : >'"+ready+"'; sleep 1; exec true", 1)
	if err := os.Remove(filepath.Join(p.hooks, "pre-push")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p.hooks, "pre-push"), []byte(text), 0o700); err != nil { //nolint:gosec // an executable copy of the hook
		t.Fatal(err)
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	sleep, err := exec.LookPath("sleep")
	if err != nil {
		t.Fatal(err)
	}
	stub := "#!/bin/sh\n[ \"$1\" != 0.1 ] || SLEEP_GROUPS='" + groups + "' '" + self + "'\nexec '" + sleep + "' \"$@\"\n"
	if err := os.WriteFile(filepath.Join(filepath.Dir(p.calls), "sleep"), []byte(stub), 0o700); err != nil { //nolint:gosec // an executable test stub
		t.Fatal(err)
	}
	s := p.run(t)
	if got := s.wait(t); got != 130 {
		t.Errorf("exit code %d, want 130\n%s", got, s.out.String())
	}
	data, err := os.ReadFile(groups) //nolint:gosec // in the test's temp dir
	if err != nil {
		t.Fatalf("the hook didn't wait for the gate: this tests nothing (%v)", err)
	}
	for _, g := range strings.Fields(string(data)) {
		if g != strconv.Itoa(s.cmd.Process.Pid) {
			t.Errorf("a command ran in the process group %s, want the hook's, %d", g, s.cmd.Process.Pid)
		}
	}
	p.assertCleanedUp(t)
}

// TestPrePushWithoutALog: a log that can't be written or kept changes nothing about the push.
func TestPrePushWithoutALog(t *testing.T) {
	shown := map[string]string{"can't be kept": "the gate ran", "can't be written": "tee: no space left"}
	for name, broken := range map[string]func(t *testing.T, p *prePush){
		"can't be kept": func(t *testing.T, p *prePush) { // a file where the directory should be
			writeIn(t, p.cache, filepath.Join("cassetta", "logs"), []byte("x\n"))
		},
		"can't be written": func(t *testing.T, p *prePush) { // as tee on a full disk: it reads on and fails at the end
			stub := "#!/bin/sh\ncat >/dev/null\necho 'tee: no space left' >&2\nexit 1\n"
			if err := os.WriteFile(filepath.Join(filepath.Dir(p.calls), "tee"), []byte(stub), 0o700); err != nil { //nolint:gosec // an executable test stub
				t.Fatal(err)
			}
		},
	} {
		for _, want := range []int{0, 7} {
			t.Run(fmt.Sprintf("%s, the gate exits %d", name, want), func(t *testing.T) {
				p := newPrePush(t)
				broken(t, p)
				s := p.start(t, "echo the gate ran\nexit "+strconv.Itoa(want))
				if got := s.wait(t); got != want || !strings.Contains(s.out.String(), shown[name]) {
					t.Errorf("exit code %d, want %d\n%s", got, want, s.out.String())
				}
				p.assertCleanedUp(t)
			})
		}
	}
}

// TestPrePushDoesntWaitForAnOutputHeldOpen: a process that left the gate's group isn't ended with it, and may hold the output
// open; the log and the push don't wait for it.
func TestPrePushDoesntWaitForAnOutputHeldOpen(t *testing.T) {
	for _, want := range []int{0, 7} {
		t.Run(fmt.Sprintf("the gate exits %d", want), func(t *testing.T) {
			p := newPrePush(t)
			left := p.calls + ".left"
			start := time.Now()
			s := p.start(t, "bash -c 'set -m; sleep 60 & echo $! > \"$0\"' '"+left+"'\necho the gate ran\nexit "+strconv.Itoa(want))
			t.Cleanup(func() { _ = syscall.Kill(pidIn(t, left), syscall.SIGKILL) })
			if got := s.wait(t); got != want || !strings.Contains(s.out.String(), "the gate ran") {
				t.Errorf("exit code %d, want %d\n%s", got, want, s.out.String())
			}
			if took := time.Since(start); took > 10*time.Second {
				t.Errorf("the push took %v", took)
			}
			p.assertCleanedUp(t)
		})
	}
}

func gitOut(t *testing.T, repo string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", append([]string{"-C", repo}, args...)...)
	cmd.Env = isolatedEnv()
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %s: %v", strings.Join(args, " "), err)
	}
	return string(out)
}

// TestPrePushIsReadWholeBeforeItRuns: bash reads a script as it runs it, and the hook lives in the working tree, so an
// edit to .githooks/pre-push during a push (the gate takes minutes) must not change what the running hook does. The
// gate here appends a line to the hook while it runs.
func TestPrePushIsReadWholeBeforeItRuns(t *testing.T) {
	p := newPrePush(t)
	copied := filepath.Join(p.hooks, "pre-push")
	data, err := os.ReadFile(filepath.Join("..", "..", ".githooks", "pre-push"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(copied); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(copied, data, 0o700); err != nil { //nolint:gosec // an executable copy of the hook
		t.Fatal(err)
	}
	p.commit(t, "edit the hook", map[string]string{"gate.sh": "echo 'echo the edit ran >&2; exit 3' >> '" + copied + "'\n"})
	if out, err := p.push(t, "main"); err != nil {
		t.Fatalf("push: %v\n%s", err, out)
	}
	p.assertCleanedUp(t)
}

// TestPrePushChecksOnlyTheTip: the gate checks the commit each pushed ref points to, not every commit in the range
// (ADR-0023): a push of a commit that fails and the one that fixes it passes, with one check, on the tip.
func TestPrePushChecksOnlyTheTip(t *testing.T) {
	p := newPrePush(t)
	gitIn(t, p.repo, "push", "-q", "--no-verify", "origin", "main")
	p.commit(t, "break", map[string]string{"BROKEN": "x\n"})
	p.commit(t, "fix", map[string]string{"BROKEN": ""})
	out, err := p.push(t, "main")
	if err != nil {
		t.Fatalf("push: %v\n%s", err, out)
	}
	tip := strings.TrimSpace(gitOut(t, p.repo, "rev-parse", "--short", "HEAD"))
	if n := strings.Count(out, "pre-push: make check on "); n != 1 || !strings.Contains(out, "make check on "+tip+" ") {
		t.Errorf("%d checks, want one, on the tip %s:\n%s", n, tip, out)
	}
	if got := len(p.makeDirs(t)); got != 1 {
		t.Errorf("make check ran %d times, want 1", got)
	}
	p.assertCleanedUp(t)
}

// TestPrePushChecksEachTipOnce: a pushed deletion has nothing to check, and a commit pushed under several names is
// checked once.
func TestPrePushChecksEachTipOnce(t *testing.T) {
	for _, c := range []struct {
		name      string
		setup     func(t *testing.T, p *prePush) []string // the push's arguments
		wantCalls int
	}{
		{"a deletion", func(t *testing.T, p *prePush) []string {
			gitIn(t, p.repo, "push", "-q", "--no-verify", "origin", "main:refs/heads/x")
			return []string{":x"}
		}, 0},
		{"a deletion and a branch", func(t *testing.T, p *prePush) []string {
			gitIn(t, p.repo, "push", "-q", "--no-verify", "origin", "main:refs/heads/x")
			return []string{":x", "main"}
		}, 1},
		{"one commit under two names", func(_ *testing.T, _ *prePush) []string {
			return []string{"main", "main:refs/heads/y"}
		}, 1},
		{"a branch and an annotated tag on its tip", func(t *testing.T, p *prePush) []string {
			gitIn(t, p.repo, "tag", "-a", "-m", "v1", "v1")
			return []string{"main", "v1"}
		}, 1},
		{"two commits", func(t *testing.T, p *prePush) []string {
			gitIn(t, p.repo, "branch", "other")
			p.commit(t, "more", map[string]string{"more.txt": "more\n"})
			return []string{"main", "other", "main:refs/heads/y"}
		}, 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := newPrePush(t)
			out, err := p.push(t, c.setup(t, p)...)
			if err != nil {
				t.Fatalf("push: %v\n%s", err, out)
			}
			if got := len(p.makeDirs(t)); got != c.wantCalls {
				t.Errorf("make check ran %d times, want %d\n%s", got, c.wantCalls, out)
			}
			p.assertCleanedUp(t)
		})
	}
}

// TestPrePushUnsetsTheRepositoryVariables: git sets GIT_DIR for a hook run from a linked worktree, and the caller may
// have set others. `make check`'s tests run git in temporary repositories: none may reach them.
func TestPrePushUnsetsTheRepositoryVariables(t *testing.T) {
	p := newPrePush(t)
	names := []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_OBJECT_DIRECTORY", "GIT_COMMON_DIR"}
	p.commit(t, "gate", map[string]string{
		"gate.sh": "for v in " + strings.Join(names, " ") + "; do eval \"[ -z \\\"\\${$v+set}\\\" ]\" || { echo \"$v is set\"; exit 1; }; done\n",
	})
	git := filepath.Join(p.repo, ".git")
	p.env = append(p.env, "GIT_DIR="+git, "GIT_WORK_TREE="+p.repo, "GIT_INDEX_FILE="+filepath.Join(git, "index"),
		"GIT_OBJECT_DIRECTORY="+filepath.Join(git, "objects"), "GIT_COMMON_DIR="+git)
	if out, err := p.push(t, "main"); err != nil {
		t.Fatalf("push: %v\n%s", err, out)
	}
	p.assertCleanedUp(t)
}

// TestPrePushLeavesOtherWorktreesAlone: the hook removes its own worktree only. A linked worktree of the developer's
// whose directory is missing for now (an unmounted drive) keeps its entry, and with it its index and HEAD: a
// repository-wide `git worktree prune` would drop it.
func TestPrePushLeavesOtherWorktreesAlone(t *testing.T) {
	p := newPrePush(t)
	drive := t.TempDir()
	mine, away := filepath.Join(drive, "mine"), filepath.Join(drive, "away")
	gitIn(t, p.repo, "worktree", "add", "-q", "--detach", mine)
	stage(t, mine, map[string][]byte{"staged.txt": []byte("work\n")})
	if err := os.Rename(mine, away); err != nil {
		t.Fatal(err)
	}
	if out, err := p.push(t, "main"); err != nil {
		t.Fatalf("push: %v\n%s", err, out)
	}
	if err := os.Rename(away, mine); err != nil {
		t.Fatal(err)
	}
	if got := gitOut(t, mine, "status", "--porcelain"); got != "A  staged.txt\n" {
		t.Errorf("status in the developer's worktree: %q, want its staged file", got)
	}
	gitIn(t, p.repo, "worktree", "remove", "--force", mine)
	p.assertCleanedUp(t)
}

// TestPrePushRemovesAKilledHooksWorktree: nothing cleans up after SIGKILL (the OOM killer, kill -9), so the next push
// removes what is left: the directory and its entry, also one that git had locked because it was still being made.
func TestPrePushRemovesAKilledHooksWorktree(t *testing.T) {
	for _, c := range []struct {
		name string
		left func(t *testing.T, p *prePush, dir string) // changes what the killed hook left
	}{
		{"during make check", func(*testing.T, *prePush, string) {}},
		{"while the worktree was made", func(t *testing.T, p *prePush, dir string) {
			gitIn(t, p.repo, "worktree", "lock", "--reason", "initializing", dir)
		}},
		{"while it was removed", func(t *testing.T, _ *prePush, dir string) {
			if err := os.Remove(filepath.Join(dir, ".git")); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := newPrePush(t)
			s := p.start(t, "sleep 60")
			s.signal(t, syscall.SIGKILL)
			s.wait(t)
			assertGone(t, "the gate's process group", -s.gate)
			dir := p.makeDirs(t)[0]
			if _, err := os.Stat(dir); err != nil {
				t.Fatalf("the killed hook's worktree: %v", err)
			}
			c.left(t, p, dir)
			p.commit(t, "pass", map[string]string{"gate.sh": "true\n"})
			if out, err := p.push(t, "main"); err != nil {
				t.Fatalf("push: %v\n%s", err, out)
			}
			p.assertCleanedUp(t)
		})
	}
}

// TestPrePushRemovesAKilledHooksDirectory: a killed hook can also leave a directory that git doesn't list as a
// worktree: killed before git had registered it, or its entry dropped while the directory couldn't be deleted. The next
// push removes it; a running hook's directory and anything else in the cache directory stay.
func TestPrePushRemovesAKilledHooksDirectory(t *testing.T) {
	p := newPrePush(t)
	gone := exec.CommandContext(t.Context(), "true")
	if err := gone.Run(); err != nil {
		t.Fatal(err)
	}
	worktrees := filepath.Join(p.cache, "cassetta")
	dead := "pre-push." + strconv.Itoa(gone.Process.Pid) + ".aBc123"
	stay := []string{"pre-push." + strconv.Itoa(os.Getpid()) + ".aBc123", "pre-push.notes"}
	for _, dir := range append([]string{dead}, stay...) {
		writeIn(t, worktrees, filepath.Join(dir, "file.txt"), []byte("x\n"))
	}
	if out, err := p.push(t, "main"); err != nil {
		t.Fatalf("push: %v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(worktrees, dead)); !os.IsNotExist(err) {
		t.Errorf("the killed hook's directory is still there (%v)", err)
	}
	for _, dir := range stay {
		if _, err := os.Stat(filepath.Join(worktrees, dir, "file.txt")); err != nil {
			t.Errorf("%s: %v", dir, err)
		}
	}
}

// TestPrePushKeepsARunningHooksWorktree: a push next to another one that is still checking leaves that one's worktree.
func TestPrePushKeepsARunningHooksWorktree(t *testing.T) {
	p := newPrePush(t)
	release := p.calls + ".release"
	s := p.start(t, "while [ ! -e '"+release+"' ]; do sleep 0.05; done; test -f lib.txt")
	p.commit(t, "pass", map[string]string{"gate.sh": "true\n"})
	if out, err := p.push(t, "main"); err != nil {
		t.Fatalf("push: %v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(p.makeDirs(t)[0], "lib.txt")); err != nil {
		t.Errorf("the running hook's worktree: %v", err)
	}
	if err := os.WriteFile(release, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := s.wait(t); got != 0 {
		t.Errorf("the running hook's exit code %d, want 0\n%s", got, s.out.String())
	}
	p.assertCleanedUp(t)
}

// TestPrePushIgnoresARelativeCacheHome: the XDG specification says a relative XDG_CACHE_HOME is to be ignored. Used as it
// is, it puts the worktree into the checkout, whose untracked files the gate would then find (node_modules/.bin).
func TestPrePushIgnoresARelativeCacheHome(t *testing.T) {
	p := newPrePush(t)
	home := t.TempDir()
	p.cache = filepath.Join(home, ".cache") // where assertCleanedUp wants the worktree
	p.env = append(p.env, "HOME="+home, "XDG_CACHE_HOME=relative")
	if out, err := p.push(t, "main"); err != nil {
		t.Fatalf("push: %v\n%s", err, out)
	}
	if got := gitOut(t, p.repo, "status", "--porcelain"); got != "" {
		t.Errorf("the checkout's status after the push:\n%s", got)
	}
	if _, err := os.Stat(filepath.Join(p.repo, "relative")); !os.IsNotExist(err) {
		t.Errorf("the hook made relative/ in the checkout (%v)", err)
	}
	p.assertCleanedUp(t)
}

// TestPrePushChecksAllFilesFromASparseCheckout: git worktree add copies the checkout's sparse patterns, which leave files
// out of the worktree and out of git grep (make refcheck). The gate checks the whole commit.
func TestPrePushChecksAllFilesFromASparseCheckout(t *testing.T) {
	p := newPrePush(t)
	p.commit(t, "gate", map[string]string{
		"docs/a.txt": "marker\n",
		"gate.sh":    "test -f docs/a.txt && git grep -q marker -- docs && test -z \"$(git status --porcelain)\"\n",
	})
	gitIn(t, p.repo, "sparse-checkout", "set", "web")
	if _, err := os.Stat(filepath.Join(p.repo, "docs")); !os.IsNotExist(err) {
		t.Fatalf("the checkout isn't sparse (%v)", err)
	}
	if out, err := p.push(t, "main"); err != nil {
		t.Fatalf("push: %v\n%s", err, out)
	}
	if got := strings.TrimSpace(gitOut(t, p.repo, "sparse-checkout", "list")); got != "web" {
		t.Errorf("the checkout's sparse patterns after the push: %q, want web", got)
	}
	p.assertCleanedUp(t)
}

// TestPrePushPassesWhenRmFails: a file that can't be deleted (a killed hook's gate that still writes) doesn't block a
// push whose check passed, and git still removes the worktree. A stub rm fails.
func TestPrePushPassesWhenRmFails(t *testing.T) {
	p := newPrePush(t)
	if err := os.WriteFile(filepath.Join(filepath.Dir(p.calls), "rm"), []byte("#!/bin/sh\nexit 1\n"), 0o700); err != nil { //nolint:gosec // an executable test stub
		t.Fatal(err)
	}
	if out, err := p.push(t, "main"); err != nil {
		t.Fatalf("push: %v\n%s", err, out)
	}
	p.assertCleanedUp(t)
}

// childEnv tells TestPrePushStandInsEndWithTheTestBinary that it runs as the child, and where to write the process
// group of the hook it starts.
const childEnv = "CASSETTA_PREPUSH_CHILD"

// TestPrePushStandInsEndWithTheTestBinary: t.Cleanup doesn't run in a test binary that is killed (go test's -timeout, the
// pre-push hook's own SIGKILL), and the hook has a process group of its own, so a gate that waits for the test would
// wait forever (one had run for 20 h). The test runs itself as a child that starts such a gate, and kills it. The child
// must not outlive the test either: it ends when its stdin does.
func TestPrePushStandInsEndWithTheTestBinary(t *testing.T) {
	if out := os.Getenv(childEnv); out != "" {
		s := newPrePush(t).start(t, "while :; do sleep 0.05; done")
		if err := os.WriteFile(out+".tmp", []byte(strconv.Itoa(s.cmd.Process.Pid)), 0o600); err != nil { //nolint:gosec // the parent's temp dir
			t.Fatal(err)
		}
		if err := os.Rename(out+".tmp", out); err != nil { //nolint:gosec // as above
			t.Fatal(err)
		}
		_, _ = io.Copy(io.Discard, os.Stdin) // until the parent kills it or is gone itself
		return
	}
	for _, c := range []struct {
		name string
		end  func(child *exec.Cmd, stdin io.Closer) error
	}{
		{"the test binary is killed", func(child *exec.Cmd, _ io.Closer) error { return child.Process.Kill() }},
		{"the test that started it is gone", func(_ *exec.Cmd, stdin io.Closer) error { return stdin.Close() }},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			pidFile := filepath.Join(dir, "group")
			child := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestPrePushStandInsEndWithTheTestBinary$") //nolint:gosec // this test binary
			child.Env = append(os.Environ(), childEnv+"="+pidFile, "TMPDIR="+dir)
			stdin, err := child.StdinPipe()
			if err != nil {
				t.Fatal(err)
			}
			if err := child.Start(); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = child.Process.Kill(); _ = child.Wait() })
			waitFor(t, pidFile)
			data, err := os.ReadFile(pidFile) //nolint:gosec // in the test's temp dir
			if err != nil {
				t.Fatal(err)
			}
			group, err := strconv.Atoi(string(data))
			if err != nil || group <= 1 {
				t.Fatalf("the hook's process group %q: %v", data, err)
			}
			t.Cleanup(func() { _ = syscall.Kill(-group, syscall.SIGKILL) })
			if err := syscall.Kill(-group, 0); err != nil {
				t.Fatalf("the hook doesn't run before the end: %v", err)
			}
			if err := c.end(child, stdin); err != nil {
				t.Fatal(err)
			}
			for deadline := time.Now().Add(10 * time.Second); syscall.Kill(-group, 0) == nil; time.Sleep(20 * time.Millisecond) {
				if time.Now().After(deadline) {
					t.Fatal("the hook's process group is still there")
				}
			}
		})
	}
}
