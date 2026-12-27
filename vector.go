package contracts

import (
	"encoding/hex"
	"strconv"
)

// TextVectorKey is the key of a record on analysis.text_vectors.v1: the
// text's hash in hex, the piece, the number of values and the model, with
// colons between them. Since v1.20.0.
func TextVectorKey(textHash []byte, piece, dims uint32, model string) string {
	return hex.EncodeToString(textHash) + ":" + strconv.Itoa(int(piece)) + ":" + strconv.Itoa(int(dims)) + ":" + model
}
