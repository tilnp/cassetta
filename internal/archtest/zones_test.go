package archtest_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/tilnp/cassetta/internal/archtest"
)

// TestModuleLoadsZonesOnlyInDomainTime is the lint test of ADR-0014: zone rules come only from domain/time's
// embedded tz database, so nothing else calls time.LoadLocation (which prefers $ZONEINFO and the system zoneinfo) or
// time.LoadLocationFromTZData (rules from any bytes), uses time.Local or calls a time's Local or Location method
// (the host's zone), or imports time/tzdata, tests included.
func TestModuleLoadsZonesOnlyInDomainTime(t *testing.T) {
	root := filepath.Join("..", "..")
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		t.Fatalf("module root: %v", err)
	}
	v, err := archtest.CheckZoneLoading(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range v {
		t.Error(x)
	}
}

func TestCheckZoneLoadingReportsEachUse(t *testing.T) {
	got, err := archtest.CheckZoneLoading("testdata/zones")
	if err != nil {
		t.Fatal(err)
	}
	var s []string
	for _, v := range got {
		s = append(s, v.String())
	}
	want := []string{
		"cmd/tool/main.go:5 uses time/tzdata",
		"internal/api/dot.go:6 uses time.LoadLocation",
		"internal/domain/timeextra/extra.go:5 uses time.LoadLocation",
		"internal/services/ingest/data.go:5 uses time.LoadLocationFromTZData",
		"internal/services/ingest/data.go:7 uses time.Local",
		"internal/services/ingest/zone_test.go:5 uses time.LoadLocation",
		"internal/services/stats/host.go:5 uses Local()",
		"internal/services/stats/host.go:7 uses Location()",
		"internal/services/stats/host.go:9 uses Local()",
	}
	for i := range want {
		want[i] = archtest.RuleZonesOnlyInDomainTime + ": " + want[i]
	}
	if !slices.Equal(s, want) {
		t.Errorf("CheckZoneLoading =\n%v\nwant\n%v", s, want)
	}
}

func TestCheckZoneLoadingFailsWithNothingChecked(t *testing.T) {
	if _, err := archtest.CheckZoneLoading(t.TempDir()); err == nil {
		t.Fatal("CheckZoneLoading on an empty root returned no error")
	}
}
