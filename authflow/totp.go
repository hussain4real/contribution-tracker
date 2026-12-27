package authflow

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/url"
	"strings"
	"time"

	"go.laravel.com/crypt"
)

const (
	totpPeriodSeconds    = 30
	totpDigits           = 6
	totpDefaultSkew      = 1
	totpSecretBytes      = 20
	DefaultRecoveryCount = 8
	recoveryCodeAlphabet = "abcdefghijklmnopqrstuvwxyz0123456789"
)

var (
	ErrInvalidTOTPSecret = errors.New("authflow: invalid base32 TOTP secret")
	totpBase32Encoding   = base32.StdEncoding.WithPadding(base32.NoPadding)
)

// GenerateTOTPSecret returns a random 160-bit base32-encoded TOTP secret without padding.
func GenerateTOTPSecret() (string, error) {
	buf := make([]byte, totpSecretBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}

	return totpBase32Encoding.EncodeToString(buf), nil
}

// TOTPProvisioningURI builds an otpauth:// URI compatible with authenticator apps.
func TOTPProvisioningURI(issuer, accountName, secret string) string {
	label := accountName
	if issuer != "" {
		label = issuer + ":" + accountName
	}

	query := url.Values{}
	query.Set("secret", normalizeBase32(secret))
	if issuer != "" {
		query.Set("issuer", issuer)
	}
	query.Set("algorithm", "SHA1")
	query.Set("digits", "6")
	query.Set("period", "30")

	u := url.URL{
		Scheme:   "otpauth",
		Host:     "totp",
		Path:     "/" + label,
		RawQuery: query.Encode(),
	}

	return u.String()
}

// GenerateTOTPCode computes the 6-digit RFC 6238 HMAC-SHA1 code for secret at t.
func GenerateTOTPCode(secret string, t time.Time) (string, error) {
	key, err := decodeTOTPSecret(secret)
	if err != nil {
		return "", err
	}

	counter := uint64(t.UTC().Unix() / totpPeriodSeconds)
	return hotpCode(key, counter), nil
}

// VerifyTOTPCode validates a 6-digit TOTP code against secret within a ±1 step window.
func VerifyTOTPCode(secret, code string, now time.Time) (bool, error) {
	key, err := decodeTOTPSecret(secret)
	if err != nil {
		return false, err
	}

	code = strings.TrimSpace(code)
	if len(code) != totpDigits {
		return false, nil
	}

	currentStep := now.UTC().Unix() / totpPeriodSeconds
	matched := 0
	for delta := -totpDefaultSkew; delta <= totpDefaultSkew; delta++ {
		step := currentStep + int64(delta)
		if step < 0 {
			continue
		}
		candidate := hotpCode(key, uint64(step))
		if subtle.ConstantTimeCompare([]byte(candidate), []byte(code)) == 1 {
			matched = 1
		}
	}

	return matched == 1, nil
}

// GenerateRecoveryCodes generates count random recovery codes formatted like "xxxxxxxxxx-xxxxxxxxxx".
func GenerateRecoveryCodes(count int) ([]string, error) {
	if count <= 0 {
		count = DefaultRecoveryCount
	}

	codes := make([]string, count)
	for i := range count {
		left, err := randomAlphabetString(10)
		if err != nil {
			return nil, err
		}
		right, err := randomAlphabetString(10)
		if err != nil {
			return nil, err
		}
		codes[i] = left + "-" + right
	}

	return codes, nil
}

// VerifyAndConsumeRecoveryCode checks code in constant time and returns remaining codes with the matched one removed.
func VerifyAndConsumeRecoveryCode(codes []string, code string) ([]string, bool) {
	target := strings.TrimSpace(code)
	if target == "" {
		return codes, false
	}

	matchIdx := -1
	for i, c := range codes {
		if subtle.ConstantTimeCompare([]byte(strings.TrimSpace(c)), []byte(target)) == 1 && matchIdx == -1 {
			matchIdx = i
		}
	}
	if matchIdx == -1 {
		return codes, false
	}

	remaining := make([]string, 0, len(codes)-1)
	for i, c := range codes {
		if i != matchIdx {
			remaining = append(remaining, c)
		}
	}

	return remaining, true
}

func EncryptSecret(ctx context.Context, secret string) (string, error) {
	return crypt.EncryptString(ctx, secret)
}

func DecryptSecret(ctx context.Context, payload string) (string, error) {
	return crypt.DecryptString(ctx, payload)
}

func EncryptRecoveryCodes(ctx context.Context, codes []string) (string, error) {
	encoded, err := json.Marshal(codes)
	if err != nil {
		return "", err
	}

	return crypt.EncryptString(ctx, string(encoded))
}

func DecryptRecoveryCodes(ctx context.Context, payload string) ([]string, error) {
	raw, err := crypt.DecryptString(ctx, payload)
	if err != nil {
		return nil, err
	}

	var codes []string
	if err := json.Unmarshal([]byte(raw), &codes); err != nil {
		return nil, err
	}

	return codes, nil
}

func decodeTOTPSecret(secret string) ([]byte, error) {
	normalized := normalizeBase32(secret)
	if normalized == "" {
		return nil, ErrInvalidTOTPSecret
	}

	key, err := totpBase32Encoding.DecodeString(normalized)
	if err != nil || len(key) == 0 {
		return nil, ErrInvalidTOTPSecret
	}

	return key, nil
}

func normalizeBase32(secret string) string {
	s := strings.ToUpper(strings.TrimSpace(secret))
	s = strings.ReplaceAll(s, " ", "")
	s = strings.ReplaceAll(s, "-", "")
	return strings.TrimRight(s, "=")
}

func hotpCode(key []byte, counter uint64) string {
	var buf [8]byte
	binary.BigEndian.PutUint64(buf[:], counter)

	mac := hmac.New(sha1.New, key)
	mac.Write(buf[:])
	sum := mac.Sum(nil)

	offset := sum[len(sum)-1] & 0x0f
	code := (uint32(sum[offset]&0x7f) << 24) |
		(uint32(sum[offset+1]) << 16) |
		(uint32(sum[offset+2]) << 8) |
		uint32(sum[offset+3])

	return fmt.Sprintf("%06d", code%1_000_000)
}

func randomAlphabetString(length int) (string, error) {
	max := big.NewInt(int64(len(recoveryCodeAlphabet)))
	var b strings.Builder
	b.Grow(length)

	for range length {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		b.WriteByte(recoveryCodeAlphabet[n.Int64()])
	}

	return b.String(), nil
}
