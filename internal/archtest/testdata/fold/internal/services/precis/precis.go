package precis

import (
	"bytes"
	"strings"

	"golang.org/x/text/secure/precis"
	"golang.org/x/text/width"
)

var _, _ = precis.UsernameCaseMapped, width.Fold

func title(s string) string { return strings.Title(s) + string(bytes.Title([]byte(s))) }
