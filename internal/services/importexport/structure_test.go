package importexport

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/persistence"
)

// zipOf writes the files (name, data) in order, stored, so their bytes can be found and corrupted.
func zipOf(t *testing.T, files ...[2]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, file := range files {
		f, err := w.CreateHeader(&zip.FileHeader{Name: file[0], Method: zip.Store})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write([]byte(file[1])); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// refusedCleanly checks a refused Start left nothing: no temp file, the lock free, no job, no listen.
func refusedCleanly(t *testing.T, f fixture) {
	t.Helper()
	if names := tmpFiles(t, f.svc.opts.TmpDir); len(names) != 0 || !f.lockFree(t) {
		t.Fatalf("left %q, or the lock held", names)
	}
	if n := f.count(t, "SELECT (SELECT count(*) FROM import_jobs) + (SELECT count(*) FROM listens)"); n != 0 {
		t.Fatalf("%d jobs and listens written", n)
	}
}

// The archive must be an export, checked in the request (ADR-0018): a user.json naming a valid username.
func TestStartRefusesAZipThatIsNoExport(t *testing.T) {
	month := [2]string{"listens/2023/3.jsonl", line(1678376068, "Artist A", "Song 1") + "\n"}
	user := func(data string) [2]string { return [2]string{"user.json", data} }
	cases := map[string][]byte{
		"no user.json":          zipOf(t, month),
		"user.json a directory": zipOf(t, [2]string{"user.json/", ""}, month),
		"user.json no object":   zipOf(t, user(`["rob"]`), month),
		"user.json no JSON":     zipOf(t, user(`{"username": "rob"`), month),
		"no username":           zipOf(t, user(`{"user_id": 7}`), month),
		"an invalid username":   zipOf(t, user(`{"username": " rob"}`), month),
		"an oversize user.json": zipOf(t, user(fmt.Sprintf(`{"username": "rob", "x": %q}`, strings.Repeat("x", 64<<10))), month),
	}
	for name, data := range cases {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			_, err := f.svc.Start(adminCtx(t), bytes.NewReader(data), false)
			wantRule(t, err, "export")
			refusedCleanly(t, f)
		})
	}
}

// A user.json that can't be read (here its stored bytes fail their checksum) is a broken archive.
func TestStartRefusesAnUnreadableUserJSON(t *testing.T) {
	f := newFixture(t)
	data := zipOf(t, [2]string{"user.json", `{"username": "rob"}`})
	i := bytes.Index(data, []byte(`"rob"`))
	data[i+1] = 'R'
	_, err := f.svc.Start(adminCtx(t), bytes.NewReader(data), false)
	wantRule(t, err, "archive")
	refusedCleanly(t, f)
}

// noAccount is a store without a current account.
type noAccount struct{ Store }

func (noAccount) CurrentAccount(context.Context) (persistence.Account, error) {
	return persistence.Account{}, fmt.Errorf("test: %w", errs.ErrNotFound)
}

// Without a current account (setup not done) there is nothing to import into: a 409, before the body is read.
func TestStartNeedsACurrentAccount(t *testing.T) {
	f := newFixture(t)
	f.svc.store = noAccount{f.svc.store}
	body := &countingBody{r: bytes.NewReader(sample(t))}
	_, err := f.svc.Start(adminCtx(t), body, false)
	if !errors.Is(err, errs.ErrConflict) || errors.Is(err, errs.ErrNotFound) {
		t.Fatalf("err = %v, want only ErrConflict", err)
	}
	if body.n.Load() != 0 {
		t.Fatalf("read %d bytes", body.n.Load())
	}
	refusedCleanly(t, f)
}
