package keys_test

import (
	"testing"

	"github.com/tilnp/cassetta/internal/domain/keys"
)

func checkRelease(t *testing.T, cases map[string]string) {
	t.Helper()
	for in, want := range cases {
		if got := keys.Release(in); got != want {
			t.Errorf("Release(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestReleaseLabels(t *testing.T) {
	stripped := []string{
		// Each label of ADR-0010, bracketed and dashed, with and without a year.
		"Album (Deluxe)", "Album - Deluxe", "Album (Deluxe Edition)", "Album [Deluxe Version]", "Album – Deluxe Edition",
		"Album (Super Deluxe)", "Album (Super Deluxe Edition)", "Album - Super Deluxe Edition 2019",
		"Album (Expanded Edition)", "Album - Expanded", "Album (Expanded 2005 Edition)",
		"Album (Remastered)", "Album (2011 Remaster)", "Album - Remastered 2011", "Album [Remastered Edition]",
		"Album (Anniversary Edition)", "Album (10th Anniversary Edition)", "Album (10 Year Anniversary)",
		"Album - 25th Anniversary Edition", "Album (20 Years Anniversary Edition)",
		"Album (Special Edition)", "Album - Special Edition 2012",
		"Album (Collector's Edition)", "Album (Collector’s Edition)", "Album (Collectors Edition)",
		"Album (Bonus Track Version)", "Album (Bonus Tracks)", "Album (Bonus Version)",
		// Added after the export scan (2026-12-05).
		"Album (Complete Edition)", "Album (Ultimate Edition)", "Album (The Deluxe Edition)",
		"Album (2026 Deluxe Edition)", "Album - The Paradise Edition", "Album (Belgian Edition)",
		"Album (The Definitive DJ Deluxe Edition)", "Album - EP", "Album (EP)", "Album - Single", "Album [Single]",
		"ALBUM (DELUXE VERSION)",
		// Stripped from the end repeatedly; nested brackets.
		"Album (Deluxe Edition) [Remastered]", "Album - EP (Deluxe)", "Album (Deluxe (Remastered))",
		"Album [Deluxe (2011 Remaster)]",
	}
	cases := map[string]string{}
	for _, in := range stripped {
		cases[in] = "album"
	}
	for in, want := range map[string]string{
		// Non-English titles with a label.
		"Ljubezen na prvi pogled (Deluxe Edition)": "ljubezen na prvi pogled",
		"Почему - Deluxe":                          "почему",
		"Été (Édition Deluxe)":                     "été (édition deluxe)",
		// Not labels: other versions, mixes and types stay.
		"Album (Afro House Version)":                 "album (afro house version)",
		"Album (International Deluxe Version)":       "album (international deluxe version)",
		"Album (Edition)":                            "album (edition)",
		"Album (Remixes)":                            "album (remixes)",
		"Album (Deluxe Remix)":                       "album (deluxe remix)",
		"Album (Single Version)":                     "album (single version)",
		"Album (Super)":                              "album (super)",
		"Album (Vol. 2)":                             "album (vol. 2)",
		"Album (Deluxe The)":                         "album (deluxe the)",
		"Album (Original Motion Picture Soundtrack)": "album (original motion picture soundtrack)",
		"Song (feat. X)":                             "song (feat. x)",
		"Album Deluxe":                               "album deluxe",
		"Album (Deluxe) - Live":                      "album (deluxe) - live",
		"Album-EP":                                   "album-ep",
		"  Album   (Deluxe)  ":                       "album",
	} {
		cases[in] = want
	}
	checkRelease(t, cases)
}
