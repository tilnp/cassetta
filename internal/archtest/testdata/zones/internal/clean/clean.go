package clean

import "time"

type loader struct{ LoadLocation func(string) (*time.Location, error) }

func now() time.Time { return time.Now().UTC() }

func (l loader) LoadLocation(name string) {}
