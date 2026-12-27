package contracts

import "testing"

func TestTextVectorKey(t *testing.T) {
	hash := []byte{0x00, 0x01, 0xfe, 0xff, 0x10, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0x0a}
	if got, want := TextVectorKey(hash, 2, 512, "qwen3-embedding-8b"), "0001feff10000000000000000000000a:2:512:qwen3-embedding-8b"; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}
