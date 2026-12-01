package auth

import (
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/url"
)

var errRepeatedParameter = errors.New("repeated parameter")

// valuesToMap converts url.Values into a single-value map, returning an error
// if any parameter appears more than once.
func valuesToMap(values url.Values) (map[string]string, error) {
	out := make(map[string]string, len(values))
	for k, v := range values {
		if len(v) != 1 {
			return nil, errRepeatedParameter
		}
		out[k] = v[0]
	}
	return out, nil
}

// isValidChallenge checks that challenge is a canonical unpadded base64url
// SHA-256 digest (RFC 7636 S256).
func isValidChallenge(challenge string) bool {
	if len(challenge) != base64.RawURLEncoding.EncodedLen(sha256.Size) {
		return false
	}
	_, err := base64.RawURLEncoding.Strict().DecodeString(challenge)
	return err == nil
}
