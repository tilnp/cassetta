package clean

import "time"

type loader struct{ LoadLocation func(string) (*time.Location, error) }

func fromData(b []byte) (*time.Location, error) { return time.LoadLocationFromTZData("X", b) }

func (l loader) LoadLocation(name string) {}
