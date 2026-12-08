package synth

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"time"

	"github.com/tilnp/cassetta/internal/domain/credits"
	"github.com/tilnp/cassetta/internal/domain/listen"
)

// exportListen is a line of an export's listens/<year>/<month>.jsonl, as ListenBrainz writes it.
type exportListen struct {
	ListenedAt    json.Number   `json:"listened_at"`
	RecordingMSID string        `json:"recording_msid"`
	InsertedAt    int64         `json:"inserted_at"`
	TrackMetadata trackMetadata `json:"track_metadata"`
}

type trackMetadata struct {
	ArtistName     string         `json:"artist_name"`
	TrackName      string         `json:"track_name"`
	ReleaseName    string         `json:"release_name,omitempty"`
	AdditionalInfo additionalInfo `json:"additional_info"`
	MBIDMapping    *mbidMapping   `json:"mbid_mapping"`
}

type additionalInfo struct {
	ArtistNames       []string `json:"artist_names,omitempty"`
	ReleaseArtistName string   `json:"release_artist_name,omitempty"`
	ReleaseGroupMBID  string   `json:"release_group_mbid,omitempty"`
	DurationMS        int64    `json:"duration_ms,omitempty"`
}

type mbidMapping struct {
	RecordingMBID  string             `json:"recording_mbid"`
	ReleaseMBID    string             `json:"release_mbid,omitempty"`
	CAAReleaseMBID string             `json:"caa_release_mbid,omitempty"`
	ArtistMBIDs    []string           `json:"artist_mbids"`
	Artists        []credits.MBArtist `json:"artists"`
}

// exportLine is l as an export line.
func exportLine(l listen.Raw) exportListen {
	e := exportListen{
		ListenedAt: l.ListenedAt, RecordingMSID: l.RecordingMSID, InsertedAt: l.InsertedAt,
		TrackMetadata: trackMetadata{
			ArtistName: l.ArtistName, TrackName: l.TrackName, ReleaseName: l.ReleaseName,
			AdditionalInfo: additionalInfo{
				ArtistNames: l.ArtistNames, ReleaseArtistName: l.ReleaseArtistName,
				ReleaseGroupMBID: l.ReleaseGroupMBID, DurationMS: l.DurationMS,
			},
		},
	}
	if m := l.Mapping; m.RecordingMBID != "" {
		e.TrackMetadata.MBIDMapping = &mbidMapping{
			RecordingMBID: m.RecordingMBID, ReleaseMBID: m.ReleaseMBID, CAAReleaseMBID: m.CAAReleaseMBID,
			ArtistMBIDs: m.ArtistMBIDs, Artists: m.MBArtists,
		}
	}
	return e
}

// WriteExport writes the listens as a ListenBrainz export to w: user.json naming username, then one
// listens/<year>/<month>.jsonl file per month (UTC) of listens, each listen a JSON line. It streams: memory stays
// bounded whatever the number of listens.
func (c Config) WriteExport(w io.Writer, username string) error {
	zw := zip.NewWriter(w)
	user, err := zw.Create("user.json")
	if err != nil {
		return fmt.Errorf("synth: export: %w", err)
	}
	if err := json.NewEncoder(user).Encode(map[string]any{"user_id": 1, "username": username}); err != nil {
		return fmt.Errorf("synth: export: %w", err)
	}
	var (
		file  *json.Encoder
		month string
	)
	for l := range c.Listen {
		ts, err := strconv.ParseInt(string(l.ListenedAt), 10, 64)
		if err != nil {
			return fmt.Errorf("synth: export: %w", err)
		}
		t := time.Unix(ts, 0).UTC()
		if m := fmt.Sprintf("listens/%d/%d.jsonl", t.Year(), int(t.Month())); m != month {
			f, err := zw.Create(m)
			if err != nil {
				return fmt.Errorf("synth: export: %w", err)
			}
			file, month = json.NewEncoder(f), m
		}
		if err := file.Encode(exportLine(l)); err != nil {
			return fmt.Errorf("synth: export: %w", err)
		}
	}
	if err := zw.Close(); err != nil {
		return fmt.Errorf("synth: export: %w", err)
	}
	return nil
}
