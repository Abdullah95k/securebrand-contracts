package contracts

import (
	"slices"
	"strings"
	"testing"
)

func TestNamesInText(t *testing.T) {
	for _, c := range []struct {
		what, name, text string
		want             bool
	}{
		{"the word alone", "ديموتيل", "شكرا ديموتيل", true},
		{"another case", "DemoTel", "thanks demotel!", true},
		{"hamza, taa marbuta and marks", "أكاديمية النهر", "اكاديميه النَّهر حلوة", true},
		{"a Kurdish keyboard", "كهرباء", "کهرباء", true},
		{"digits of either kind", "ديمو 24", "ديمو ٢٤", true},
		{"accents and an apostrophe", "Café Ba'quba", "cafe baquba", true},
		{"a joiner inside a word", "ديموتيل", "ديمو\u200cتيل", true},
		{"a hashtag with _", "ديمو تيل", "#ديمو_تيل", true},
		{"a hashtag in one word is another name", "ديمو تيل", "#ديموتيل", false},
		{"a handle", "demo.tel_iq", "@demo.tel_iq شنو هذا", true},
		{"part of a longer word", "demotel", "demotelecom", false},
		{"و in front", "ديموتيل", "وديموتيل احسن", true},
		{"وب in front", "ديموتيل", "وبديموتيل", true},
		{"ک in front", "ديموتيل", "كديموتيل", true},
		{"in front of two words", "ديموتيل العراق", "لديموتيل العراق", true},
		{"two words apart", "ديموتيل العراق", "ديموتيل في العراق", false},
		{"two words turned round", "ديموتيل العراق", "العراق ديموتيل", false},
		{"لل in place of ال", "النهرين", "للنهرين", true},
		{"ولل in place of ال", "النهرين", "وللنهرين", true},
		{"ع before ال", "النهرين", "عالنهرين", true},
		{"ع only before ال", "ديموتيل", "عديموتيل", false},
		{"no ال of its own", "ديموتيل", "الديموتيل", false},
		{"three letters stand alone", "نور", "ونور", false},
		{"three letters", "نور", "يا نور!", true},
		{"nothing in front of Latin", "demotel", "وdemotel", false},
		{"no text", "demotel", "", false},
	} {
		if got := len(NewNameIndex([]string{c.name}).Find(c.text)) == 1; got != c.want {
			t.Errorf("%s: %v, want %v", c.what, got, c.want)
		}
	}
}

// Each place once and sorted, however often a name stands in the text, and
// also when one name is part of another.
func TestNameIndexGivesEveryName(t *testing.T) {
	x := NewNameIndex([]string{"ديمو تيل", "نور", "ديمو", "!!", "demotel"})
	if got := x.Find("نور، وديمو تيل، demotel ثم ديمو تيل"); !slices.Equal(got, []int{0, 1, 2, 4}) {
		t.Errorf("got %v", got)
	}
	if got := x.Find("كلام اخر"); got != nil {
		t.Errorf("got %v", got)
	}
}

func TestNamesRefused(t *testing.T) {
	for _, bad := range []string{"", " ، ", "ب", "x!", strings.Repeat("a", 81)} {
		if _, err := NameForms(bad); err == nil {
			t.Errorf("%d characters: want a refusal", len(bad))
		}
	}
	if _, err := NameForms(strings.Repeat("a", 80)); err != nil {
		t.Error(err)
	}
}
