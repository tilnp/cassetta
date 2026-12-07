package timeextra

import "time"

func load(name string) (*time.Location, error) { return time.LoadLocation(name) }
