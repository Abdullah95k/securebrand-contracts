package contracts

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// FacebookHandleSHA256 is Erasure.subject_handle_sha256 (since v1.18.0) for a
// Facebook address name (facebook.com/<name>, without the "@"). Facebook takes
// Ahmad.Demo.7 and ahmaddemo7 for one name, so capitals and dots don't count.
// Empty for an empty name.
//
// In ClickHouse:
//
//	lower(hex(SHA256(concat('fb|handle|', replaceAll(lower(handle), '.', '')))))
//
// In PostgreSQL:
//
//	encode(sha256(convert_to('fb|handle|' || replace(lower(handle), '.', ''), 'UTF8')), 'hex')
func FacebookHandleSHA256(handle string) string {
	name := strings.ReplaceAll(strings.ToLower(handle), ".", "")
	if name == "" {
		return ""
	}
	sum := sha256.Sum256([]byte("fb|handle|" + name))
	return hex.EncodeToString(sum[:])
}
