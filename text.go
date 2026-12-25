package main

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// visible leaves out what a reader cannot see and a stranger could use: control
// characters, marks that turn the direction of a text, and hidden letters. The
// spaces at the end stay, for somebody who is still typing.
func visible(s string) string {
	s = strings.ReplaceAll(strings.ToValidUTF8(s, "\uFFFD"), "\r\n", "\n")
	return strings.Map(func(r rune) rune {
		if r != '\n' && r != '\t' && (unicode.IsControl(r) || unicode.Is(hidden, r)) {
			return -1
		}
		return r
	}, s)
}

func clean(s string) string { return strings.TrimSpace(visible(s)) }

// flat is a text of one line, as somebody types it.
func flat(s string) string { return strings.NewReplacer("\n", " ", "\t", " ").Replace(visible(s)) }

// hidden keeps the joiners that emojis and some languages need.
var hidden = &unicode.RangeTable{
	R16: []unicode.Range16{
		{Lo: 0x00AD, Hi: 0x00AD, Stride: 1}, {Lo: 0x061C, Hi: 0x061C, Stride: 1}, {Lo: 0x200B, Hi: 0x200B, Stride: 1},
		{Lo: 0x200E, Hi: 0x200F, Stride: 1}, {Lo: 0x2028, Hi: 0x202E, Stride: 1}, {Lo: 0x2060, Hi: 0x206F, Stride: 1},
		{Lo: 0xFEFF, Hi: 0xFEFF, Stride: 1},
	},
	R32:         []unicode.Range32{{Lo: 0xE0000, Hi: 0xE007F, Stride: 1}},
	LatinOffset: 1,
}

// oneLine is for what we compose: "…" ends what is over the limit.
func oneLine(s string, limit int) string {
	s = strings.Join(strings.Fields(clean(s)), " ")
	if utf8.RuneCountInString(s) <= limit {
		return s
	}
	return strings.TrimSpace(string([]rune(s)[:limit-1])) + "…"
}
