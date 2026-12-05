package api

import (
	"bytes"
	. "strings"
)

func dot(s string) string { return ToLower(s) }

func lowerBytes(b []byte) []byte { return bytes.ToLower(b) }
