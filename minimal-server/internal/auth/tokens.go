package auth

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
)

// hashToken returns the SHA-256 digest of a token or password hash fingerprint.
func hashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// verifyPKCE reports whether verifier matches an S256 code challenge.
func verifyPKCE(verifier, challenge string) bool {
	sum := sha256.Sum256([]byte(verifier))
	computed := base64.RawURLEncoding.EncodeToString(sum[:])
	return subtle.ConstantTimeCompare([]byte(computed), []byte(challenge)) == 1
}
