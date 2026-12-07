package password

import (
	"strings"

	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
)

var _ = norm.NFC

var _ = cases.Fold

func lower(s string) string { return strings.ToLower(s) }
