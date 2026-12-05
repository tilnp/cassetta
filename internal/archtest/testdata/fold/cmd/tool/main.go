package main

import (
	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
)

func main() { _, _ = norm.NFC, cases.Fold }
