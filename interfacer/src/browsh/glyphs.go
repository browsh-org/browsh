package browsh

import (
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// glyphSet tells whether a terminal can display a character
type glyphSet func(rune) bool

func allGlyphs(rune) bool {
	return true
}

func asciiGlyphs(r rune) bool {
	return r < 0x7f
}

// Practically every console font has at least these
func latin1Glyphs(r rune) bool {
	return asciiGlyphs(r) || r > 0xa0 && r <= 0xff || r == '█'
}

var asciiReplacements = map[rune]rune{
	'‘': '\'', '’': '\'', '‚': ',', '′': '\'', '“': '"', '”': '"', '„': '"', '″': '"',
	'«': '"', '»': '"', '‹': '<', '›': '>', '←': '<', '→': '>', '↑': '^', '↓': 'v',
	'‐': '-', '‑': '-', '‒': '-', '–': '-', '—': '-', '―': '-', '−': '-', '─': '-', '━': '-',
	'│': '|', '┃': '|', '┌': '+', '┐': '+', '└': '+', '┘': '+', '├': '+', '┤': '+', '┬': '+',
	'┴': '+', '┼': '+', '•': '*', '●': '*', '·': '.', '○': 'o', '■': '#', '▪': '*', '★': '*',
	'☆': '*', '✓': 'v', '✔': 'v', '×': 'x', '✕': 'x', '✖': 'x', '÷': '/', '▲': '^', '▼': 'v',
	'▾': 'v', '▴': '^', '▶': '>', '►': '>', '▸': '>', '◀': '<', '◄': '<', '◂': '<',
	'©': 'c', '®': 'r', '°': 'o', '€': 'E', '£': 'L', '¥': 'Y', '§': 'S', '¡': '!', '¿': '?',
	'ß': 's', 'æ': 'a', 'Æ': 'A', 'œ': 'o', 'Œ': 'O', 'ø': 'o', 'Ø': 'O', 'ł': 'l', 'Ł': 'L',
	'đ': 'd', 'Đ': 'D', 'ð': 'd', 'þ': 't', 'ı': 'i', '☰': '=', '≡': '=', '↻': 'R',
	'ɪ': 'I', 'ə': '@', 'ɛ': 'E', 'ɔ': 'O', 'ɑ': 'A', 'ʊ': 'U', 'ʌ': 'V', 'ɒ': 'Q', 'ɜ': '3',
	'ʃ': 'S', 'ʒ': 'Z', 'θ': 'T', 'ŋ': 'N', 'ɡ': 'g', 'ɹ': 'r', 'ʔ': '?', 'ˈ': '\'', 'ˌ': ',', 'ː': ':',
}

// Find something similar for a character that can't be displayed. It has to be a single
// character, otherwise the text wouldn't fit in its place anymore.
func (canShow glyphSet) replace(r rune) rune {
	if canShow(r) {
		return r
	}
	if replacement, ok := asciiReplacements[r]; ok {
		return replacement
	}
	if unicode.IsSpace(r) || unicode.In(r, unicode.Cf, unicode.Mn) {
		return ' '
	}
	// Remove accents, ligatures, etc
	for _, base := range norm.NFKD.String(string(r)) {
		if base != r && canShow(base) {
			return base
		}
		if replacement, ok := asciiReplacements[base]; ok {
			return replacement
		}
		break
	}
	return '?'
}
