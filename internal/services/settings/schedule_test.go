package settings_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/errs"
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
