package security

import (
	"crypto/sha256"
	"testing"
)

func TestEncryptDecryptRoundTrip(t *testing.T) {
	key := sha256.Sum256([]byte("test-key"))
	plain := "s3cret-密码-123"
	enc, err := Encrypt(key[:], plain)
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	if enc == "" || enc == plain {
		t.Fatalf("unexpected ciphertext: %q", enc)
	}
	got, err := Decrypt(key[:], enc)
	if err != nil {
		t.Fatalf("decrypt: %v", err)
	}
	if got != plain {
		t.Fatalf("roundtrip mismatch: got %q", got)
	}
	other := sha256.Sum256([]byte("other-key"))
	if _, err := Decrypt(other[:], enc); err == nil {
		t.Fatal("expected decryption error with wrong key")
	}
}

func TestEncryptDecryptEmpty(t *testing.T) {
	key := sha256.Sum256([]byte("k"))
	enc, err := Encrypt(key[:], "")
	if err != nil || enc != "" {
		t.Fatalf("empty encrypt: %q %v", enc, err)
	}
	plain, err := Decrypt(key[:], "")
	if err != nil || plain != "" {
		t.Fatalf("empty decrypt: %q %v", plain, err)
	}
}
