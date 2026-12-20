package contracts

import "testing"

func TestKeywordID(t *testing.T) {
	cases := []struct{ group, lang, spelling, want string }{
		{"baghdad", "ar", "بغداد", "baghdad:ar:بغداد"},
		// Diacritics and tatweel go; alef with hamza becomes bare alef.
		{"baghdad", "ar", "بَغْدَاد", "baghdad:ar:بغداد"},
		{"basra", "ar", "البصـــرة", "basra:ar:البصره"},
		{"iraq", "ar", "أَلعِراق", "iraq:ar:العراق"},
		// Arabic yeh and alef maksura become Kurdish yeh; kaf becomes keheh.
		{"ali", "ar", "علي", "ali:ar:علی"},
		{"karbala", "ar", "كربلاء", "karbala:ar:کربلاء"},
		// Sorani typed with ە, or with ه and a ZWNJ, gives one ID.
		{"hawler", "ckb", "هەولێر", "hawler:ckb:ههولێر"},
		{"hawler", "ckb", "هه‌ولێر", "hawler:ckb:ههولێر"},
		// Latin: lower case, accents, apostrophes, hyphens, spaces.
		{"Erbil", "EN", "  Erbil   Citadel ", "erbil:en:erbil citadel"},
		{"baquba", "en", "Ba'quba", "baquba:en:baquba"},
		{"qaim", "en", "Al-Qaim", "qaim:en:al qaim"},
		{"duhok", "kmr", "Dihêk", "duhok:kmr:dihek"},
		// Arabic-Indic digits become ASCII.
		{"phone", "ar", "٩٦٤", "phone:ar:964"},
	}
	for _, c := range cases {
		if got := KeywordID(c.group, c.lang, c.spelling); got != c.want {
			t.Errorf("KeywordID(%q, %q, %q) = %q, want %q", c.group, c.lang, c.spelling, got, c.want)
		}
		if !ValidKeywordID(c.want) {
			t.Errorf("ValidKeywordID(%q) = false", c.want)
		}
	}
}

func TestValidKeywordID(t *testing.T) {
	for _, id := range []string{
		"", "baghdad", "baghdad:ar", "Baghdad:ar:بغداد", "baghdad:arabic:بغداد",
		"baghdad:ar: بغداد", "baghdad:ar:بَغْدَاد", "erbil:en:Erbil", "ali:ar:علي",
	} {
		if ValidKeywordID(id) {
			t.Errorf("ValidKeywordID(%q) = true", id)
		}
	}
}

func TestKeywordGroup(t *testing.T) {
	for _, c := range []struct{ term, want string }{
		{"Baghdad", "baghdad"},
		{"  Zain   Iraq ", "zain-iraq"},
		{"Asiacell 4G", "asiacell-4g"},
		{"Ba'quba", "baquba"},
		{"zain_iraq", "zain-iraq"},
		{"AT&T", "at-t"},
		{"Erbîl", "erbil"},
		{"", ""},
	} {
		if got := KeywordGroup(c.term); got != c.want {
			t.Errorf("KeywordGroup(%q) = %q, want %q", c.term, got, c.want)
		}
	}
	// Arabic and Kurdish: a stable hash of the fold, the same for spellings
	// the fold merges.
	a, b := KeywordGroup("بغداد"), KeywordGroup("بَغداد")
	if a != b || len(a) != 14 || a[:2] != "k-" {
		t.Errorf("KeywordGroup(بغداد) = %q, (بَغداد) = %q", a, b)
	}
	if KeywordGroup("هەولێر") == a {
		t.Error("two different terms got one group")
	}
	for _, term := range []string{"بغداد", "هەولێر", "Zain Iraq", "زين العراق", "!!"} {
		if id := KeywordID(KeywordGroup(term), "ar", term); !ValidKeywordID(id) {
			t.Errorf("KeywordID with KeywordGroup(%q) = %q, not valid", term, id)
		}
	}
}

func TestParseKeywordLine(t *testing.T) {
	for _, c := range []struct {
		line, term, lang, group string
		ok                      bool
	}{
		{"Baghdad\ten", "Baghdad", "en", "baghdad", true},
		{"بغداد\tar\tBaghdad", "بغداد", "ar", "baghdad", true},
		{"Zain Iraq\tEN\t\r\n", "Zain Iraq", "en", "zain-iraq", true},
		{"# a comment\ten", "", "", "", false},
		{"   ", "", "", "", false},
		{"no-language", "", "", "", false},
		{"\tar", "", "", "", false},
	} {
		term, lang, group, ok := ParseKeywordLine(c.line)
		if term != c.term || lang != c.lang || group != c.group || ok != c.ok {
			t.Errorf("ParseKeywordLine(%q) = %q %q %q %v, want %q %q %q %v", c.line, term, lang, group, ok, c.term, c.lang, c.group, c.ok)
		}
	}
	if _, _, g, _ := ParseKeywordLine("هەولێر\tckb"); g != KeywordGroup("هەولێر") {
		t.Errorf("no group: %q", g)
	}
}
