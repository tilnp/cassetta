package settings_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/domain/timeframe"
	"github.com/tilnp/cassetta/internal/services/settings"
)

func TestSetGuestTimeframesRoundTrips(t *testing.T) {
	svc := settings.NewService(seededStore(t))
	for _, tc := range []struct {
		in   []string
		want []timeframe.Kind
	}{
		{[]string{"all-time", "day", "last-7-days"}, []timeframe.Kind{"last-7-days", "day", "all-time"}}, // canonical order
		{[]string{}, []timeframe.Kind{}}, // guests see no statistics
		{
			[]string{"last-7-days", "last-30-days", "last-365-days", "day", "week", "month", "year", "custom", "all-time"},
			timeframe.Kinds(),
		},
	} {
		got, err := svc.SetGuestTimeframes(admin(t), tc.in)
		if err != nil || !reflect.DeepEqual(got, tc.want) {
			t.Fatalf("SetGuestTimeframes(%v) = %v, %v; want %v", tc.in, got, err, tc.want)
		}
		read, err := svc.Read(admin(t))
		if err != nil || !reflect.DeepEqual(read.GuestTimeframes, tc.want) {
			t.Fatalf("Read after %v: %v, %v", tc.in, read.GuestTimeframes, err)
		}
	}
}

func TestSetGuestTimeframesValidates(t *testing.T) {
	svc := settings.NewService(seededStore(t))
	cases := []struct {
		in   []string
		want []errs.FieldError
	}{
		{[]string{"year", "decade"}, []errs.FieldError{{Path: "/guestTimeframes/1", Rule: "enum"}}},
		{[]string{"year", "Year", "year"}, []errs.FieldError{
			{Path: "/guestTimeframes/1", Rule: "enum"}, {Path: "/guestTimeframes/2", Rule: "uniqueItems"},
		}},
		{nil, []errs.FieldError{{Path: "/guestTimeframes", Rule: "required"}}},
	}
	for _, tc := range cases {
		_, err := svc.SetGuestTimeframes(admin(t), tc.in)
		var ve *errs.ValidationError
		if !errors.As(err, &ve) || !reflect.DeepEqual(ve.Fields, tc.want) {
			t.Fatalf("SetGuestTimeframes(%q) = %v, want %v", tc.in, err, tc.want)
		}
	}
	read, err := svc.Read(admin(t))
	if err != nil || !reflect.DeepEqual(read.GuestTimeframes, timeframe.DefaultGuestKinds()) {
		t.Fatalf("an invalid change was stored: %v, %v", read.GuestTimeframes, err)
	}
}

func TestSetGuestTimeframesIsAdminOnly(t *testing.T) {
	svc := settings.NewService(seededStore(t))
	if _, err := svc.SetGuestTimeframes(t.Context(), []string{"day"}); !errors.Is(err, errs.ErrUnauthorized) {
		t.Fatalf("a guest: %v, want ErrUnauthorized", err)
	}
}
