package period_test

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/domain/access"
	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/domain/rewind"
	"github.com/tilnp/cassetta/internal/domain/timeframe"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
	"github.com/tilnp/cassetta/internal/services/period"
	"github.com/tilnp/cassetta/internal/services/settings"
)

func seeded(t *testing.T) *sqlite.Store {
	t.Helper()
	db, err := sqlite.Open(t.Context(), filepath.Join(t.TempDir(), "cassetta.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := sqlite.Migrate(t.Context(), db, sqlite.EmbeddedMigrations()); err != nil {
		t.Fatal(err)
	}
	store := sqlite.NewStore(db, sqlite.EmbeddedMigrations())
	if err := settings.Seed(t.Context(), store, time.UTC); err != nil {
		t.Fatal(err)
	}
	return store
}

func asAdmin(t *testing.T) context.Context { return access.WithRole(t.Context(), access.Admin) }

// spec is a parsed timeframe of kind; a custom range spans March 2025, a month.
func spec(t *testing.T, kind timeframe.Kind) timeframe.Spec {
	t.Helper()
	var anchor, from, to string
	switch kind {
	case timeframe.Day:
		anchor = "2025-03-14"
	case timeframe.Week:
		anchor = "2025-W11"
	case timeframe.Month:
		anchor = "2025-03"
	case timeframe.Year:
		anchor = "2025"
	case timeframe.Custom:
		from, to = "2025-03-01", "2025-03-31"
	}
	s, err := timeframe.Parse(kind, anchor, from, to)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func custom(t *testing.T, from, to string) timeframe.Spec {
	t.Helper()
	s, err := timeframe.Parse(timeframe.Custom, "", from, to)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func setGuestKinds(t *testing.T, store *sqlite.Store, kinds ...string) {
	t.Helper()
	if kinds == nil {
		kinds = []string{} // none shown
	}
	if _, err := settings.NewService(store).SetGuestAccess(asAdmin(t), settings.GuestAccessInput{
		Timeframes: kinds, Heatmap: new(bool), ShowMore: new(bool), Rewind: new(rewind.Access),
	}); err != nil {
		t.Fatal(err)
	}
}

// Per kind: a guest may use it only when the setting shows it; the admin always may.
func TestAuthorizePerKind(t *testing.T) {
	store := seeded(t)
	svc := period.NewService(store, period.Options{})
	check := func(shown []timeframe.Kind) {
		t.Helper()
		for _, k := range timeframe.Kinds() {
			err := svc.Authorize(t.Context(), spec(t, k))
			if slices.Contains(shown, k) {
				if err != nil {
					t.Errorf("a guest, %s shown: %v, want allowed", k, err)
				}
			} else if !errors.Is(err, errs.ErrForbidden) {
				t.Errorf("a guest, %s hidden: %v, want ErrForbidden", k, err)
			}
			if err := svc.Authorize(asAdmin(t), spec(t, k)); err != nil {
				t.Errorf("the admin, %s: %v, want allowed", k, err)
			}
		}
	}
	check(timeframe.DefaultGuestKinds())
	setGuestKinds(t, store, "last-24-hours", "custom")
	check([]timeframe.Kind{timeframe.Last24Hours, timeframe.Custom})
	setGuestKinds(t, store)
	check(nil)
	var all []string
	for _, k := range timeframe.GuestKinds() {
		all = append(all, string(k))
	}
	setGuestKinds(t, store, all...)
	check(timeframe.GuestKinds())
}

// The calendar kinds aren't for guests (ADR-0014 amendment 2026-12-29), also where an older version or a backup of one stored them: no
// statistic, not among what the viewer may use, and no cover for them alone. The kinds beside them count as before, the admin has them all, and
// Rewind, which has a setting of its own, stays as it is.
func TestStoredCalendarKindsOpenNothing(t *testing.T) {
	store := seeded(t)
	svc := period.NewService(store, at("2025-03-14T12:00:00Z"))
	before, err := svc.Viewer(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	storeKinds := func(kinds string) {
		t.Helper()
		if err := store.SetSetting(t.Context(), persistence.SettingGuestTimeframes, json.RawMessage(kinds)); err != nil {
			t.Fatal(err)
		}
	}
	storeKinds(`["last-24-hours","last-7-days","last-30-days","last-365-days","day","week","month","year","custom","all-time"]`)
	for _, k := range timeframe.Kinds() {
		calendar := slices.Contains([]timeframe.Kind{timeframe.Day, timeframe.Week, timeframe.Month, timeframe.Year}, k)
		if err := svc.Authorize(t.Context(), spec(t, k)); errors.Is(err, errs.ErrForbidden) != calendar || (err != nil) != calendar {
			t.Errorf("a guest, %s: %v, want refused: %v", k, err, calendar)
		}
		if err := svc.Authorize(asAdmin(t), spec(t, k)); err != nil {
			t.Errorf("the admin, %s: %v", k, err)
		}
	}
	got, err := svc.Viewer(t.Context())
	if want := []timeframe.Kind{"last-24-hours", "last-7-days", "last-30-days", "last-365-days", "custom", "all-time"}; err != nil ||
		!slices.Equal(got.Timeframes, want) {
		t.Errorf("a guest may use %v, %v; want %v", got.Timeframes, err, want)
	}
	if !reflect.DeepEqual(got.Rewind, before.Rewind) || len(got.Rewind) == 0 {
		t.Errorf("Rewind for a guest: %+v, want %+v", got.Rewind, before.Rewind)
	}
	storeKinds(`["day","week","month","year"]`)
	if err := svc.AuthorizeAny(t.Context()); err != nil {
		t.Errorf("covers with Rewind open: %v", err)
	}
	setRewind(t, store, rewind.Access{})
	if err := svc.AuthorizeAny(t.Context()); !errors.Is(err, errs.ErrForbidden) {
		t.Errorf("covers with nothing open but calendar kinds: %v, want ErrForbidden", err)
	}
}

func TestAuthorizeRefusesAnUnknownKind(t *testing.T) {
	svc := period.NewService(seeded(t), period.Options{})
	for _, ctx := range []context.Context{t.Context(), asAdmin(t)} {
		for _, k := range []timeframe.Kind{"", "decade", "All-Time"} {
			var ve *errs.ValidationError
			if err := svc.Authorize(ctx, timeframe.Spec{Kind: k}); !errors.As(err, &ve) ||
				ve.Fields[0] != (errs.FieldError{Path: "timeframe", Rule: "enum"}) {
				t.Fatalf("kind %q (%s): %v, want a 400 naming timeframe", k, access.RoleOf(ctx), err)
			}
		}
	}
}

// brokenStore fails or corrupts the guest_timeframes read.
type brokenStore struct {
	persistence.SettingsStore
	value json.RawMessage
	err   error
}

func (b brokenStore) Setting(context.Context, string) (json.RawMessage, error) { return b.value, b.err }

// Fail closed: when the setting can't be read, a guest is refused with an error (a 500), never let through. A kind
// the binary doesn't know in the stored list shows nothing.
func TestAuthorizeFailsClosed(t *testing.T) {
	for name, st := range map[string]brokenStore{
		"read fails": {err: errors.New("database is locked")},
		"unset":      {err: errs.ErrNotFound},
		"not JSON":   {value: json.RawMessage(`[`)},
		"not a list": {value: json.RawMessage(`"all-time"`)},
	} {
		t.Run(name, func(t *testing.T) {
			err := period.NewService(st, period.Options{}).Authorize(t.Context(), spec(t, timeframe.AllTime))
			var ve *errs.ValidationError
			if err == nil || errors.Is(err, errs.ErrNotFound) || errors.As(err, &ve) {
				t.Fatalf("Authorize = %v, want an internal error", err)
			}
			if err := period.NewService(st, period.Options{}).Authorize(asAdmin(t), spec(t, timeframe.Day)); err != nil {
				t.Fatalf("the admin reads no setting: %v", err)
			}
		})
	}
	st := brokenStore{value: json.RawMessage(`["decade","all-time"]`)}
	if err := period.NewService(st, period.Options{}).Authorize(t.Context(), spec(t, timeframe.AllTime)); err != nil {
		t.Fatalf("a known kind next to an unknown one: %v", err)
	}
}

// A guest's custom range is whole calendar months (ADR-0014 amendment 2026-12-13, open question 34); any other is
// refused even when custom ranges are shown, a month-long one included, and one into the future from a month's
// first day is allowed like the month kind. The admin may use any range.
func TestAuthorizeGuestCustomRangeIsWholeMonths(t *testing.T) {
	store := seeded(t)
	setGuestKinds(t, store, "custom")
	svc := period.NewService(store, period.Options{})
	for _, c := range []struct {
		from, to string
		allowed  bool
	}{
		{"2025-03-01", "2025-03-31", true},
		{"2025-03-01", "2025-12-31", true},
		{"2026-12-01", "2027-01-31", true}, // past today, from a month's first day
		{"2025-03-14", "2025-04-13", false},
		{"2025-03-02", "2025-12-31", false},
		{"2025-03-01", "2025-12-30", false},
		{"2025-03-14", "2025-03-14", false},
	} {
		err := svc.Authorize(t.Context(), custom(t, c.from, c.to))
		if c.allowed && err != nil {
			t.Errorf("a guest, %s to %s: %v, want allowed", c.from, c.to, err)
		}
		if !c.allowed && !errors.Is(err, errs.ErrForbidden) {
			t.Errorf("a guest, %s to %s: %v, want ErrForbidden", c.from, c.to, err)
		}
		if err := svc.Authorize(asAdmin(t), custom(t, c.from, c.to)); err != nil {
			t.Errorf("the admin, %s to %s: %v, want allowed", c.from, c.to, err)
		}
	}
}

func setGuestHeatmap(t *testing.T, store *sqlite.Store, on bool) {
	t.Helper()
	v, _ := json.Marshal(on)
	if err := store.SetSetting(t.Context(), persistence.SettingGuestHeatmap, v); err != nil {
		t.Fatal(err)
	}
}

// A cover belongs to no timeframe: a guest needs any one of them or any kind of Rewind open, the admin none. It fails closed.
func TestAuthorizeAny(t *testing.T) {
	for name, tc := range map[string]struct {
		store brokenStore
		want  error // nil: allowed; errs.ErrForbidden; else an internal error
	}{
		"one open":   {store: brokenStore{value: json.RawMessage(`["all-time"]`)}},
		"unset":      {store: brokenStore{err: errs.ErrNotFound}, want: errAny},
		"read fails": {store: brokenStore{err: errors.New("database is locked")}, want: errAny},
		"not a list": {store: brokenStore{value: json.RawMessage(`"all-time"`)}, want: errAny},
	} {
		t.Run(name, func(t *testing.T) {
			svc := period.NewService(tc.store, period.Options{})
			err := svc.AuthorizeAny(t.Context())
			if (err == nil) != (tc.want == nil) || errors.Is(err, errs.ErrForbidden) != errors.Is(tc.want, errs.ErrForbidden) ||
				errors.Is(err, errs.ErrNotFound) {
				t.Errorf("a guest: %v, want %v", err, tc.want)
			}
			if err := svc.AuthorizeAny(asAdmin(t)); err != nil {
				t.Errorf("the admin: %v", err)
			}
		})
	}
}

var errAny = errors.New("an internal error")

func TestAuthorizeAnyCountsRewind(t *testing.T) {
	store := seeded(t)
	svc := period.NewService(store, period.Options{})
	year, month, week := rewind.KindAccess{Enabled: true}, rewind.KindAccess{Enabled: true}, rewind.KindAccess{Enabled: true}
	for _, kinds := range []string{`[]`, `["decade"]`, `["year"]`} {
		if err := store.SetSetting(t.Context(), persistence.SettingGuestTimeframes, json.RawMessage(kinds)); err != nil {
			t.Fatal(err)
		}
		for _, a := range []rewind.Access{{Year: year}, {Month: month}, {Week: week}, {AllTime: true}} {
			setRewind(t, store, a)
			if err := svc.AuthorizeAny(t.Context()); err != nil {
				t.Errorf("%s and %+v: %v", kinds, a, err)
			}
		}
		setRewind(t, store, rewind.Access{SingleDays: true, ListeningHabits: true}) // no period to see them in
		if err := svc.AuthorizeAny(t.Context()); !errors.Is(err, errs.ErrForbidden) {
			t.Errorf("%s and no kind of Rewind: %v, want ErrForbidden", kinds, err)
		}
	}
}

// The heatmap shows plays per day, so a guest sees it only when guest_heatmap is on (on on a new installation since
// 2026-12-14); the admin always does (ADR-0014 amendments 2026-12-13 and 2026-12-14).
func TestAuthorizeHeatmap(t *testing.T) {
	store := seeded(t)
	svc := period.NewService(store, period.Options{})
	if err := svc.AuthorizeHeatmap(t.Context()); err != nil {
		t.Fatalf("a guest, by default: %v, want it allowed", err)
	}
	setGuestHeatmap(t, store, false)
	if err := svc.AuthorizeHeatmap(t.Context()); !errors.Is(err, errs.ErrForbidden) {
		t.Fatalf("a guest, heatmap off: %v, want ErrForbidden", err)
	}
	if err := svc.AuthorizeHeatmap(asAdmin(t)); err != nil {
		t.Fatalf("the admin: %v", err)
	}
	setGuestHeatmap(t, store, true)
	if err := svc.AuthorizeHeatmap(t.Context()); err != nil {
		t.Fatalf("a guest, turned on: %v", err)
	}
	setGuestHeatmap(t, store, false)
	if err := svc.AuthorizeHeatmap(t.Context()); !errors.Is(err, errs.ErrForbidden) {
		t.Fatalf("a guest, turned off: %v, want ErrForbidden", err)
	}
}

// Fail closed: an unreadable guest_heatmap is an error (a 500) for a guest, never the heatmap; the admin reads none.
func TestAuthorizeHeatmapFailsClosed(t *testing.T) {
	for name, st := range map[string]brokenStore{
		"read fails": {err: errors.New("database is locked")},
		"unset":      {err: errs.ErrNotFound},
		"not JSON":   {value: json.RawMessage(`tru`)},
		"not a bool": {value: json.RawMessage(`"true"`)},
		"a null":     {value: json.RawMessage(`null`)},
	} {
		t.Run(name, func(t *testing.T) {
			err := period.NewService(st, period.Options{}).AuthorizeHeatmap(t.Context())
			if err == nil || errors.Is(err, errs.ErrNotFound) || errors.Is(err, errs.ErrForbidden) {
				t.Fatalf("AuthorizeHeatmap = %v, want an internal error", err)
			}
			if err := period.NewService(st, period.Options{}).AuthorizeHeatmap(asAdmin(t)); err != nil {
				t.Fatalf("the admin reads no setting: %v", err)
			}
		})
	}
}

// at is a clock stopped at the instant.
func at(instant string) period.Options {
	now, err := time.Parse(time.RFC3339, instant)
	if err != nil {
		panic(err)
	}
	return period.Options{Now: func() time.Time { return now }}
}

// Viewer answers what the caller may use (ADR-0014 amendment 2026-12-13): the admin every kind, the heatmap and any
// custom range; a guest the guest access settings and custom ranges of whole calendar months; both today's date in
// the configured zone.
func TestViewer(t *testing.T) {
	store := seeded(t)
	svc := period.NewService(store, at("2025-03-14T12:00:00Z"))
	got, err := svc.Viewer(asAdmin(t))
	if want := (period.Viewer{
		Timeframes: timeframe.Kinds(), Heatmap: true, TopListLimit: period.MaxTopListLimit, Today: day(t, "2025-03-14"),
		Rewind: []rewind.Opening{{Kind: timeframe.AllTime}, {Kind: timeframe.Year}, {Kind: timeframe.Month}, {Kind: timeframe.Week}},
	}); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("the admin: %+v, %v; want %+v", got, err, want)
	}
	got, err = svc.Viewer(t.Context())
	year, month := address(t, "2019"), address(t, "2024-02")
	want := period.Viewer{
		Timeframes: timeframe.DefaultGuestKinds(), Heatmap: true, CustomRangeWholeMonths: true, TopListLimit: 10,
		Rewind: []rewind.Opening{{Kind: timeframe.Year, From: &year}, {Kind: timeframe.Month, From: &month}}, Today: day(t, "2025-03-14"),
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("a guest, by default: %+v, %v; want %+v", got, err, want)
	}
	setGuestKinds(t, store, "custom", "last-24-hours")
	setGuestHeatmap(t, store, true)
	setGuestShowMore(t, store, `true`)
	setRewind(t, store, rewind.Access{AllTime: true})
	got, err = svc.Viewer(t.Context())
	want = period.Viewer{
		Timeframes: []timeframe.Kind{timeframe.Last24Hours, timeframe.Custom}, Heatmap: true, CustomRangeWholeMonths: true,
		TopListLimit: 25, Rewind: []rewind.Opening{{Kind: timeframe.AllTime}}, Today: day(t, "2025-03-14"),
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("a guest, changed: %+v, %v; want %+v", got, err, want)
	}
	setGuestKinds(t, store)
	if got, err = svc.Viewer(t.Context()); err != nil || got.Timeframes == nil || len(got.Timeframes) != 0 {
		t.Fatalf("a guest, no kinds: %+v, %v; want an empty list, not nil", got, err)
	}
}

func day(t *testing.T, date string) int64 {
	t.Helper()
	d, err := time.Parse(time.DateOnly, date)
	if err != nil {
		t.Fatal(err)
	}
	return d.Unix() / 86400
}

// Today is the configured zone's date, not UTC's: in Kathmandu (+5:45) the day turns at 18:15 UTC, for both roles.
func TestViewerTodayIsTheZonesDate(t *testing.T) {
	store := seeded(t)
	if err := store.SetSetting(t.Context(), persistence.SettingTimezone, json.RawMessage(`"Asia/Kathmandu"`)); err != nil {
		t.Fatal(err)
	}
	for instant, want := range map[string]string{
		"2025-03-14T18:14:59Z": "2025-03-14",
		"2025-03-14T18:15:00Z": "2025-03-15",
		"2025-12-31T18:15:00Z": "2026-01-01",
	} {
		svc := period.NewService(store, at(instant))
		for role, ctx := range map[string]context.Context{"a guest": t.Context(), "the admin": asAdmin(t)} {
			if v, err := svc.Viewer(ctx); err != nil || v.Today != day(t, want) {
				t.Errorf("%s at %s: today %d, %v; want %s", role, instant, v.Today, err, want)
			}
		}
	}
}

// oneBroken is a seeded store whose one setting fails or is corrupt.
type oneBroken struct {
	persistence.SettingsStore
	key   string
	value json.RawMessage
	err   error
}

func (b oneBroken) Setting(ctx context.Context, key string) (json.RawMessage, error) {
	if key == b.key {
		return b.value, b.err
	}
	return b.SettingsStore.Setting(ctx, key)
}

// Settings are read one by one, each as Setting has it.
func (b oneBroken) Settings(ctx context.Context, keys ...string) (persistence.Settings, error) {
	out := persistence.Settings{}
	for _, key := range keys {
		v, err := b.Setting(ctx, key)
		switch {
		case err == nil:
			out[key] = v
		case !errors.Is(err, errs.ErrNotFound):
			return nil, err
		}
	}
	return out, nil
}

// Fail closed: a viewer whose settings can't be read gets an error (a 500): a guest for any of the guest access
// settings and the zone, the admin for the zone (the only one it reads). An unknown stored kind is left out.
func TestViewerFailsClosed(t *testing.T) {
	store := seeded(t)
	for _, key := range []string{
		persistence.SettingGuestTimeframes, persistence.SettingGuestHeatmap, persistence.SettingGuestRewind, persistence.SettingTimezone,
	} {
		for name, b := range map[string]oneBroken{
			"read fails": {err: errors.New("database is locked")},
			"unset":      {err: errs.ErrNotFound},
			"not JSON":   {value: json.RawMessage(`[`)},
			"wrong type": {value: json.RawMessage(`{}`)},
		} {
			t.Run(key+" "+name, func(t *testing.T) {
				b.SettingsStore, b.key = store, key
				svc := period.NewService(b, period.Options{})
				if v, err := svc.Viewer(t.Context()); err == nil || errors.Is(err, errs.ErrNotFound) {
					t.Fatalf("a guest: %+v, %v; want an internal error", v, err)
				}
				_, err := svc.Viewer(asAdmin(t))
				if key == persistence.SettingTimezone && (err == nil || errors.Is(err, errs.ErrNotFound)) {
					t.Fatalf("the admin, a broken zone: %v; want an internal error", err)
				}
				if key != persistence.SettingTimezone && err != nil {
					t.Fatalf("the admin reads no guest setting: %v", err)
				}
			})
		}
	}
	bad := oneBroken{SettingsStore: store, key: persistence.SettingTimezone, value: json.RawMessage(`"Mars/Olympus"`)}
	if v, err := period.NewService(bad, period.Options{}).Viewer(asAdmin(t)); err == nil {
		t.Fatalf("a zone this binary doesn't know: %+v, want an error", v)
	}
}

func setGuestShowMore(t *testing.T, store *sqlite.Store, value string) {
	t.Helper()
	if err := store.SetSetting(t.Context(), persistence.SettingGuestShowMore, json.RawMessage(value)); err != nil {
		t.Fatal(err)
	}
}

// A top list's cap (ADR-0012 amendment 2026-12-14): the admin has none, a guest's is 10, or 25 with
// guest_show_more. An unreadable setting fails closed for a guest (an error, never a cap), and isn't read for the
// admin.
func TestTopListLimit(t *testing.T) {
	store := seeded(t)
	svc := period.NewService(store, period.Options{})
	limit := func(ctx context.Context) int {
		t.Helper()
		n, err := svc.TopListLimit(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := limit(asAdmin(t)); n != period.NoTopListCap {
		t.Fatalf("the admin: %d", n)
	}
	if n := limit(t.Context()); n != 10 {
		t.Fatalf("a guest, by default: %d, want 10", n)
	}
	setGuestShowMore(t, store, `true`)
	if n := limit(t.Context()); n != 25 {
		t.Fatalf("a guest with show more: %d, want 25", n)
	}
	for _, bad := range []string{`null`, `"yes"`, `1`} {
		setGuestShowMore(t, store, bad)
		if n, err := svc.TopListLimit(t.Context()); err == nil || errors.Is(err, errs.ErrForbidden) {
			t.Fatalf("a guest, guest_show_more %s: %d, %v; want an error (a 500)", bad, n, err)
		}
		if v, err := svc.Viewer(t.Context()); err == nil {
			t.Fatalf("a guest's viewer, guest_show_more %s: %+v, want an error", bad, v)
		}
		if n := limit(asAdmin(t)); n != period.NoTopListCap {
			t.Fatalf("the admin, guest_show_more %s: %d", bad, n)
		}
	}
}
