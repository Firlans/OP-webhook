package openproject

import (
	"crypto/hmac"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"testing"
)

func signSHA256(secret string, body []byte) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write(body)
	return hex.EncodeToString(m.Sum(nil))
}

func signSHA1(secret string, body []byte) string {
	m := hmac.New(sha1.New, []byte(secret))
	m.Write(body)
	return hex.EncodeToString(m.Sum(nil))
}

func TestVerifySignature(t *testing.T) {
	secret := "super-secret"
	body := []byte(`{"action":"work_package:created"}`)

	tests := []struct {
		name    string
		header  string
		wantErr error
	}{
		{
			name:   "sha256 prefixed",
			header: "sha256=" + signSHA256(secret, body),
		},
		{
			name:   "sha1 prefixed",
			header: "sha1=" + signSHA1(secret, body),
		},
		{
			name:   "sha256 unprefixed",
			header: signSHA256(secret, body),
		},
		{
			name:   "sha1 unprefixed",
			header: signSHA1(secret, body),
		},
		{
			name:    "missing header",
			header:  "",
			wantErr: ErrMissingSignature,
		},
		{
			name:    "wrong digest",
			header:  "sha256=" + signSHA256("other-secret", body),
			wantErr: ErrInvalidSignature,
		},
		{
			name:    "malformed header",
			header:  "md5=1234",
			wantErr: ErrInvalidSignature,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := VerifySignature(secret, body, tc.header)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("VerifySignature() error = %v, want %v", err, tc.wantErr)
			}
		})
	}
}
