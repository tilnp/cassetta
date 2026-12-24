package main

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// license is a license that may be shipped (ADR-0031): a text is one when it holds every phrase in has and none in not.
type license struct {
	id       string // SPDX, except for SQLite's dedication, which has no identifier
	has, not []*regexp.Regexp
}

func phrases(ps ...string) []*regexp.Regexp {
	var out []*regexp.Regexp
	for _, p := range ps {
		out = append(out, regexp.MustCompile(`(?i)`+regexp.QuoteMeta(p)))
	}
	return out
}

// Parts of the BSD licenses: the third clause has several wordings.
var (
	bsdSource  = regexp.MustCompile(`(?i)redistributions of source code must retain the( above)? copyright notice`)
	bsdBinary  = regexp.MustCompile(`(?i)redistributions in binary form must reproduce the( above)? copyright notice`)
	bsdEndorse = regexp.MustCompile(`(?i)may be used to endorse or promote products`)
)

// The whole grant up to the disclaimer, word for word: a condition put into it, as in the JSON License, makes it another
// license.
const (
	mitGrant = `permission is hereby granted, free of charge, to any person obtaining a copy of this software and associated ` +
		`documentation files (the "software"), to deal in the software without restriction, including without limitation the ` +
		`rights to use, copy, modify, merge, publish, distribute, sublicense, and/or sell copies of the software, and to permit ` +
		`persons to whom the software is furnished to do so, subject to the following conditions: the above copyright notice and ` +
		`this permission notice shall be included in all copies or substantial portions of the software. the software is provided "as is"`
	iscGrant = `permission to use, copy, modify, and/or distribute this software for any purpose with or without fee is hereby granted, ` +
		`provided that the above copyright notice and this permission notice appear in all copies. the software is provided "as is"`
)

// allowed is the owner's list. Another license is the owner's decision, recorded in ADR-0031.
var allowed = []license{
	{id: "MIT", has: phrases(mitGrant)},
	{id: "BSD-2-Clause", has: []*regexp.Regexp{bsdSource, bsdBinary}, not: []*regexp.Regexp{bsdEndorse}},
	{id: "BSD-3-Clause", has: []*regexp.Regexp{bsdSource, bsdBinary, bsdEndorse}},
	{id: "Apache-2.0", has: phrases("apache license version 2.0, january 2004", "grant of patent license")},
	{id: "ISC", has: phrases(iscGrant)},
	{
		id: "0BSD", has: phrases("this software for any purpose with or without fee is hereby granted."),
		not: phrases("provided that"),
	},
	{id: "CC0-1.0", has: phrases("cc0 1.0 universal", "affirmer hereby overtly, fully, permanently, irrevocably and unconditionally waives")},
	{id: "Unlicense", has: phrases("this is free and unencumbered software released into the public domain")},
	{id: "BlueOak-1.0.0", has: phrases("blue oak model license", "version 1.0.0")},
	{id: "SQLite public domain", has: phrases("all of the code and documentation in sqlite has been dedicated to the public domain")},
}

// refused are phrases of terms that ask for more than a notice. One of them refuses a text whatever else it holds: a
// permissive license with a condition added, or a file with several licenses. "GNU" alone would refuse a mere mention.
var refused = regexp.MustCompile(`(?i)gnu (affero |lesser |library )?general public license|mozilla public license` +
	`|eclipse public license|common development and distribution license|european union public licen[cs]e` +
	`|creative commons attribution|server side public license|business source license|elastic license|commons clause` +
	`|all advertising materials mentioning|non-?commercial (use|purposes) only|for good, not evil|nuclear facility`)

var errNoText = errors.New("no license text")

// normalize puts a text on one line with single spaces, without the marks a comment or a quote puts before its lines.
func normalize(text string) string {
	var words []string
	for line := range strings.Lines(text) {
		words = append(words, strings.Fields(strings.TrimLeft(line, " \t/*#>"))...)
	}
	return strings.Join(words, " ")
}

// classify returns the licenses a text holds, sorted. It fails for a text with refused terms and for one with no
// allowed license in it.
func classify(text string) ([]string, error) {
	t := normalize(text)
	if t == "" {
		return nil, errNoText
	}
	if err := checkTerms(t); err != nil {
		return nil, err
	}
	var ids []string
	for _, l := range allowed {
		holds := func(re *regexp.Regexp) bool { return re.MatchString(t) }
		if !slices.ContainsFunc(l.has, func(re *regexp.Regexp) bool { return !holds(re) }) &&
			!slices.ContainsFunc(l.not, holds) {
			ids = append(ids, l.id)
		}
	}
	if len(ids) == 0 {
		return nil, errors.New("not a license ADR-0031 allows, or its text isn't recognised")
	}
	slices.Sort(ids)
	return ids, nil
}

// checkTerms fails for a text with refused terms. A notice that names no license passes.
func checkTerms(text string) error {
	if m := refused.FindString(normalize(text)); m != "" {
		return fmt.Errorf("terms ADR-0031 doesn't allow: %q", m)
	}
	return nil
}
