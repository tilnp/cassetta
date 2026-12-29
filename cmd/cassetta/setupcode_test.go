package main

import (
	"io"
	"net/http"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"
)

// setupCodeOf waits for the code in the log of a new installation.
func setupCodeOf(t *testing.T, stderr *syncBuffer) string {
	t.Helper()
	code, _ := waitForLog(t, stderr, setupCodeMsg)["setupCode"].(string)
	return code
}

func setFirstPassword(t *testing.T, base, code string) reply {
	t.Helper()
	return call(t, http.MethodPost, base+"/api/setup/password", "", `{"code":"`+code+`","password":"`+testAdminPassword+`"}`)
}

// A new installation from its first start: the code is in one log line and nowhere else, whatever is asked. Interrupted after the password, the
// setup goes on with the sign-in, also after a restart, and never asks for a code again (ADR-0015).
func TestServeSetsUpANewInstallation(t *testing.T) {
	serveEnvOf(t, t.TempDir())
	t.Setenv("CASSETTA_LOG_LEVEL", "debug")
	addr, stderr, stop := startServe(t)
	base := "http://" + addr
	code := setupCodeOf(t, stderr)
	waitForReady(t, addr, stderr) // the setup being open holds nothing up
	var answers strings.Builder
	ask := func(want int, r reply) reply {
		t.Helper()
		answers.WriteString(r.body)
		for k, v := range r.header {
			answers.WriteString(k + strings.Join(v, ""))
		}
		if r.status != want {
			t.Errorf("%d %s, want %d", r.status, r.body, want)
		}
		return r
	}
	for _, path := range []string{"/", "/api/session", "/api/viewer", "/readyz", "/livez"} {
		ask(200, call(t, http.MethodGet, base+path, "", ""))
	}
	const needed, set = `{"complete":false,"passwordNeeded":true,"secureCookies":true}`, `{"complete":false,"passwordNeeded":false,"secureCookies":true}`
	if r := ask(200, call(t, http.MethodGet, base+"/api/setup", "", "")); r.body != needed {
		t.Errorf("a new installation: %s", r.body)
	}
	ask(401, call(t, http.MethodPost, base+"/api/setup", "", `{"lbUsername":"rob"}`))
	ask(401, call(t, http.MethodPost, base+"/api/session", "", `{"password":"`+testAdminPassword+`"}`))
	ask(401, setFirstPassword(t, base, "0000-0000-0000-0000-0000-0000"))
	r := ask(200, setFirstPassword(t, base, code))
	if len(r.cookies) != 1 {
		t.Fatalf("%d cookies, want the session's", len(r.cookies))
	}
	cookie := r.cookies[0].Name + "=" + r.cookies[0].Value
	if got := role(t, base, cookie); got != `{"role":"admin"}` {
		t.Errorf("the session: %s", got)
	}
	ask(409, setFirstPassword(t, base, code))
	stop()
	log := stderr.String()

	addr, stderr, stop = startServe(t)
	base = "http://" + addr
	waitForReady(t, addr, stderr)
	if r := ask(200, call(t, http.MethodGet, base+"/api/setup", "", "")); r.body != set {
		t.Errorf("after the restart: %s", r.body)
	}
	ask(409, setFirstPassword(t, base, code))
	if got := role(t, base, cookie); got != `{"role":"admin"}` {
		t.Errorf("the session after the restart: %s", got)
	}
	ask(201, call(t, http.MethodPost, base+"/api/setup", login(t, base), `{"lbUsername":"rob"}`))
	stop()
	if strings.Contains(stderr.String(), "setupCode") {
		t.Errorf("a code once a password is set: %s", stderr)
	}
	log += stderr.String()
	if strings.Count(log, `"setupCode"`) != 1 || strings.Count(log, code) != 1 {
		t.Errorf("the code isn't in one line: %s", log)
	}
	plain := strings.ReplaceAll(code, "-", "")
	for _, secret := range []string{plain, testAdminPassword, "$argon2id"} {
		if strings.Contains(log, secret) {
			t.Errorf("the log holds %q", secret)
		}
	}
	for _, secret := range []string{code, plain, testAdminPassword, "$argon2id"} {
		if strings.Contains(answers.String(), secret) {
			t.Errorf("an answer holds %q", secret)
		}
	}
}

// Every start of a new installation makes a new code, which ends the last one's, and shows it at the lowest log level too.
func TestTheSetupCodeIsNewAtEveryStart(t *testing.T) {
	serveEnvOf(t, t.TempDir())
	t.Setenv("CASSETTA_LOG_LEVEL", "error")
	codeOfAStart := func() string {
		var stderr syncBuffer // no "listening" line at this level, so not startServe
		exit := make(chan int, 1)
		go func() { exit <- run([]string{"serve"}, io.Discard, &stderr) }()
		code := setupCodeOf(t, &stderr)
		if err := syscall.Kill(os.Getpid(), syscall.SIGTERM); err != nil {
			t.Fatal(err)
		}
		select {
		case c := <-exit:
			if c != 0 {
				t.Fatalf("exit code = %d: %s", c, &stderr)
			}
		case <-time.After(10 * time.Second):
			t.Fatal("serve did not stop")
		}
		return code
	}
	first, second := codeOfAStart(), codeOfAStart()
	if first == second || len(first) != len("XXXX-XXXX-XXXX-XXXX-XXXX-XXXX") {
		t.Errorf("codes %q and %q", first, second)
	}
	t.Setenv("CASSETTA_LOG_LEVEL", "info")
	addr, stderr, _ := startServe(t)
	base := "http://" + addr
	third := setupCodeOf(t, stderr)
	for _, old := range []string{first, second} {
		if r := setFirstPassword(t, base, old); r.status != 401 {
			t.Errorf("a code of an earlier start: %d, want 401", r.status)
		}
	}
	if r := setFirstPassword(t, base, third); r.status != 200 {
		t.Errorf("this start's code: %d %s", r.status, r.body)
	}
}
