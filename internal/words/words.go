// Package words counts the single words a person uses often. Only tokens made of letters alone come out of a message.
package words

import (
	"regexp"
	"strings"
	"unicode"
)

const (
	maxMessage = 80
	minRunes   = 4
	maxRunes   = 24
)

var opening = regexp.MustCompile(`<([A-Za-z][A-Za-z0-9_-]*)(\s[^<>]*)?>`)

// Scripts written without spaces between words, where a run of letters is a whole phrase.
var unspaced = []*unicode.RangeTable{unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Thai, unicode.Lao, unicode.Khmer, unicode.Myanmar}

// Of returns the words of one message of the person, with repeats. A long message, which is likely pasted, gives none.
func Of(text string) []string {
	fields := strings.Fields(untagged(text))
	if len(fields) > maxMessage {
		return nil
	}
	var out []string
	for _, field := range fields {
		if w, ok := word(field); ok {
			out = append(out, w)
		}
	}
	return out
}

// word lower-cases a token that is one plain word. Anything else, such as a path, an address, a key or an identifier, is
// dropped as a whole.
func word(token string) (string, bool) {
	// Slashes and @ mark paths and handles, so they are not trimmed away.
	token = strings.TrimFunc(token, func(r rune) bool { return unicode.IsPunct(r) && !strings.ContainsRune(`/\@`, r) })
	runes := []rune(token)
	if len(runes) < minRunes || len(runes) > maxRunes {
		return "", false
	}
	for i, r := range runes {
		capital := unicode.IsUpper(r) || unicode.IsTitle(r)
		if !unicode.IsLetter(r) || capital && i > 0 || unicode.In(r, unspaced...) {
			return "", false
		}
		runes[i] = unicode.ToLower(r)
		if unicode.IsUpper(runes[i]) || unicode.IsTitle(runes[i]) {
			return "", false
		}
	}
	lower := string(runes)
	return lower, !stopWords[lower]
}

// untagged removes blocks in tags, which hold pasted or added text. An unclosed tag with - or _ in its name, as the added ones
// have, hides the rest of the message.
func untagged(text string) string {
	var out strings.Builder
	// Names with no closing tag further on, so the rest is not searched for them again.
	unclosed := map[string]bool{}
	for {
		at := opening.FindStringSubmatchIndex(text)
		if at == nil {
			out.WriteString(text)
			return out.String()
		}
		name, rest := text[at[2]:at[3]], text[at[1]:]
		out.WriteString(text[:at[0]])
		end := -1
		if !unclosed[name] {
			end = closing(rest, name)
			unclosed[name] = end < 0 && !strings.Contains(rest, "</"+name+">")
		}
		switch {
		case end >= 0:
			rest = rest[end:]
		case strings.ContainsAny(name, "_-"):
			return out.String()
		default:
			out.WriteString(text[at[0]:at[1]])
		}
		out.WriteByte(' ')
		text = rest
	}
}

// closing returns where the block of an already opened tag ends, or -1.
func closing(text, name string) int {
	for depth, from := 1, 0; ; {
		at := strings.Index(text[from:], "</"+name+">")
		if at < 0 {
			return -1
		}
		inner := text[from : from+at]
		depth += strings.Count(inner, "<"+name+">") + strings.Count(inner, "<"+name+" ") - 1
		from += at + len(name) + 3
		if depth == 0 {
			return from
		}
	}
}
