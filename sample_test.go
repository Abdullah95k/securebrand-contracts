package contracts

import (
	"fmt"
	"testing"
)

// The draw is fixed for each ID, holds its share, and a larger share only
// adds comments.
func TestInCommentSample(t *testing.T) {
	const n = 20000
	in := 0
	for i := range n {
		id := fmt.Sprintf("tt:comment:%d", i)
		tenth := InCommentSample(id, 0.10)
		if tenth {
			in++
			if !InCommentSample(id, 0.20) {
				t.Fatalf("%s is in a tenth and not in a fifth", id)
			}
		}
		if InCommentSample(id, 0) || !InCommentSample(id, 1) {
			t.Fatalf("%s: a share of 0 draws nothing, one of 1 everything", id)
		}
	}
	if share := float64(in) / n; share < 0.09 || share > 0.11 {
		t.Fatalf("drawn: %.3f of the comments, want about 0.10", share)
	}
	// Three fixed answers, so that nobody changes the draw by accident.
	for id, want := range map[string]bool{"tt:comment:3": true, "tt:comment:30": true, "tt:comment:1": false} {
		if got := InCommentSample(id, 0.10); got != want {
			t.Errorf("%s: %v, want %v", id, got, want)
		}
	}
}
