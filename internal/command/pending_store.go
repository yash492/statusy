package command

import (
	"crypto/rand"
	"encoding/base64"
)

// randomToken is 32 random bytes.
func randomToken() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b) // never fails
	return base64.RawURLEncoding.EncodeToString(b)
}
