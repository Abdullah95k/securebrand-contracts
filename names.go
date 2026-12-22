package contracts

import (
	"errors"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// How a name matches a text (portal.tracked_names.v1, since v1.16.0). The
// portal counts a brand's mentions by this rule, and sb-analysis reads
// comments by it: with two rules, the portal would count comments that were
// never read. The rule is the portal's own.
//
//   - Text and name are folded with FoldKeyword; everything that is no
//     letter, mark or number then parts words, also "_" and "." in a handle.
//   - A name matches as whole words, in the same order and next to each
//     other. A name written as one word (#demotelecom) is another name.
//   - When a name's first word is in Arabic script and has four letters or
//     more, it also matches with the short words Arabic attaches in front.

// NameTokens is a text as names are looked for in it: folded, one space
// between words.
func NameTokens(text string) string {
	folded := FoldKeyword(text)
	var b strings.Builder
	b.Grow(len(folded))
	space := false
	for _, r := range folded {
		if !unicode.In(r, unicode.L, unicode.M, unicode.N) {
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

// ErrBadName refuses a name that would match nothing, or far too much. It
// never repeats the name.
var ErrBadName = errors.New("a name must have 2 to 80 characters once folded")

// The short words Arabic attaches to the next word, as they look once folded.
var (
	namePrefixes   = []string{"و", "ف", "ب", "ل", "ک", "وب", "ول", "وک", "فب", "فل", "فک"}
	nameAlPrefixes = []string{"لل", "ولل", "فلل"} // in place of the word's own ال
	nameAyn        = []string{"ع", "وع"}          // before a word with ال
)

// NameForms are the forms a name is looked for in, each as NameTokens gives
// it.
func NameForms(name string) ([]string, error) {
	folded := NameTokens(name)
	if n := utf8.RuneCountInString(folded); n < 2 || n > 80 {
		return nil, ErrBadName
	}
	forms := []string{folded}
	first, _, _ := strings.Cut(folded, " ")
	rest := folded[len(first):]
	if utf8.RuneCountInString(first) < 4 || strings.ContainsFunc(first, func(r rune) bool { return !unicode.Is(unicode.Arabic, r) }) {
		return forms, nil
	}
	for _, p := range namePrefixes {
		forms = append(forms, p+folded)
	}
	if bare, ok := strings.CutPrefix(first, "ال"); ok {
		for _, p := range nameAlPrefixes {
			forms = append(forms, p+bare+rest)
		}
		for _, p := range nameAyn {
			forms = append(forms, p+folded)
		}
	}
	return forms, nil
}

// NameIndex finds which of many names a text holds, word by word.
type NameIndex struct {
	byFirst map[string][]nameForm
}

type nameForm struct {
	form string
	name int
}

// NewNameIndex files names. One that NameForms refuses matches nothing;
// conformance.TrackedNames refuses a list with such a name.
func NewNameIndex(names []string) *NameIndex {
	x := &NameIndex{byFirst: map[string][]nameForm{}}
	for i, n := range names {
		forms, _ := NameForms(n)
		for _, f := range forms {
			first, _, _ := strings.Cut(f, " ")
			x.byFirst[first] = append(x.byFirst[first], nameForm{f, i})
		}
	}
	return x
}

// Find gives the places in the list of the names that text holds, sorted,
// each once.
func (x *NameIndex) Find(text string) []int {
	var found []int
	tokens := NameTokens(text)
	for i := 0; i < len(tokens); {
		word, _, _ := strings.Cut(tokens[i:], " ")
		for _, c := range x.byFirst[word] {
			if after, ok := strings.CutPrefix(tokens[i:], c.form); ok && (after == "" || after[0] == ' ') {
				found = append(found, c.name)
			}
		}
		i += len(word) + 1
	}
	slices.Sort(found)
	return slices.Compact(found)
}
