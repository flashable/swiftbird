package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"time"

	"golang.org/x/crypto/hkdf"
)

const (
	hkdfInfo = "swiftbird-config-envelope-v1"
)

// Envelope represents an end-to-end encrypted, Ed25519-signed node config payload.
// Plaintext config is never written to disk by clients.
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

type Signer struct {
	priv ed25519.PrivateKey
	pub  ed25519.PublicKey
}

func NewSigner(seedHex string) (*Signer, error) {
	var seed []byte
	if seedHex != "" {
		decoded, err := hex.DecodeString(seedHex)
		if err != nil {
			return nil, fmt.Errorf("invalid CONFIG_SIGNING_SEED_HEX: %w", err)
		}
		if len(decoded) != ed25519.SeedSize {
			return nil, fmt.Errorf("CONFIG_SIGNING_SEED_HEX must be %d bytes (%d hex chars)", ed25519.SeedSize, ed25519.SeedSize*2)
		}
		seed = decoded
	} else {
		seed = make([]byte, ed25519.SeedSize)
		if _, err := io.ReadFull(rand.Reader, seed); err != nil {
			return nil, err
		}
	}
	priv := ed25519.NewKeyFromSeed(seed)
	pub := priv.Public().(ed25519.PublicKey)
	return &Signer{priv: priv, pub: pub}, nil
}

func (s *Signer) PublicKeyBase64() string {
	return base64.StdEncoding.EncodeToString(s.pub)
}

// SignBytes creates an Ed25519 signature for public manifests (e.g., API failover endpoint lists).
func (s *Signer) SignBytes(payload []byte) string {
	return base64.StdEncoding.EncodeToString(ed25519.Sign(s.priv, payload))
}

func VerifyBytes(pubKeyB64 string, payload []byte, sigB64 string) bool {
	pub, err := base64.StdEncoding.DecodeString(pubKeyB64)
	if err != nil || len(pub) != ed25519.PublicKeySize {
		return false
	}
	sig, err := base64.StdEncoding.DecodeString(sigB64)
	if err != nil {
		return false
	}
	return ed25519.Verify(ed25519.PublicKey(pub), payload, sig)
}

func (s *Signer) Seal(clientPubB64 string, plaintext []byte, ttl time.Duration) (*Envelope, error) {
	clientPubBytes, err := base64.StdEncoding.DecodeString(clientPubB64)
	if err != nil {
		return nil, fmt.Errorf("invalid base64 client_ephemeral_pub: %w", err)
	}
	curve := ecdh.X25519()
	clientPub, err := curve.NewPublicKey(clientPubBytes)
	if err != nil {
		return nil, fmt.Errorf("invalid X25519 client public key: %w", err)
	}

	serverEphPriv, err := curve.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	sharedSecret, err := serverEphPriv.ECDH(clientPub)
	if err != nil {
		return nil, err
	}

	aesKey, err := deriveAESKey(sharedSecret, serverEphPriv.PublicKey().Bytes(), clientPubBytes)
	if err != nil {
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

	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	issuedAt := now.Unix()
	expiresAt := now.Add(ttl).Unix()

	aad := buildAAD(issuedAt, expiresAt)
	ciphertext := gcm.Seal(nil, nonce, plaintext, aad)

	serverEphPubBytes := serverEphPriv.PublicKey().Bytes()
	sigMsg := buildSignaturePayload(serverEphPubBytes, nonce, ciphertext, issuedAt, expiresAt)
	sig := ed25519.Sign(s.priv, sigMsg)

	return &Envelope{
		Algorithm:          "X25519-HKDF-SHA256-AES256GCM-ED25519",
		ServerEphemeralPub: base64.StdEncoding.EncodeToString(serverEphPubBytes),
		Nonce:              base64.StdEncoding.EncodeToString(nonce),
		Ciphertext:         base64.StdEncoding.EncodeToString(ciphertext),
		IssuedAt:           issuedAt,
		ExpiresAt:          expiresAt,
		Signature:          base64.StdEncoding.EncodeToString(sig),
		SigningPubKey:      s.PublicKeyBase64(),
	}, nil
}

// Open verifies the Ed25519 signature, expiration, and decrypts the AES-256-GCM payload in memory.
func Open(env *Envelope, clientPriv *ecdh.PrivateKey, expectedSigningPubB64 string) ([]byte, error) {
	if env == nil {
		return nil, errors.New("nil envelope")
	}
	if time.Now().UTC().Unix() > env.ExpiresAt {
		return nil, errors.New("config envelope expired")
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

	sigMsg := buildSignaturePayload(serverEphPubBytes, nonce, ciphertext, env.IssuedAt, env.ExpiresAt)
	if !ed25519.Verify(ed25519.PublicKey(signingPubBytes), sigMsg, sig) {
		return nil, errors.New("invalid envelope signature")
	}

	curve := ecdh.X25519()
	serverPub, err := curve.NewPublicKey(serverEphPubBytes)
	if err != nil {
		return nil, err
	}
	sharedSecret, err := clientPriv.ECDH(serverPub)
	if err != nil {
		return nil, err
	}

	aesKey, err := deriveAESKey(sharedSecret, serverEphPubBytes, clientPriv.PublicKey().Bytes())
	if err != nil {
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

	aad := buildAAD(env.IssuedAt, env.ExpiresAt)
	plaintext, err := gcm.Open(nil, nonce, ciphertext, aad)
	if err != nil {
		return nil, fmt.Errorf("failed to decrypt envelope: %w", err)
	}
	return plaintext, nil
}

func deriveAESKey(sharedSecret, serverPub, clientPub []byte) ([]byte, error) {
	saltHash := sha256.New()
	saltHash.Write(serverPub)
	saltHash.Write(clientPub)
	salt := saltHash.Sum(nil)

	r := hkdf.New(sha256.New, sharedSecret, salt, []byte(hkdfInfo))
	key := make([]byte, 32)
	if _, err := io.ReadFull(r, key); err != nil {
		return nil, err
	}
	return key, nil
}

func buildAAD(issuedAt, expiresAt int64) []byte {
	buf := make([]byte, 16)
	binary.BigEndian.PutUint64(buf[0:8], uint64(issuedAt))
	binary.BigEndian.PutUint64(buf[8:16], uint64(expiresAt))
	return buf
}

func buildSignaturePayload(serverPub, nonce, ciphertext []byte, issuedAt, expiresAt int64) []byte {
	aad := buildAAD(issuedAt, expiresAt)
	h := sha256.New()
	h.Write([]byte(hkdfInfo))
	h.Write(serverPub)
	h.Write(nonce)
	h.Write(aad)
	h.Write(ciphertext)
	return h.Sum(nil)
}
