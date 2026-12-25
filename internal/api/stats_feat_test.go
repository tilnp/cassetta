package api_test

import (
	"encoding/json"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/access"
	domainlisten "github.com/tilnp/cassetta/internal/domain/listen"
	"github.com/tilnp/cassetta/internal/domain/rewind"
	"github.com/tilnp/cassetta/internal/services/settings"
)

// hiddenFeatListens are the feat. forms that once named a hidden artist to a guest (areas A5 and A11; ADR-0012):
// artist, track and release, the hidden artist always "Hidden". Each track is a song of its own, so each is a top
// track and its release a top release.
var hiddenFeatListens = [][3]string{
	// The A5 forms in a title (and a release title).
	{"Visible", "One （feat. Hidden）", "One （feat. Hidden）"},
	{"Visible", "Two ( feat. Hidden )", "Two ( feat. Hidden )"},
	{"Visible", "Three (feat. Hidden", "Three (feat. Hidden"},
	{"Visible", "Four (Remix feat. Hidden)", "Four (Remix feat. Hidden)"},
	{"Visible", "Five (Mix (feat. Hidden))", "Five (Mix (feat. Hidden))"},
	{"Visible", "Six feat.Hidden", "Six feat.Hidden"},
	{"Visible", "Seven (feat. Other)feat. Hidden", "Seven (feat. Other)feat. Hidden"},
	{"Visible", "Eight feat. (Hidden)", "Eight feat. (Hidden)"},
	// Nesting, and the forms combined.
	{"Visible", "Nine (feat. Other (feat. Hidden))", "Nine (feat. Other (feat. Hidden))"},
	{"Visible", "Ten [Club Mix ft. Other （feat.Hidden）]", "Ten [Club Mix ft. Other （feat.Hidden）]"},
	{"Visible", "(feat. Other) - (feat. Hidden) - Eleven", "(feat. Other) - (feat. Hidden) - Eleven"},
	// A bracketed name after another part (A5 re-review).
	{"Visible", "Sixteen feat. Other feat. (Hidden)", "Sixteen feat. Other feat. (Hidden)"},
	{"Visible", "feat. Other feat. (Hidden)", "feat. Other feat. (Hidden)"},
	{"Alpha feat. Beta feat. (Hidden)", "Seventeen", "LP 17"},
	// A repeated feat. word (A5 re-review).
	{"Visible", "Eighteen feat. feat. Hidden", "Eighteen feat. feat. Hidden"},
	{"Visible", "Nineteen (feat. ft. Hidden)", "Nineteen (feat. ft. Hidden)"},
	{"Visible", "Twenty-three (feat.feat.Hidden)", "Twenty-three (feat.feat.Hidden)"},
	{"Alpha feat.feat.Hidden", "Twenty-four", "LP 24"},
	// A separator at a name's edge (A5 re-review).
	{"Visible", "Twenty (feat. Hidden & (feat. Other))", "Twenty (feat. Hidden & (feat. Other))"},
	{"Alpha feat. Hidden, ", "Twenty-one", "LP 21"},
	{"Alpha (feat. Other), Hidden, ", "Twenty-two", "LP 22"},
	// The A11 forms in an artist name; the release artist is the album artist.
	{"Alpha (feat. Hidden)", "Twelve (feat. Hidden ft. Other (Live))", "LP 12"},   // and a tail inside a part
	{"Alpha [feat. Hidden]", "Thirteen feat. (Hidden ft. Other (Live))", "LP 13"}, // and a tail in a taken group
	{"Alpha （feat. Hidden）", "Fourteen", "LP 14"},
	{"Alpha (feat. Beta (feat. Hidden))", "Fifteen", "LP 15"},
	// CJK brackets (owner decision 2026-12-22): in a title, a release title and an artist name.
	{"Visible", "Twenty-five 【feat. Hidden】", "Twenty-five 【feat. Hidden】"},
	{"Visible", "Twenty-six 〔ft. Hidden〕 - Remix", "Twenty-six 〔ft. Hidden〕"},
	{"Visible", "Twenty-seven 【feat. Other】feat. Hidden", "Twenty-seven 【feat. Hidden"},
	{"Visible", "Twenty-eight feat.【Hidden】", "Twenty-eight (Mix 〔feat. Hidden〕)"},
	{"Visible", "Twenty-nine 【Mix ［feat. Hidden］】", "Twenty-nine ［feat. Hidden］"},
	{"Alpha 【feat. Hidden】", "Thirty", "LP 30"},
	{"Alpha〔feat. Hidden〕, Beta", "Thirty-one", "LP 31 〔feat. Hidden〕"},
}

// hiddenName matches the hidden artist's name in any case.
var hiddenName = regexp.MustCompile(`(?i)hidden`)

// guestTopListCap is the most entries a guest's top list holds, with guest_show_more on (ADR-0012).
const guestTopListCap = 25

// TestStatsFeatFormsNeverNameAHiddenArtistToGuests: through the API a guest's top artists, tracks and releases
// name the hidden artist nowhere in the response body, whatever feat. form names it (ADR-0012; areas A5 and A11),
// and every entry is still listed; the admin's tracks all credit it. The forms run in chunks of at most
// guestTopListCap, each in a database of its own, so no entry is cut off by the cap.
func TestStatsFeatFormsNeverNameAHiddenArtistToGuests(t *testing.T) {
	for i, chunk := 0, 0; i < len(hiddenFeatListens); i, chunk = i+guestTopListCap, chunk+1 {
		listens := hiddenFeatListens[i:min(i+guestTopListCap, len(hiddenFeatListens))]
		t.Run("chunk "+strconv.Itoa(chunk), func(t *testing.T) { checkHiddenFeatListens(t, listens) })
	}
}

func checkHiddenFeatListens(t *testing.T, listens [][3]string) {
	h, store := statsAPI(t, "Hidden", func(tz *time.Location) []domainlisten.Raw {
		jan1 := time.Date(2025, 1, 1, 12, 0, 0, 0, tz).Unix()
		raws := []domainlisten.Raw{{ // the hidden artist's own track, so it is an artist of its own
			ListenedAt: json.Number(strconv.FormatInt(jan1, 10)), RecordingMSID: "msid-own",
			ArtistName: "Hidden", TrackName: "Own", ReleaseName: "Own LP",
		}}
		for i, l := range listens {
			ts := strconv.FormatInt(jan1+int64(i+1)*3_600, 10)
			raws = append(raws, domainlisten.Raw{
				ListenedAt: json.Number(ts), RecordingMSID: "msid-" + ts,
				ArtistName: l[0], TrackName: l[1], ReleaseName: l[2], DurationMS: 200_000,
			})
		}
		return raws
	})
	// Up to guestTopListCap entries for a guest, so none is cut off by the top-10 cap.
	if _, err := settings.NewService(store).SetGuestAccess(access.WithRole(t.Context(), access.Admin),
		settings.GuestAccessInput{Timeframes: []string{"all-time"}, Heatmap: new(true), ShowMore: new(true), Rewind: new(rewind.Access)}); err != nil {
		t.Fatal(err)
	}
	get := func(op string, asAdmin bool) []byte {
		t.Helper()
		r := newReq(t, http.MethodGet, "/api/stats/"+op+"?timeframe=all-time&limit="+strconv.Itoa(guestTopListCap), nil)
		if asAdmin {
			r = asAdminReq(r)
		}
		rec := serve(t, h, r)
		validateResponse(t, r, rec)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: %d", op, rec.Code)
		}
		return rec.Body.Bytes()
	}
	for _, op := range []string{"top-artists", "top-tracks", "top-releases"} {
		if body := get(op, false); hiddenName.Match(body) {
			t.Errorf("a guest's %s names the hidden artist: %s", op, body)
		}
	}
	var tracks struct {
		Tracks []struct {
			Name   string
			Credit []struct{ Name string }
		}
	}
	if err := json.Unmarshal(get("top-tracks", false), &tracks); err != nil {
		t.Fatal(err)
	}
	if len(tracks.Tracks) != len(listens) {
		t.Errorf("a guest sees %d tracks, want %d", len(tracks.Tracks), len(listens))
	}
	if err := json.Unmarshal(get("top-tracks", true), &tracks); err != nil {
		t.Fatal(err)
	}
	// The hidden artist's own track is out of the charts for the admin too (ADR-0012).
	if len(tracks.Tracks) != len(listens) {
		t.Errorf("the admin sees %d tracks, want %d", len(tracks.Tracks), len(listens))
	}
	for _, tr := range tracks.Tracks {
		if !slices.ContainsFunc(tr.Credit, func(a struct{ Name string }) bool { return a.Name == "Hidden" }) {
			t.Errorf("the admin's %q credits %+v, want the hidden artist among them", tr.Name, tr.Credit)
		}
	}
}
