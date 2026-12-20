package contracts

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strings"
	"unicode"
)

// KeywordID is a keyword's ID in the shared keyword list:
// "<group>:<language>:<folded spelling>", for example "baghdad:ar:بغداد".
// Every service computes it the same way, so the same keyword has the same
// ID everywhere, with no central counter. Discovery's Evidence.keyword_id
// and Relevance.matched_keyword_ids use it.
//
// Compute it from the keyword list's stored spelling, never from the text
// that matched: two spellings a fold doesn't merge would give two IDs.
// group and language are lower-case ASCII ("baghdad"; "en", "ar", "ckb",
// "kmr"). The spelling is folded with FoldKeyword.
func KeywordID(group, language, spelling string) string {
	return asciiLower(group) + ":" + asciiLower(language) + ":" + FoldKeyword(spelling)
}

// FoldKeyword is the spelling fold fbs and igs already share
// (fbs internal/discovery, igs internal/keywords Normalize), so IDs agree
// with what they match. Services may call this instead of their own copy.
//
//   - Arabic script: harakat, the superscript alef, tatweel and zero-width
//     joiners and marks are dropped (Sorani is often typed with a ZWNJ inside
//     a word: هه‌ولێر); أ إ آ ٱ fold to ا; ة and Sorani ە fold to ه; ي ى and
//     ی fold to ی, and ك to ک, the forms Kurdish uses, so Arabic and Kurdish
//     keyboards agree. Kurdish letters of their own (ێ ۆ ڵ ڕ ڤ گ چ پ ژ) are
//     kept. Arabic-Indic digits become ASCII.
//   - Latin script: lower case; accents folded (ê→e, î→i, û→u, ç→c, ş→s,
//     ğ→g, ı→i, and the common Western accents); apostrophes dropped
//     (Ba'quba, Baquba); hyphens and underscores become spaces.
//   - Whitespace collapsed and trimmed.
//
// The Arabic article ال is not stripped.
func FoldKeyword(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	space := false
	for _, r := range s {
		r = foldRune(r)
		switch {
		case r == dropRune:
			continue
		case unicode.IsSpace(r):
			space = b.Len() > 0
			continue
		}
		if space {
			b.WriteByte(' ')
			space = false
		}
		b.WriteRune(r)
	}
	return b.String()
}

const dropRune = rune(-1)

func foldRune(r rune) rune {
	switch {
	case r >= 0x064B && r <= 0x065F, r == 0x0670, r == 0x0640, // harakat, superscript alef, tatweel
		r == 0x200C, r == 0x200D, r == 0x200E, r == 0x200F, r == 0xFEFF: // ZWNJ, ZWJ, marks, BOM
		return dropRune
	case r == '\'', r == '’', r == 'ʼ', r == '‘', r == '`':
		return dropRune
	case r == '-', r == '_', r == 0x2010, r == 0x2011, r == 0x2013:
		return ' '
	case r >= 0x0660 && r <= 0x0669: // Arabic-Indic digits
		return '0' + (r - 0x0660)
	case r >= 0x06F0 && r <= 0x06F9: // Extended Arabic-Indic digits
		return '0' + (r - 0x06F0)
	}
	switch r {
	case 'أ', 'إ', 'آ', 'ٱ':
		return 'ا'
	case 'ة', 'ە':
		return 'ه'
	case 'ي', 'ى':
		return 'ی'
	case 'ك':
		return 'ک'
	}
	if f, ok := latinFold[r]; ok {
		return f
	}
	return unicode.ToLower(r)
}

var latinFold = map[rune]rune{
	'ê': 'e', 'Ê': 'e', 'é': 'e', 'É': 'e', 'è': 'e', 'È': 'e', 'ë': 'e', 'Ë': 'e',
	'î': 'i', 'Î': 'i', 'í': 'i', 'Í': 'i', 'ì': 'i', 'ï': 'i', 'ı': 'i', 'İ': 'i',
	'û': 'u', 'Û': 'u', 'ú': 'u', 'Ú': 'u', 'ù': 'u', 'ü': 'u', 'Ü': 'u',
	'â': 'a', 'Â': 'a', 'á': 'a', 'Á': 'a', 'à': 'a', 'ä': 'a', 'Ä': 'a',
	'ô': 'o', 'Ô': 'o', 'ó': 'o', 'Ó': 'o', 'ò': 'o', 'ö': 'o', 'Ö': 'o',
	'ç': 'c', 'Ç': 'c', 'ş': 's', 'Ş': 's', 'ğ': 'g', 'Ğ': 'g',
}

func asciiLower(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}

var keywordIDRE = regexp.MustCompile(`^[a-z0-9_-]+:[a-z]{2,3}(-[a-z0-9]+)?:\S(.*\S)?$`)

// ValidKeywordID reports whether id has KeywordID's form, with a spelling
// that is already folded.
func ValidKeywordID(id string) bool {
	if !keywordIDRE.MatchString(id) {
		return false
	}
	parts := strings.SplitN(id, ":", 3)
	return FoldKeyword(parts[2]) == parts[2]
}

// KeywordGroup is the group a keyword-list line without one gets, so every
// service derives the same KeywordID (v1.5.0). The list's optional third
// column wins when set (and goes through KeywordGroup too, so "Baghdad"
// becomes "baghdad").
//
//   - A term whose fold is ASCII becomes a slug: lower case, every run of
//     other characters one "-" ("Zain Iraq" → "zain-iraq").
//   - Any other term (Arabic, Kurdish) becomes "k-" and the first 12 hex
//     digits of the SHA-256 of its fold: stable, but not readable. Give such
//     terms a group in the list to tie them to their Latin spelling
//     (بغداد and Baghdad both under "baghdad").
//
// An empty term has no group ("").
func KeywordGroup(term string) string {
	f := FoldKeyword(term)
	if f == "" {
		return ""
	}
	var b strings.Builder
	dash := false
	for _, r := range f {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			dash = false
			b.WriteRune(r)
		case r < 0x80:
			dash = true
		default:
			sum := sha256.Sum256([]byte(f))
			return "k-" + hex.EncodeToString(sum[:6])
		}
	}
	if b.Len() == 0 {
		sum := sha256.Sum256([]byte(f))
		return "k-" + hex.EncodeToString(sum[:6])
	}
	return b.String()
}

// ParseKeywordLine reads one line of the shared keyword list
// (keywords.tsv: "term<TAB>language[<TAB>group]"). Blank lines and lines
// starting with "#" give ok false, as does a line without a term or a
// language. The language is lower-cased; the group is the third column or,
// when it is missing or empty, the term, through KeywordGroup. So
// KeywordID(group, language, term) is always valid.
func ParseKeywordLine(line string) (term, language, group string, ok bool) {
	line = strings.TrimRight(line, "\r\n")
	if strings.TrimSpace(line) == "" || strings.HasPrefix(strings.TrimSpace(line), "#") {
		return "", "", "", false
	}
	cols := strings.Split(line, "\t")
	if len(cols) < 2 {
		return "", "", "", false
	}
	term, language = strings.TrimSpace(cols[0]), asciiLower(cols[1])
	if term == "" || language == "" {
		return "", "", "", false
	}
	g := term
	if len(cols) > 2 && strings.TrimSpace(cols[2]) != "" {
		g = cols[2]
	}
	return term, language, KeywordGroup(g), true
}
