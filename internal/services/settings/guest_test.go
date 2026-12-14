package settings_test

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"reflect"
	"slices"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/domain/timeframe"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/persistence/sqlite"
	"github.com/tilnp/cassetta/internal/services/settings"
)

func on(b bool) *bool { return &b }

// The guest access round-trips: kinds in canonical order, the heatmap and show more as sent (ADR-0014 amendments
// 2026-12-13 and 2026-12-14).
func TestSetGuestAccessRoundTrips(t *testing.T) {
	svc := settings.NewService(seededStore(t))
	for _, tc := range []struct {
		in   settings.GuestAccessInput
		want settings.GuestAccess
	}{
		{
			settings.GuestAccessInput{
				Timeframes: []string{"all-time", "day", "last-7-days"}, Heatmap: on(true), ShowMore: on(true),
			},
			settings.GuestAccess{
				Timeframes: []timeframe.Kind{"last-7-days", "day", "all-time"}, Heatmap: true, ShowMore: true,
			},
		},
		{ // guests see no statistics
			settings.GuestAccessInput{Timeframes: []string{}, Heatmap: on(false), ShowMore: on(false)},
			settings.GuestAccess{Timeframes: []timeframe.Kind{}},
		},
		{
			settings.GuestAccessInput{Timeframes: []string{
				"last-24-hours", "last-7-days", "last-30-days", "last-365-days", "day", "week", "month", "year", "custom",
				"all-time",
			}, Heatmap: on(true), ShowMore: on(false)},
			settings.GuestAccess{Timeframes: timeframe.Kinds(), Heatmap: true},
		},
	} {
		got, err := svc.SetGuestAccess(admin(t), tc.in)
		if err != nil || !reflect.DeepEqual(got, tc.want) {
			t.Fatalf("SetGuestAccess(%+v) = %+v, %v; want %+v", tc.in, got, err, tc.want)
		}
		read, err := svc.Read(admin(t))
		if err != nil || !reflect.DeepEqual(read.GuestAccess, tc.want) {
			t.Fatalf("Read after %+v: %+v, %v", tc.in, read.GuestAccess, err)
		}
	}
}

func TestSetGuestAccessValidates(t *testing.T) {
	svc := settings.NewService(seededStore(t))
	cases := []struct {
		in   settings.GuestAccessInput
		want []errs.FieldError
	}{
		{
			settings.GuestAccessInput{Timeframes: []string{"year", "decade"}, Heatmap: on(true), ShowMore: on(true)},
			[]errs.FieldError{{Path: "/timeframes/1", Rule: "enum"}},
		},
		{
			settings.GuestAccessInput{Timeframes: []string{"year", "Year", "year"}, Heatmap: on(true), ShowMore: on(true)},
			[]errs.FieldError{{Path: "/timeframes/1", Rule: "enum"}, {Path: "/timeframes/2", Rule: "uniqueItems"}},
		},
		{
			settings.GuestAccessInput{Heatmap: on(true), ShowMore: on(true)},
			[]errs.FieldError{{Path: "/timeframes", Rule: "required"}},
		},
		{
			settings.GuestAccessInput{Timeframes: []string{"year"}, ShowMore: on(true)},
			[]errs.FieldError{{Path: "/heatmap", Rule: "required"}},
		},
		{
			settings.GuestAccessInput{Timeframes: []string{"year"}, Heatmap: on(true)},
			[]errs.FieldError{{Path: "/showMore", Rule: "required"}},
		},
		{
			settings.GuestAccessInput{},
			[]errs.FieldError{
				{Path: "/timeframes", Rule: "required"},
				{Path: "/heatmap", Rule: "required"},
				{Path: "/showMore", Rule: "required"},
			},
		},
	}
	for _, tc := range cases {
		_, err := svc.SetGuestAccess(admin(t), tc.in)
		var ve *errs.ValidationError
		if !errors.As(err, &ve) || !reflect.DeepEqual(ve.Fields, tc.want) {
			t.Fatalf("SetGuestAccess(%+v) = %v, want %v", tc.in, err, tc.want)
		}
	}
	read, err := svc.Read(admin(t))
	want := settings.GuestAccess{Timeframes: timeframe.DefaultGuestKinds(), Heatmap: true}
	if err != nil || !reflect.DeepEqual(read.GuestAccess, want) {
		t.Fatalf("an invalid change was stored: %+v, %v", read.GuestAccess, err)
	}
}

func TestSetGuestAccessIsAdminOnly(t *testing.T) {
	svc := settings.NewService(seededStore(t))
	in := settings.GuestAccessInput{Timeframes: []string{"day"}, Heatmap: on(true), ShowMore: on(true)}
	if _, err := svc.SetGuestAccess(t.Context(), in); !errors.Is(err, errs.ErrUnauthorized) {
		t.Fatalf("a guest: %v, want ErrUnauthorized", err)
	}
}

// recording counts the settings writes and can fail the one that writes several.
type recording struct {
	*sqlite.Store
	several [][]string // the keys of each SetSettings
	single  int        // SetSetting calls
	fail    error
}

func (r *recording) SetSettings(ctx context.Context, v map[string]json.RawMessage) error {
	r.several = append(r.several, slices.Sorted(maps.Keys(v)))
	if r.fail != nil {
		return r.fail
	}
	return r.Store.SetSettings(ctx, v)
}

func (r *recording) SetSetting(ctx context.Context, k string, v json.RawMessage) error {
	r.single++
	return r.Store.SetSetting(ctx, k, v)
}

// The three settings are written by one SetSettings (one transaction): a failed write is an internal error, not a client
// one, and the stored access stays as it was.
func TestSetGuestAccessWritesAllAtOnce(t *testing.T) {
	rec := &recording{Store: seededStore(t)}
	svc := settings.NewService(rec)
	in := settings.GuestAccessInput{Timeframes: []string{"day"}, Heatmap: on(true), ShowMore: on(true)}
	if _, err := svc.SetGuestAccess(admin(t), in); err != nil {
		t.Fatal(err)
	}
	want := [][]string{{persistence.SettingGuestHeatmap, persistence.SettingGuestShowMore, persistence.SettingGuestTimeframes}}
	if !reflect.DeepEqual(rec.several, want) || rec.single != 0 {
		t.Fatalf("writes: SetSettings %v, SetSetting %d; want one SetSettings of the three", rec.several, rec.single)
	}
	rec.fail = errors.New("disk full")
	_, err := svc.SetGuestAccess(admin(t), settings.GuestAccessInput{Timeframes: []string{}, Heatmap: on(false), ShowMore: on(false)})
	var ve *errs.ValidationError
	if err == nil || errors.As(err, &ve) || errors.Is(err, errs.ErrNotFound) {
		t.Fatalf("a failed write: %v, want an internal error", err)
	}
	read, err := svc.Read(admin(t))
	if err != nil || !reflect.DeepEqual(read.GuestAccess, settings.GuestAccess{Timeframes: []timeframe.Kind{"day"}, Heatmap: true, ShowMore: true}) {
		t.Fatalf("after a failed write: %+v, %v", read.GuestAccess, err)
	}
}
