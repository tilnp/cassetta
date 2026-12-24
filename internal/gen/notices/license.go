package main

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// license is a license that may be shipped (ADR-0031), recognised by its whole text on one line.
type license struct {
	id   string // SPDX, except for SQLite's dedication, which has no identifier
	text *regexp.Regexp
	most int // the longest match that is this license's text; 0 when the pattern itself leaves no room for a condition
}

// Parts of the patterns. A disclaimer names the authors in many ways, so only its start and its end are fixed.
const (
	quote    = `["'\x{201c}\x{201d}\x{2018}\x{2019}]*`
	bullet   = `[-*.()0-9o\x{2022} ]*`
	mitGrant = `permission is hereby granted, free of charge, to any person obtaining a copy of this software and associated ` +
		`documentation files \(the ` + quote + `software` + quote + `\),? to deal in the software without restriction, including without ` +
		`limitation the rights to use, copy, modify, merge, publish, distribute, sublicense, and/or sell copies of the software, and ` +
		`to permit persons to whom the software is furnished to do so, subject to the following conditions: ` + bullet +
		`the above copyright notice and this permission notice (\(including the next paragraph\) )?shall be included in all copies ` +
		`or substantial portions of the software\. `
	mitDisclaimer = `the software is provided ` + quote + `as is` + quote + `.{0,900}?dealings in the software\.?`
	iscGrant      = `permission to use, copy, modify,? (and|and/or) distribute this software for any purpose with or without fee is hereby granted`
	iscDisclaimer = `the software is provided ` + quote + `as is` + quote + `.{0,900}?performance of this software\.?`
	bsdClauses    = `redistribution and use in source and binary forms, with or without modification, are permitted provided that the ` +
		`following conditions are met: ` + bullet +
		`redistributions of source code must retain the (above )?copyright notice, this list of conditions,? and the following disclaimer\. ` +
		bullet + `redistributions in binary form must reproduce the (above )?copyright notice, this list of conditions and the following ` +
		`disclaimer in the documentation and/or other materials provided with the distribution\. ` + bullet
	bsdEndorse = `(neither (the )?names? .{0,200}?may|(the )?names? .{0,200}?may not) be used to endorse or promote products derived from ` +
		`this software without (specific )?prior written permission\. `
	bsdDisclaimer = `this (software )?is provided .{0,700}?.{0,700}?possibility of such damage\.?`
)

// allowed is the owner's list. Another license is the owner's decision, recorded in ADR-0031.
var allowed = []license{
	{id: "MIT", text: pattern(mitGrant + mitDisclaimer)},
	{id: "BSD-2-Clause", text: pattern(bsdClauses + bsdDisclaimer)},
	{id: "BSD-3-Clause", text: pattern(bsdClauses + bsdEndorse + bsdDisclaimer)},
	{id: "Apache-2.0", text: pattern(`apache license,? version 2\.0, january 2004.*?any such warranty or additional liability\.`), most: 9_150},
	{id: "ISC", text: pattern(iscGrant + `, provided that the above copyright notice and this permission notice appear in all copies\. ` +
		iscDisclaimer)},
	{id: "0BSD", text: pattern(iscGrant + `\. ` + iscDisclaimer)},
	{id: "CC0-1.0", text: pattern(`cc0 1\.0 universal.*?with respect to this cc0 or use of the work\.`), most: 6_950},
	{id: "Unlicense", text: pattern(`this is free and unencumbered software released into the public domain\..*?dealings in the software\.`), most: 1_230},
	{id: "BlueOak-1.0.0", text: pattern(`blue oak model license version 1\.0\.0.*?under any kind of legal claim\.`), most: 1_540},
	{id: "SQLite public domain", text: pattern(`all of the code and documentation in sqlite has been dedicated to the public domain.*?` +
		`uncontaminated with licensed code from other projects\.`), most: 1_540},
}

// harmless is what stands next to a license and asks for nothing: the Apache License's last line, its appendix, and the
// header it gives.
var harmless = []*regexp.Regexp{
	pattern(`end of terms and conditions`),
	pattern(`appendix: how to apply the apache license to your work\..{0,900}?identification within third-party archives\.`),
	pattern(`licensed under the apache license, version 2\.0 .{0,600}?limitations under the license\.`),
}

// condition is a word that asks for something or forbids it. Next to a license's text it makes a condition of its own:
// another license, or an allowed one with something added.
var condition = pattern(`\b(must|shall|may not|can ?not|not be used|prohibited|forbidden|provided that|permission|permitted|conditions?` +
	`|restrict\w*|redistribut\w*|intended for|requires?|required|without fee|evil|hereby grant)\b`)

func pattern(p string) *regexp.Regexp { return regexp.MustCompile(`(?i)` + p) }

// refused are the names of licenses that ask for more than a notice. checkTerms looks for them where no license is
// expected, as in a NOTICE file. "GNU" alone would refuse a mere mention.
var refused = pattern(`gnu (affero |lesser |library )?general public license|mozilla public license` +
	`|eclipse public license|common development and distribution license|european union public licen[cs]e` +
	`|creative commons attribution|server side public license|business source license|elastic license|commons clause` +
	`|all advertising materials mentioning|non-?commercial (use|purposes)|open font license` +
	`|\b[al]?gpl(v?[0-9]|[- ]v?[0-9]|\b)|\b(mpl|epl|cddl|eupl|sspl|busl)[- ]?v?[0-9]|\bcc[- ]by\b`)

var errNoText = errors.New("no license text")

// normalize puts a text on one line with single spaces, without the marks a comment or a quote puts before its lines.
func normalize(text string) string {
	var words []string
	for line := range strings.Lines(text) {
		words = append(words, strings.Fields(strings.TrimLeft(line, " \t/*#>"))...)
	}
	return strings.Join(words, " ")
}

// classify returns the licenses a text holds, sorted. It fails for a text with refused terms, for one with no
// allowed license in it, and for one with conditions beside the licenses.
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
		found := false
		t = l.text.ReplaceAllStringFunc(t, func(m string) string {
			if l.most > 0 && len(m) > l.most {
				return m
			}
			found = true
			return " "
		})
		if found {
			ids = append(ids, l.id)
		}
	}
	if len(ids) == 0 {
		return nil, errors.New("not a license ADR-0031 allows, or its text isn't recognised")
	}
	for _, re := range harmless {
		t = re.ReplaceAllString(t, " ")
	}
	if m := condition.FindStringIndex(t); m != nil {
		return nil, fmt.Errorf("next to %s, terms ADR-0031 doesn't name: %q", strings.Join(ids, " and "), t[max(0, m[0]-40):min(len(t), m[1]+40)])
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
