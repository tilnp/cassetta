package special

import (
	"strings"
	"unicode"
)

func Turkish(s string) string { return strings.Map(unicode.TurkishCase.ToLower, s) }

var sc unicode.SpecialCase = unicode.AzeriCase
