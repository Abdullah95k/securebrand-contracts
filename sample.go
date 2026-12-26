package contracts

import (
	"crypto/sha256"
	"encoding/binary"
)

// InCommentSample says whether a comment is drawn for the sample of the
// analysis (ItemAnalysis.read_reason "sample") at a share between 0 and 1.
// Only its content_id decides, for replies too, so the same comment gets the
// same answer everywhere and at any time. The share has been 0.10 since the
// draw began on 11 November 2026. An ID that an erasure replaced gives no
// answer about the comment it stood for. Since v1.19.1.
func InCommentSample(contentID string, share float64) bool {
	h := sha256.Sum256([]byte("sb-analysis sample:" + contentID))
	// The first 53 bits as a fraction in [0, 1).
	return float64(binary.BigEndian.Uint64(h[:8])>>11)/(1<<53) < share
}
