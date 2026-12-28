package webpush

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"io"
	"math/big"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/hkdf"
)

func TestVAPIDHeaderVerification(t *testing.T) {
	keys, err := GenerateVAPIDKeys("mailto:admin@familyfund.example")
	if err != nil {
		t.Fatalf("GenerateVAPIDKeys: %v", err)
	}

	header, err := BuildVAPIDHeader("https://fcm.googleapis.com/fcm/send/abc123", keys, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("BuildVAPIDHeader: %v", err)
	}
	if !strings.HasPrefix(header, "vapid t=") || !strings.Contains(header, ", k="+keys.PublicKey) {
		t.Fatalf("unexpected VAPID header: %q", header)
	}

	tokenPart := strings.TrimPrefix(strings.Split(header, ",")[0], "vapid t=")
	parts := strings.Split(tokenPart, ".")
	if len(parts) != 3 {
		t.Fatalf("expected 3 JWT parts, got %d", len(parts))
	}

	pubBytes, _ := decodeBase64URL(keys.PublicKey)
	pubKey := &ecdsa.PublicKey{
		Curve: elliptic.P256(),
		X:     new(big.Int).SetBytes(pubBytes[1:33]),
		Y:     new(big.Int).SetBytes(pubBytes[33:65]),
	}
	sigBytes, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || len(sigBytes) != 64 {
		t.Fatalf("invalid signature bytes: %v len=%d", err, len(sigBytes))
	}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	r := new(big.Int).SetBytes(sigBytes[:32])
	s := new(big.Int).SetBytes(sigBytes[32:])
	if !ecdsa.Verify(pubKey, digest[:], r, s) {
		t.Fatal("VAPID ES256 JWT signature did not verify")
	}
}

func TestEncryptPayloadAcceptsExistingBrowserSubscriptions(t *testing.T) {
	device, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	// The previous browser client used btoa, including padding and the standard alphabet.
	publicKey := base64.StdEncoding.EncodeToString(device.PublicKey().Bytes())
	auth := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{0xfb, 0xff}, 8))
	if _, err := EncryptPayload([]byte("Reminder"), publicKey, auth); err != nil {
		t.Fatal(err)
	}
}

func TestRFC8291EncryptDecryptRoundTrip(t *testing.T) {
	uaPriv, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	authSecret := make([]byte, 16)
	_, _ = rand.Read(authSecret)

	uaPubB64 := base64.RawURLEncoding.EncodeToString(uaPriv.PublicKey().Bytes())
	authB64 := base64.RawURLEncoding.EncodeToString(authSecret)
	plaintext := []byte(`{"title":"Payment Reminder","body":"Due soon"}`)

	encrypted, err := EncryptPayload(plaintext, uaPubB64, authB64)
	if err != nil {
		t.Fatalf("EncryptPayload: %v", err)
	}

	// Parse RFC 8188 header: salt(16) || rs(4) || idlen(1) || asPub(idlen) || ciphertext
	if len(encrypted) < 21 {
		t.Fatalf("ciphertext too short: %d", len(encrypted))
	}
	salt := encrypted[:16]
	rs := binary.BigEndian.Uint32(encrypted[16:20])
	if rs != maxRecordSize {
		t.Fatalf("unexpected record size: %d", rs)
	}
	idLen := int(encrypted[20])
	if idLen != 65 {
		t.Fatalf("unexpected keyid length: %d", idLen)
	}
	asPubBytes := encrypted[21 : 21+idLen]
	ciphertext := encrypted[21+idLen:]

	asPub, err := ecdh.P256().NewPublicKey(asPubBytes)
	if err != nil {
		t.Fatal(err)
	}
	sharedSecret, err := uaPriv.ECDH(asPub)
	if err != nil {
		t.Fatal(err)
	}

	uaPubBytes := uaPriv.PublicKey().Bytes()
	keyInfo := append([]byte("WebPush: info\x00"), uaPubBytes...)
	keyInfo = append(keyInfo, asPubBytes...)
	ikm := make([]byte, 32)
	if _, err := io.ReadFull(hkdf.New(sha256.New, sharedSecret, authSecret, keyInfo), ikm); err != nil {
		t.Fatal(err)
	}
	cek := make([]byte, 16)
	if _, err := io.ReadFull(hkdf.New(sha256.New, ikm, salt, []byte("Content-Encoding: aes128gcm\x00")), cek); err != nil {
		t.Fatal(err)
	}
	nonce := make([]byte, 12)
	if _, err := io.ReadFull(hkdf.New(sha256.New, ikm, salt, []byte("Content-Encoding: nonce\x00")), nonce); err != nil {
		t.Fatal(err)
	}

	block, err := aes.NewCipher(cek)
	if err != nil {
		t.Fatal(err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		t.Fatal(err)
	}
	decrypted, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		t.Fatalf("decrypt failed: %v", err)
	}
	if decrypted[len(decrypted)-1] != 0x02 {
		t.Fatalf("expected final record delimiter 0x02, got 0x%02x", decrypted[len(decrypted)-1])
	}
	if !bytes.Equal(decrypted[:len(decrypted)-1], plaintext) {
		t.Fatalf("got %q, want %q", decrypted[:len(decrypted)-1], plaintext)
	}
}
