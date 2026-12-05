package dotspecial

import (
	"strings"
	. "unicode"
)

var f = TurkishCase.ToLower

func up(s string) string { return strings.Map(AzeriCase.ToUpper, s) }

func low(r rune) rune { return SpecialCase.ToLower(CaseRanges, r) }
