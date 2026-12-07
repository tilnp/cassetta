package ingest

import "time"

func fromData(b []byte) (*time.Location, error) { return time.LoadLocationFromTZData("X", b) }

var host = time.Local
