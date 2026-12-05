package clean

import . "strings"

// Names spelled like a forbidden function are not the dot-imported function.
type Cfg struct {
	Name    N
	ToLower string
}

type N struct{}

func (N) ToLower() string { return "" }

func f(c Cfg, xs []N) string {
	_ = Cfg{ToLower: "x"}
	return c.Name.ToLower() + xs[0].ToLower() + TrimSpace(" ")
}
