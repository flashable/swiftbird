package envelope

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"time"

	"golang.org/x/crypto/hkdf"
)

const hkdfInfo = "swiftbird-config-envelope-v1"

type Envelope struct {
	Algorithm          string `json:"algorithm"`
	ServerEphemeralPub string `json:"server_ephemeral_pub"`
	Nonce              string `json:"nonce"`
	Ciphertext         string `json:"ciphertext"`
	IssuedAt           int64  `json:"issued_at"`
	ExpiresAt          int64  `json:"expires_at"`
	Signature          string `json:"signature"`
	SigningPubKey      string `json:"signing_pub_key"`
}

func GenerateX25519KeyPair() (privB64 string, pubB64 string, err error) {
	priv, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return "", "", err
	}
	return base64.StdEncoding.EncodeToString(priv.Bytes()),
		base64.StdEncoding.EncodeToString(priv.PublicKey().Bytes()), nil
}

// OpenInMemory verifies Ed25519 signature, TTL, and decrypts the sing-box config JSON in memory.
func OpenInMemory(env *Envelope, clientPrivB64, expectedSigningPubB64 string) ([]byte, error) {
	if env == nil {
		return nil, errors.New("nil envelope")
	}
	if time.Now().UTC().Unix() > env.ExpiresAt {
		return nil, errors.New("envelope expired")
	}
	privBytes, err := base64.StdEncoding.DecodeString(clientPrivB64)
	if err != nil {
		return nil, fmt.Errorf("decode client private key: %w", err)
	}
	clientPriv, err := ecdh.X25519().NewPrivateKey(privBytes)
	if err != nil {
		return nil, fmt.Errorf("parse X25519 private key: %w", err)
	}

	pubKeyB64 := expectedSigningPubB64
	if pubKeyB64 == "" {
		pubKeyB64 = env.SigningPubKey
	}
	signingPubBytes, err := base64.StdEncoding.DecodeString(pubKeyB64)
	if err != nil || len(signingPubBytes) != ed25519.PublicKeySize {
		return nil, errors.New("invalid signing public key")
	}

	serverEphPubBytes, err := base64.StdEncoding.DecodeString(env.ServerEphemeralPub)
	if err != nil {
		return nil, err
	}
	nonce, err := base64.StdEncoding.DecodeString(env.Nonce)
	if err != nil {
		return nil, err
	}
	ciphertext, err := base64.StdEncoding.DecodeString(env.Ciphertext)
	if err != nil {
		return nil, err
	}
	sig, err := base64.StdEncoding.DecodeString(env.Signature)
	if err != nil {
		return nil, err
	}

	aad := make([]byte, 16)
	binary.BigEndian.PutUint64(aad[0:8], uint64(env.IssuedAt))
	binary.BigEndian.PutUint64(aad[8:16], uint64(env.ExpiresAt))

	sigHash := sha256.New()
	sigHash.Write([]byte(hkdfInfo))
	sigHash.Write(serverEphPubBytes)
	sigHash.Write(nonce)
	sigHash.Write(aad)
	sigHash.Write(ciphertext)
	if !ed25519.Verify(ed25519.PublicKey(signingPubBytes), sigHash.Sum(nil), sig) {
		return nil, errors.New("envelope Ed25519 signature verification failed")
	}

	serverPub, err := ecdh.X25519().NewPublicKey(serverEphPubBytes)
	if err != nil {
		return nil, err
	}
	sharedSecret, err := clientPriv.ECDH(serverPub)
	if err != nil {
		return nil, err
	}

	saltHash := sha256.New()
	saltHash.Write(serverEphPubBytes)
	saltHash.Write(clientPriv.PublicKey().Bytes())
	r := hkdf.New(sha256.New, sharedSecret, saltHash.Sum(nil), []byte(hkdfInfo))
	aesKey := make([]byte, 32)
	if _, err := io.ReadFull(r, aesKey); err != nil {
		return nil, err
	}

	block, err := aes.NewCipher(aesKey)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return gcm.Open(nil, nonce, ciphertext, aad)
}
