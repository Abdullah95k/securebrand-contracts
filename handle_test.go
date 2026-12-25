package contracts

import "testing"

func TestFacebookHandleSHA256(t *testing.T) {
	const want = "0f9c9719c50756bd1a2f5ef50c6e20f8d56050a1e22a3746684448a6e5ccf8dd"
	for _, h := range []string{"Ahmad.Demo.7", "ahmaddemo7", "AHMADDEMO7"} {
		if got := FacebookHandleSHA256(h); got != want {
			t.Errorf("%s: %s", h, got)
		}
	}
	if FacebookHandleSHA256("ahmaddemo8") == want {
		t.Error("another name has the same hash")
	}
	if got := FacebookHandleSHA256(""); got != "" {
		t.Errorf("no name: %s", got)
	}
}
