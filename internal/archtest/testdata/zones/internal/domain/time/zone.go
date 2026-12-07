package time

import (
	"time"
	_ "time/tzdata"
)

func load(name string) (*time.Location, error) { return time.LoadLocation(name) }
