package settings_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/persistence"
	"github.com/tilnp/cassetta/internal/services/settings"
)

func TestSetSyncScheduleRoundTrips(t *testing.T) {
	svc := settings.NewService(seededStore(t))
	for _, want := range []settings.SyncSchedule{
		{Enabled: false, IntervalHours: 6},
		{Enabled: true, IntervalHours: 1},
		{Enabled: true, IntervalHours: 24},
		{Enabled: false, IntervalHours: 8},
	} {
		got, err := svc.SetSyncSchedule(admin(t), want)
		if err != nil || got != want {
			t.Fatalf("SetSyncSchedule(%+v) = %+v, %v", want, got, err)
		}
		read, err := svc.Read(admin(t))
		if err != nil || read.SyncSchedule != want {
			t.Fatalf("Read after %+v: %+v, %v", want, read.SyncSchedule, err)
		}
	}
}

// Only intervals that divide a day evenly, so runs align to local midnight (the M6 scheduler).
func TestSetSyncScheduleValidatesTheInterval(t *testing.T) {
	svc := settings.NewService(seededStore(t))
	for _, h := range []int{-6, 0, 5, 7, 9, 10, 16, 25, 48} {
		_, err := svc.SetSyncSchedule(admin(t), settings.SyncSchedule{Enabled: true, IntervalHours: h})
		var ve *errs.ValidationError
		if !errors.As(err, &ve) || !reflect.DeepEqual(ve.Fields, []errs.FieldError{{Path: "/intervalHours", Rule: "enum"}}) {
			t.Fatalf("interval %d: %v, want /intervalHours enum", h, err)
		}
	}
	if !reflect.DeepEqual(settings.SyncIntervals(), []int{1, 2, 3, 4, 6, 8, 12, 24}) {
		t.Fatalf("SyncIntervals = %v", settings.SyncIntervals())
	}
	read, err := svc.Read(admin(t))
	if err != nil || read.SyncSchedule != (settings.SyncSchedule{Enabled: true, IntervalHours: 6}) {
		t.Fatalf("an invalid change was stored: %+v, %v", read.SyncSchedule, err)
	}
}

func TestSetSyncScheduleIsAdminOnly(t *testing.T) {
	svc := settings.NewService(seededStore(t))
	if _, err := svc.SetSyncSchedule(t.Context(), settings.SyncSchedule{IntervalHours: 6}); !errors.Is(err, errs.ErrUnauthorized) {
		t.Fatalf("a guest: %v, want ErrUnauthorized", err)
	}
}

// The scheduler reads the schedule and the zone without a role (it runs no request), and a stored change calls the
// hook that wakes it; a refused change doesn't.
func TestSyncConfigAndTheChangeHook(t *testing.T) {
	store := seededStore(t)
	svc := settings.NewService(store)
	changes := 0
	svc.OnScheduleChange(func() { changes++ })
	sch, loc, err := svc.SyncConfig(t.Context())
	if err != nil || sch != settings.DefaultSyncSchedule() || loc.String() != "Europe/Ljubljana" {
		t.Fatalf("SyncConfig = %+v, %v, %v", sch, loc, err)
	}
	want := settings.SyncSchedule{Enabled: false, IntervalHours: 12}
	if _, err := svc.SetSyncSchedule(admin(t), want); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetSyncSchedule(admin(t), settings.SyncSchedule{IntervalHours: 5}); err == nil {
		t.Fatal("interval 5 was stored")
	}
	if sch, _, err := svc.SyncConfig(t.Context()); err != nil || sch != want || changes != 1 {
		t.Fatalf("after a change: %+v, %v, %d hook calls", sch, err, changes)
	}
	if err := store.SetSetting(t.Context(), persistence.SettingTimezone, json.RawMessage(`"Not/AZone"`)); err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.SyncConfig(t.Context()); err == nil {
		t.Fatal("an unknown zone: no error")
	}
}
