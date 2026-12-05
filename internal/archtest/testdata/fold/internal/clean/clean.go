package clean

import (
	"strings"
	"unicode"
)

type ToLowerer struct{}

func (ToLowerer) ToLower(s string) string { return s }

func Upper(s string) string { var x ToLowerer; _ = unicode.ToLower('A'); return x.ToLower(strings.ToUpper(s)) }
