package keys

import (
	"strings"

	"golang.org/x/text/unicode/norm"
)

func Fold(s string) string { return norm.NFC.String(strings.ToLower(s)) }
