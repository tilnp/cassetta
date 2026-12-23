package clean

import "time"

type loader struct{ LoadLocation func(string) (*time.Location, error) }

func now() time.Time { return time.Now().UTC() }

func (l loader) LoadLocation(name string) {}

type headers struct{ Location, Local string }

func (h headers) header() string { return h.Location + h.Local }

func (l loader) Location(name string) string { return name }

func (l loader) Local() {}

func named(l loader) string { return l.Location("X") }
