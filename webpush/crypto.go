package webpush

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/url"
	"strings"
	"time"

	"golang.org/x/crypto/hkdf"
)

const (
	maxRecordSize = 4096
)

var (
	ErrInvalidSubscription = errors.New("webpush: invalid push subscription keys")
	ErrInvalidVAPIDKey     = errors.New("webpush: invalid VAPID key")
	ErrPayloadTooLarge     = errors.New("webpush: encrypted payload exceeds record size")
)

type VAPIDKeys struct {
	Subject    string
	PublicKey  string // base64url uncompressed P-256 point (65 bytes)
	PrivateKey string // base64url 32-byte P-256 scalar d
}

// GenerateVAPIDKeys creates a fresh P-256 VAPID key pair encoded as raw base64url strings.
func GenerateVAPIDKeys(subject string) (VAPIDKeys, error) {
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return VAPIDKeys{}, err
	}
	pubBytes, err := priv.PublicKey.Bytes()
	if err != nil {
		return VAPIDKeys{}, err
	}
	privBytes := make([]byte, 32)
	priv.D.FillBytes(privBytes)

	return VAPIDKeys{
		Subject:    subject,
		PublicKey:  base64.RawURLEncoding.EncodeToString(pubBytes),
		PrivateKey: base64.RawURLEncoding.EncodeToString(privBytes),
	}, nil
}

// BuildVAPIDHeader constructs the RFC 8292 Authorization and Crypto-Key header value using ES256 JWT.
func BuildVAPIDHeader(endpoint string, keys VAPIDKeys, now time.Time) (string, error) {
	if keys.Subject == "" || keys.PublicKey == "" || keys.PrivateKey == "" {
		return "", ErrInvalidVAPIDKey
	}

	parsed, err := url.Parse(endpoint)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return "", fmt.Errorf("%w: invalid endpoint URL", ErrInvalidSubscription)
	}
	audience := parsed.Scheme + "://" + parsed.Host

	priv, err := parseVAPIDPrivateKey(keys.PrivateKey, keys.PublicKey)
	if err != nil {
		return "", err
	}

	if now.IsZero() {
		now = time.Now().UTC()
	}

	headerJSON, err := json.Marshal(map[string]string{
		"typ": "JWT",
		"alg": "ES256",
	})
	if err != nil {
		return "", err
	}
	claimsJSON, err := json.Marshal(map[string]any{
		"aud": audience,
		"exp": now.Add(12 * time.Hour).Unix(),
		"sub": keys.Subject,
	})
	if err != nil {
		return "", err
	}

	signingInput := base64.RawURLEncoding.EncodeToString(headerJSON) + "." + base64.RawURLEncoding.EncodeToString(claimsJSON)
	digest := sha256.Sum256([]byte(signingInput))

	r, s, err := ecdsa.Sign(rand.Reader, priv, digest[:])
	if err != nil {
		return "", err
	}

	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	s.FillBytes(sig[32:])

	token := signingInput + "." + base64.RawURLEncoding.EncodeToString(sig)

	return fmt.Sprintf("vapid t=%s, k=%s", token, keys.PublicKey), nil
}

// EncryptPayload encrypts plaintext using RFC 8291 (aes128gcm content encoding).
func EncryptPayload(plaintext []byte, uaPublicKeyB64, authSecretB64 string) ([]byte, error) {
	uaPubBytes, err := decodeSubscriptionKey(uaPublicKeyB64)
	if err != nil || len(uaPubBytes) != 65 || uaPubBytes[0] != 0x04 {
		return nil, ErrInvalidSubscription
	}
	authSecret, err := decodeSubscriptionKey(authSecretB64)
	if err != nil || len(authSecret) < 16 {
		return nil, ErrInvalidSubscription
	}

	localPriv, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	salt := make([]byte, 16)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return nil, err
	}

	return encryptWithEphemeral(plaintext, uaPubBytes, authSecret, localPriv, salt)
}

func encryptWithEphemeral(plaintext, uaPubBytes, authSecret []byte, localPriv *ecdh.PrivateKey, salt []byte) ([]byte, error) {
	if len(salt) != 16 {
		return nil, errors.New("webpush: salt must be 16 bytes")
	}

	curve := ecdh.P256()
	uaPub, err := curve.NewPublicKey(uaPubBytes)
	if err != nil {
		return nil, ErrInvalidSubscription
	}

	ecdhSecret, err := localPriv.ECDH(uaPub)
	if err != nil {
		return nil, err
	}
	asPubBytes := localPriv.PublicKey().Bytes()

	// RFC 8291 Section 3.4: key_info = "WebPush: info\x00" || ua_public || as_public
	keyInfo := make([]byte, 0, len("WebPush: info\x00")+len(uaPubBytes)+len(asPubBytes))
	keyInfo = append(keyInfo, "WebPush: info\x00"...)
	keyInfo = append(keyInfo, uaPubBytes...)
	keyInfo = append(keyInfo, asPubBytes...)

	ikm, err := hkdfDerive(ecdhSecret, authSecret, keyInfo, 32)
	if err != nil {
		return nil, err
	}

	cek, err := hkdfDerive(ikm, salt, []byte("Content-Encoding: aes128gcm\x00"), 16)
	if err != nil {
		return nil, err
	}
	nonce, err := hkdfDerive(ikm, salt, []byte("Content-Encoding: nonce\x00"), 12)
	if err != nil {
		return nil, err
	}

	// RFC 8188 single-record framing: plaintext || 0x02 (last record delimiter).
	if len(plaintext)+1+16 > maxRecordSize {
		return nil, ErrPayloadTooLarge
	}
	record := make([]byte, len(plaintext)+1)
	copy(record, plaintext)
	record[len(plaintext)] = 0x02

	block, err := aes.NewCipher(cek)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	ciphertext := gcm.Seal(nil, nonce, record, nil)

	// RFC 8188 aes128gcm header: salt(16) || rs(4) || idlen(1) || keyid(65)
	out := make([]byte, 0, 16+4+1+len(asPubBytes)+len(ciphertext))
	out = append(out, salt...)
	rsBuf := make([]byte, 4)
	binary.BigEndian.PutUint32(rsBuf, maxRecordSize)
	out = append(out, rsBuf...)
	out = append(out, byte(len(asPubBytes)))
	out = append(out, asPubBytes...)
	out = append(out, ciphertext...)

	return out, nil
}

func hkdfDerive(secret, salt, info []byte, length int) ([]byte, error) {
	out := make([]byte, length)
	if _, err := io.ReadFull(hkdf.New(sha256.New, secret, salt, info), out); err != nil {
		return nil, err
	}
	return out, nil
}

func parseVAPIDPrivateKey(privB64, pubB64 string) (*ecdsa.PrivateKey, error) {
	privBytes, err := decodeBase64URL(privB64)
	if err != nil || len(privBytes) != 32 {
		return nil, ErrInvalidVAPIDKey
	}
	pubBytes, err := decodeBase64URL(pubB64)
	if err != nil || len(pubBytes) != 65 || pubBytes[0] != 0x04 {
		return nil, ErrInvalidVAPIDKey
	}

	pubECDH, err := ecdh.P256().NewPublicKey(pubBytes)
	if err != nil {
		return nil, ErrInvalidVAPIDKey
	}
	_ = pubECDH

	x := new(big.Int).SetBytes(pubBytes[1:33])
	y := new(big.Int).SetBytes(pubBytes[33:65])
	d := new(big.Int).SetBytes(privBytes)

	return &ecdsa.PrivateKey{
		PublicKey: ecdsa.PublicKey{
			Curve: elliptic.P256(),
			X:     x,
			Y:     y,
		},
		D: d,
	}, nil
}

func decodeBase64URL(s string) ([]byte, error) {
	s = strings.TrimRight(strings.TrimSpace(s), "=")
	return base64.RawURLEncoding.DecodeString(s)
}

func decodeSubscriptionKey(s string) ([]byte, error) {
	// Before switching to PushSubscription.toJSON, the browser stored standard Base64.
	if strings.ContainsAny(s, "+/") {
		return base64.StdEncoding.DecodeString(strings.TrimSpace(s))
	}
	return decodeBase64URL(s)
}
