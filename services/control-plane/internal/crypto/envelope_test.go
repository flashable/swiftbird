package crypto

import (
	"bytes"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"testing"
	"time"
)

func TestEnvelopeSealOpenAndTamperRejection(t *testing.T) {
	signer, err := NewSigner("")
	if err != nil {
		t.Fatalf("NewSigner: %v", err)
	}

	clientPriv, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("GenerateKey: %v", err)
	}
	clientPubB64 := base64.StdEncoding.EncodeToString(clientPriv.PublicKey().Bytes())

	plaintext := []byte(`{"log":{"level":"warn"},"outbounds":[{"type":"vless","tag":"ep-1"}]}`)
	env, err := signer.Seal(clientPubB64, plaintext, 5*time.Minute)
	if err != nil {
		t.Fatalf("Seal: %v", err)
	}

	got, err := Open(env, clientPriv, signer.PublicKeyBase64())
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if !bytes.Equal(got, plaintext) {
		t.Fatalf("plaintext mismatch: got %s", got)
	}

	// Tamper ciphertext => must fail signature verification
	tampered := *env
	tampered.Ciphertext = base64.StdEncoding.EncodeToString([]byte("tampered-ciphertext"))
	if _, err := Open(&tampered, clientPriv, signer.PublicKeyBase64()); err == nil {
		t.Fatalf("expected tampered envelope to fail verification")
	}

	// Wrong client private key => must fail decryption
	otherPriv, _ := ecdh.X25519().GenerateKey(rand.Reader)
	if _, err := Open(env, otherPriv, signer.PublicKeyBase64()); err == nil {
		t.Fatalf("expected wrong client private key to fail decryption")
	}
}
