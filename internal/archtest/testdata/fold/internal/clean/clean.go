package clean

import "strings"

// ToLowerer has a ToLower method: calling it is not the standard library's ToLower.
type ToLowerer struct{}

func (ToLowerer) ToLower(s string) string { return s }

func Trim(s string) string { var x ToLowerer; return x.ToLower(strings.TrimSpace(s)) }
