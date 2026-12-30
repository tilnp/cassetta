package main

import (
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"

	"github.com/tilnp/cassetta/internal/api/gen"
	"github.com/tilnp/cassetta/internal/domain/listen"
	"github.com/tilnp/cassetta/internal/lbfake"
)

// marker is a ListenBrainz username that is nowhere else: in no listen, no file and no text of Cassetta.
const marker = "Xq7MarkerKappa"

// sent is a request, and the answer to it.
type sent struct {
	name string
	reply
}

// naming lists the answers that have username in their body or a header, in any case.
func naming(answers []sent, username string) (out []string) {
	it := regexp.MustCompile(`(?i)` + regexp.QuoteMeta(username))
	for _, a := range answers {
		if it.MatchString(fmt.Sprint(a.header) + a.body) {
			out = append(out, a.name)
		}
	}
	return out
}

// paths are the addresses to ask for of an operation: each value of its enums in turn, the others at their first, and a wrong one.
func paths(path string, op *openapi3.Operation) []string {
	type param struct {
		name, in string
		values   []string
	}
	var params []param
	for _, ref := range op.Parameters {
		p := ref.Value
		values := []string{"1"}
		switch {
		case p.Schema != nil && len(p.Schema.Value.Enum) > 0:
			values = nil
			for _, v := range p.Schema.Value.Enum {
				values = append(values, fmt.Sprint(v))
			}
		case p.Example != nil:
			values = []string{fmt.Sprint(p.Example)}
		case !p.Required:
			continue
		}
		params = append(params, param{p.Name, p.In, append(values, "no-such-value")})
	}
	address := func(at, value int) string {
		out, q := path, url.Values{}
		for i, p := range params {
			v := p.values[0]
			if i == at {
				v = p.values[value]
			}
			if p.in == openapi3.ParameterInPath {
				out = strings.ReplaceAll(out, "{"+p.name+"}", v)
			} else {
				q.Set(p.name, v)
			}
		}
		if len(q) > 0 {
			out += "?" + q.Encode()
		}
		return out
	}
	out := []string{address(-1, 0)}
	for i, p := range params {
		for v := range p.values {
			out = append(out, address(i, v))
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// The ListenBrainz username is the admin's alone (ADR-0012, owner, 2026-12-29). The real server, with everything open to guests,
// answers a guest every operation of the spec, the pages and files, and what it refuses, without it: not in a body, not in a header.
func TestNoAnswerToAGuestHasTheUsername(t *testing.T) {
	setServeEnv(t)
	lb := useFakeLB(t)
	useFakeCAA(t).AddCover(coverMBID)
	addr, stderr, _ := startServe(t)
	base := "http://" + addr
	waitForReady(t, addr, stderr)

	var answers []sent
	ask := func(method, path, cookie, body string) reply {
		t.Helper()
		r := call(t, method, base+path, cookie, body)
		answers = append(answers, sent{method + " " + path, r})
		return r
	}
	in := ask(http.MethodPost, "/api/session", "", `{"password":"`+testAdminPassword+`"}`)
	if in.status != 200 || len(in.cookies) != 1 {
		t.Fatalf("sign-in: %d", in.status)
	}
	cookie := in.cookies[0].Name + "=" + in.cookies[0].Value
	ask(http.MethodGet, "/", "", "") // before the setup

	// The username is where it can be: the account, an import, a failed sync and one that went well.
	if r := call(t, http.MethodPost, base+"/api/setup", cookie, `{"lbUsername":"`+marker+`"}`); r.status != 201 {
		t.Fatalf("setup: %d %s", r.status, r.body)
	}
	r := postExport(t, base+"/api/imports", cookie, coverExport(t, marker))
	if r.status != 202 {
		t.Fatalf("import: %d %s", r.status, r.body)
	}
	if j := pollImport(t, base+r.header.Get("Location"), cookie); j.Status != "ok" || j.Inserted != 1 {
		t.Fatalf("import: %+v", j)
	}
	for _, want := range []string{"failed", "ok"} {
		if want == "ok" {
			lb.AddUser(marker)
			lb.Add(marker, lbfake.ListenJSON(listen.Raw{
				ListenedAt: "1678376068", RecordingMSID: "m", ArtistName: "Artist", TrackName: "Song", ReleaseName: "Album",
				Mapping: listen.Mapping{ReleaseMBID: coverMBID, CAAReleaseMBID: coverMBID},
			}))
		}
		r := call(t, http.MethodPost, base+"/api/syncs", cookie, `{"mode":"incremental"}`)
		if r.status != 202 {
			t.Fatalf("sync: %d %s", r.status, r.body)
		}
		if run := pollSync(t, base+r.header.Get("Location"), cookie); run.Status != want {
			t.Fatalf("sync: %+v, want %s", run, want)
		}
	}
	put(t, base+"/api/settings/guest-access", cookie, `{"timeframes":["last-24-hours","last-7-days","last-30-days","last-365-days","custom","all-time"],
		"heatmap":true,"showMore":true,"rewind":{"allTime":true,"listeningHabits":true,"singleDays":true,
		"year":{"enabled":true,"lookback":0,"unlimited":true},"month":{"enabled":true,"lookback":0,"unlimited":true},"week":{"enabled":true,"lookback":0,"unlimited":true}}}`)

	waitUntil(t, "the cover", func() bool { // computed after the sync's outcome
		return strings.Contains(call(t, http.MethodGet, base+"/api/stats/top-releases?timeframe=all-time", "", "").body, "/api/art/")
	})

	spec, err := gen.GetSpec()
	if err != nil {
		t.Fatal(err)
	}
	answered := map[string]bool{} // the operations with a 2xx answer
	for path, item := range spec.Paths.Map() {
		for method, op := range item.Operations() {
			body := ""
			if op.RequestBody != nil {
				body = "{}"
			}
			for _, address := range paths(path, op) {
				if r := ask(method, address, "", body); r.status/100 == 2 {
					answered[op.OperationID] = true
				}
			}
		}
	}
	// What the parameters' first values don't reach.
	for _, path := range []string{
		"/api/stats/totals?timeframe=custom&from=2023-03-01&to=2023-03-31", "/api/stats/totals?timeframe=custom&from=2023-03-02&to=2023-03-03",
		"/api/rewind/all", "/api/rewind/2023", "/api/rewind/2023-03", "/api/rewind/2023-W10", "/api/rewind/2010", "/api/rewind/9999", "/api/rewind/x",
		"/api/none", "/api/settings/none", "/api/%FF",
	} {
		if r := ask(http.MethodGet, path, "", ""); r.status == 200 && strings.HasPrefix(path, "/api/rewind/") {
			answered["GetRewind"] = true
		}
	}
	covers := map[string]bool{}
	for _, a := range slices.Clone(answers) {
		for _, m := range regexp.MustCompile(`/api/art/[^"]+`).FindAllString(a.body, -1) {
			covers[strings.ReplaceAll(m, `\u0026`, "&")] = true
		}
	}
	for path := range covers {
		if r := ask(http.MethodGet, path, "", ""); r.status == 200 {
			answered["GetCover"] = true
		}
	}
	// Refusals of the server itself, the pages, and the files they are made of.
	// A guest who signs in is one until the answer: that has nothing either.
	if r := ask(http.MethodPost, "/api/session", "", `{"password":"`+testAdminPassword+`"}`); r.status != 200 {
		t.Errorf("sign-in after the setup: %d", r.status)
	}
	ask(http.MethodPost, "/api/session", "", `{"password":"wrong"}`)
	ask(http.MethodPost, "/api/session", "", `{`)
	ask(http.MethodPut, "/api/session", "", `{}`)
	ask(http.MethodPost, "/about", "", "")
	ask(http.MethodGet, "/assets/none.js", "", "")
	files := map[string]bool{}
	for _, path := range []string{"/", "/index.html", "/about", "/login", "/setup", "/rewind/2023", "/settings", "/settings/account", "/settings/info", "/no/such/page"} {
		r := ask(http.MethodGet, path, "", "")
		if r.status != 200 {
			t.Errorf("GET %s: %d", path, r.status)
		}
		for _, m := range regexp.MustCompile(`"(/assets/[^"]+)"`).FindAllStringSubmatch(r.body, -1) {
			files[m[1]] = true
		}
	}
	for path := range files {
		ask(http.MethodGet, path, "", "")
	}

	for _, name := range naming(answers, marker) {
		t.Errorf("a guest reads the username in the answer to %s", name)
	}
	// It looked at real answers: each public operation gave one, and the files are there.
	public := []string{
		"GetLivez", "GetReadyz", "GetSession", "Logout", "GetSetup", "GetViewer", "GetTopArtists", "GetTopTracks", "GetTopReleases", "GetHeatmap", "GetTotals",
		"GetStreaks", "GetRewindPeriods", "GetRewind", "GetCover",
	}
	if got := slices.Sorted(maps.Keys(answered)); !slices.Equal(got, slices.Sorted(slices.Values(public))) {
		t.Errorf("a guest was answered\n%q, want\n%q", got, public)
	}
	if len(files) < 3 {
		t.Errorf("only the files %v", files)
	}

	// And it finds the username where it is.
	var admins []sent
	for _, path := range []string{"/api/viewer", "/api/settings"} {
		admins = append(admins, sent{path, call(t, http.MethodGet, base+path, cookie, "")})
	}
	if got := naming(admins, "XQ7mARKERkAPPA"); !slices.Equal(got, []string{"/api/settings"}) {
		t.Errorf("the admin reads it in %q", got)
	}
	header := reply{header: http.Header{"X-Any": {"of " + marker}}}
	if got := naming([]sent{{"a header", header}}, marker); len(got) != 1 {
		t.Error("a header with it isn't found")
	}
}
