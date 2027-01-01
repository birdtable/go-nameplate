package notify

import "unicode"

// clean returns s as it may be shown, in at most limit characters: one that is longer ends in "…". It cuts
// between characters, and before anything is escaped, so that no escape is ever cut in two. lineBreak stands
// for every line break.
func clean(s string, limit int, lineBreak rune) string {
	kept := make([]rune, 0, min(len(s), limit))
	var before rune
	for _, r := range s { // a byte that is no UTF-8 comes as U+FFFD
		secondHalf := before == '\r' && r == '\n'
		before = r
		if secondHalf {
			continue
		}
		r, shown := show(r, lineBreak)
		if !shown {
			continue
		}
		if len(kept) == limit {
			kept[limit-1] = '…'
			break
		}
		kept = append(kept, r)
	}
	return string(kept)
}

// show returns what stands for r in a title or a text, and false for a character that is taken out.
func show(r, lineBreak rune) (rune, bool) {
	switch r {
	case '\n', '\r', '\v', '\f', '\u0085', '\u2028', '\u2029':
		return lineBreak, true
	case '\t':
		return ' ', true
	}
	// These turn the direction of writing, so that a text reads otherwise than it is. They are format
	// characters, which IsControl does not know. The joiners U+200C and U+200D are not among them and stay.
	if unicode.Is(unicode.Bidi_Control, r) {
		return 0, false
	}
	if unicode.IsControl(r) {
		return unicode.ReplacementChar, true
	}
	return r, true
}
