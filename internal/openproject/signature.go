package openproject

import (
	"crypto/hmac"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"hash"
	"strings"
)

const SignatureHeader = "X-OpenProject-Signature"

var (
	ErrMissingSignature = errors.New("missing X-OpenProject-Signature header")
	ErrInvalidSignature = errors.New("invalid webhook signature")
)

// VerifySignature validates an OpenProject HMAC webhook signature against the raw payload bytes.
// It supports "sha256=<hex>", "sha1=<hex>", and unprefixed SHA-256 (64 hex chars) or SHA-1 (40 hex chars).
func VerifySignature(secret string, body []byte, signatureHeader string) error {
	header := strings.TrimSpace(signatureHeader)
	if header == "" {
		return ErrMissingSignature
	}

	hashFn, hexSig, ok := parseSignatureHeader(header)
	if !ok {
		return ErrInvalidSignature
	}

	gotMAC, err := hex.DecodeString(hexSig)
	if err != nil {
		return ErrInvalidSignature
	}

	mac := hmac.New(hashFn, []byte(secret))
	mac.Write(body)
	expectedMAC := mac.Sum(nil)

	if !hmac.Equal(expectedMAC, gotMAC) {
		return ErrInvalidSignature
	}
	return nil
}

func parseSignatureHeader(header string) (func() hash.Hash, string, bool) {
	lower := strings.ToLower(header)
	switch {
	case strings.HasPrefix(lower, "sha256="):
		return sha256.New, strings.TrimSpace(header[len("sha256="):]), true
	case strings.HasPrefix(lower, "sha1="):
		return sha1.New, strings.TrimSpace(header[len("sha1="):]), true
	case len(header) == 64:
		return sha256.New, header, true
	case len(header) == 40:
		return sha1.New, header, true
	default:
		return nil, "", false
	}
}
