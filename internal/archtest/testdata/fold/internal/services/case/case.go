package fcase

import (
	"strings"
	"unicode"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
)

func Key(s string) string { return strings.Map(unicode.ToLower, s) }

func Up(s string) string { return strings.ToUpper(strings.ToTitle(s)) }

func Same(a, b string) bool { return strings.EqualFold(a, b) }

var _, _ = runes.Remove, transform.Chain

var _ = unicode.SimpleFold
