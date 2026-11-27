// Package idgen generates random identifiers and invite keys.
package idgen

import (
	"crypto/rand"
	"encoding/hex"
	"math/big"
	"strings"

	"taskbot/internal/platform/digits"
)

// KeyAlphabet excludes confusing characters (O/0, I/1, L).
const KeyAlphabet = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"

// InviteKey returns a key like "MEPH-7K2Q" with groups of groupLen separated by '-'.
func InviteKey(groups, groupLen int) string {
	var b strings.Builder
	for g := 0; g < groups; g++ {
		if g > 0 {
			b.WriteByte('-')
		}
		for i := 0; i < groupLen; i++ {
			n, err := rand.Int(rand.Reader, big.NewInt(int64(len(KeyAlphabet))))
			if err != nil {
				panic(err)
			}
			b.WriteByte(KeyAlphabet[n.Int64()])
		}
	}
	return b.String()
}

// NormalizeKey uppercases a user-typed key and maps look-alike characters.
func NormalizeKey(s string) string {
	s = strings.ToUpper(strings.TrimSpace(digits.ToLatin(s)))
	return strings.NewReplacer(" ", "", "_", "-", "—", "-", "–", "-").Replace(s)
}

// ID returns a random 16-byte hex identifier.
func ID() string {
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}
