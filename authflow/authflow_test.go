package authflow

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"math/big"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestTOTPRFC6238VectorsAndWindow(t *testing.T) {
	// RFC 6238 ASCII secret "12345678901234567890" in base32
	secret := "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"

	cases := []struct {
		unix int64
		want string
	}{
		{59, "287082"},
		{1111111109, "081804"},
		{1111111111, "050471"},
		{1234567890, "005924"},
		{2000000000, "279037"},
	}

	for _, tc := range cases {
		at := time.Unix(tc.unix, 0).UTC()
		got, err := GenerateTOTPCode(secret, at)
		if err != nil {
			t.Fatalf("GenerateTOTPCode(%d): %v", tc.unix, err)
		}
		if got != tc.want {
			t.Fatalf("at %d: got %s, want %s", tc.unix, got, tc.want)
		}

		ok, err := VerifyTOTPCode(secret, tc.want, at)
		if err != nil || !ok {
			t.Fatalf("VerifyTOTPCode(%d) failed: ok=%v err=%v", tc.unix, ok, err)
		}
		// ±1 step window
		if ok, err := VerifyTOTPCode(secret, tc.want, at.Add(30*time.Second)); err != nil || !ok {
			t.Fatalf("VerifyTOTPCode(+30s) should accept previous step: ok=%v err=%v", ok, err)
		}
		if ok, err := VerifyTOTPCode(secret, tc.want, at.Add(-30*time.Second)); err != nil || !ok {
			t.Fatalf("VerifyTOTPCode(-30s) should accept next step: ok=%v err=%v", ok, err)
		}
		// Outside ±1 step window
		if ok, err := VerifyTOTPCode(secret, tc.want, at.Add(90*time.Second)); err != nil || ok {
			t.Fatalf("VerifyTOTPCode(+90s) should reject: ok=%v err=%v", ok, err)
		}
	}

	generated, err := GenerateTOTPSecret()
	if err != nil {
		t.Fatalf("GenerateTOTPSecret: %v", err)
	}
	uri := TOTPProvisioningURI("FamilyFund", "user@example.com", generated)
	if !strings.HasPrefix(uri, "otpauth://totp/") || !strings.Contains(uri, "secret="+generated) {
		t.Fatalf("unexpected provisioning URI: %s", uri)
	}
}

func TestRecoveryCodesGenerateAndConsume(t *testing.T) {
	codes, err := GenerateRecoveryCodes(8)
	if err != nil {
		t.Fatalf("GenerateRecoveryCodes: %v", err)
	}
	if len(codes) != 8 {
		t.Fatalf("got %d codes, want 8", len(codes))
	}

	remaining, ok := VerifyAndConsumeRecoveryCode(codes, codes[3])
	if !ok {
		t.Fatal("expected valid recovery code to match")
	}
	if len(remaining) != 7 {
		t.Fatalf("got %d remaining codes, want 7", len(remaining))
	}

	if _, ok := VerifyAndConsumeRecoveryCode(remaining, codes[3]); ok {
		t.Fatal("consumed recovery code must not validate twice")
	}
	if _, ok := VerifyAndConsumeRecoveryCode(remaining, "invalid-code"); ok {
		t.Fatal("invalid recovery code must fail")
	}
}

func TestPasskeyAllowedOrigins(t *testing.T) {
	origins := PasskeyAllowedOrigins("http://localhost:8000", "https://app.example.com, https://localhost:8000/")
	want := []string{"http://localhost:8000", "https://localhost:8000", "https://app.example.com"}
	if !slices.Equal(origins, want) {
		t.Fatalf("got %v, want %v", origins, want)
	}

	prod := PasskeyAllowedOrigins("https://familyfund.app", "")
	if !slices.Equal(prod, []string{"https://familyfund.app"}) {
		t.Fatalf("prod got %v", prod)
	}

	ipv6 := PasskeyAllowedOrigins("http://[::1]:5173", "")
	if !slices.Equal(ipv6, []string{"http://[::1]:5173", "https://[::1]:5173"}) {
		t.Fatalf("ipv6 got %v", ipv6)
	}
}

func TestCBORRoundTripAndValidation(t *testing.T) {
	var buf bytes.Buffer
	// map of 3 entries: {1: 2, 3: -7, "ok": true}
	buf.WriteByte(0xa3)
	buf.WriteByte(0x01)
	buf.WriteByte(0x02)
	buf.WriteByte(0x03)
	buf.WriteByte(0x26) // -7
	buf.Write(cborText("ok"))
	buf.WriteByte(0xf5) // true

	val, rest, err := decodeCBOR(buf.Bytes(), 0)
	if err != nil {
		t.Fatalf("decodeCBOR: %v", err)
	}
	if len(rest) != 0 {
		t.Fatalf("unexpected trailing bytes: %d", len(rest))
	}
	m, ok := val.(map[any]any)
	if !ok {
		t.Fatalf("expected map, got %T", val)
	}
	if n, ok := asInt64(mapLookup(m, int64(3))); !ok || n != -7 {
		t.Fatalf("expected key 3 = -7, got %v", mapLookup(m, int64(3)))
	}
	if b, ok := mapLookup(m, "ok").(bool); !ok || !b {
		t.Fatalf("expected key ok = true, got %v", mapLookup(m, "ok"))
	}

	if missing := mapLookup(m, "missing"); missing != nil {
		t.Fatalf("expected no value for missing key, got %v", missing)
	}

	if _, _, err := decodeCBOR([]byte{0x58, 0x10, 0x01}, 0); err == nil {
		t.Fatal("truncated CBOR byte string must fail")
	}
}

func TestWebAuthnRegistrationAndAssertionES256(t *testing.T) {
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	coseKey := encodeCOSEES256(&priv.PublicKey)
	sign := func(data []byte) []byte {
		h := sha256.Sum256(data)
		sig, err := ecdsa.SignASN1(rand.Reader, priv, h[:])
		if err != nil {
			t.Fatal(err)
		}
		return sig
	}

	runWebAuthnRoundTrip(t, coseKey, coseAlgES256, sign)
}

func TestWebAuthnRegistrationAndAssertionRS256(t *testing.T) {
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}

	coseKey := encodeCOSERS256(&priv.PublicKey)
	sign := func(data []byte) []byte {
		h := sha256.Sum256(data)
		sig, err := rsa.SignPKCS1v15(rand.Reader, priv, crypto.SHA256, h[:])
		if err != nil {
			t.Fatal(err)
		}
		return sig
	}

	runWebAuthnRoundTrip(t, coseKey, coseAlgRS256, sign)
}

func TestWebAuthnRegistrationAndAssertionEdDSA(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	coseKey := encodeCOSEEdDSA(pub)
	sign := func(data []byte) []byte {
		return ed25519.Sign(priv, data)
	}

	runWebAuthnRoundTrip(t, coseKey, coseAlgEdDSA, sign)
}

func runWebAuthnRoundTrip(t *testing.T, coseKey []byte, wantAlg int64, sign func([]byte) []byte) {
	t.Helper()
	appURL := "https://familyfund.test"
	challenge := base64.RawURLEncoding.EncodeToString([]byte("0123456789abcdef0123456789abcdef"))
	credID := []byte("credential-id-123")
	rpHash := sha256.Sum256([]byte("familyfund.test"))

	var authData bytes.Buffer
	authData.Write(rpHash[:])
	authData.WriteByte(authDataFlagUP | authDataFlagAT)
	var cnt [4]byte
	binary.BigEndian.PutUint32(cnt[:], 1)
	authData.Write(cnt[:])
	authData.Write(make([]byte, 16)) // AAGUID
	var cidLen [2]byte
	binary.BigEndian.PutUint16(cidLen[:], uint16(len(credID)))
	authData.Write(cidLen[:])
	authData.Write(credID)
	authData.Write(coseKey)

	var attObj bytes.Buffer
	attObj.WriteByte(0xa1) // map(1)
	attObj.Write(cborText("authData"))
	attObj.Write(cborBytes(authData.Bytes()))

	clientData, _ := json.Marshal(map[string]string{
		"type":      "webauthn.create",
		"challenge": challenge,
		"origin":    appURL,
	})
	regJSON, _ := json.Marshal(map[string]any{
		"id":    base64.RawURLEncoding.EncodeToString(credID),
		"rawId": base64.RawURLEncoding.EncodeToString(credID),
		"type":  "public-key",
		"response": map[string]any{
			"clientDataJSON":    base64.RawURLEncoding.EncodeToString(clientData),
			"attestationObject": base64.RawURLEncoding.EncodeToString(attObj.Bytes()),
			"transports":        []string{"internal"},
		},
	})

	reg, err := verifyRegistrationWithChallenge(challenge, appURL, "", regJSON)
	if err != nil {
		t.Fatalf("verifyRegistrationWithChallenge: %v", err)
	}
	if reg.Algorithm != wantAlg {
		t.Fatalf("alg got %d, want %d", reg.Algorithm, wantAlg)
	}
	if reg.SignCount != 1 {
		t.Fatalf("signCount got %d, want 1", reg.SignCount)
	}

	// Wrong origin must fail.
	badOriginCD, _ := json.Marshal(map[string]string{
		"type":      "webauthn.create",
		"challenge": challenge,
		"origin":    "https://evil.example",
	})
	badOriginReg, _ := json.Marshal(map[string]any{
		"id":   base64.RawURLEncoding.EncodeToString(credID),
		"type": "public-key",
		"response": map[string]any{
			"clientDataJSON":    base64.RawURLEncoding.EncodeToString(badOriginCD),
			"attestationObject": base64.RawURLEncoding.EncodeToString(attObj.Bytes()),
		},
	})
	if _, err := verifyRegistrationWithChallenge(challenge, appURL, "", badOriginReg); err == nil {
		t.Fatal("expected origin mismatch error")
	}

	// Assertion with incremented counter succeeds.
	var assertAuth bytes.Buffer
	assertAuth.Write(rpHash[:])
	assertAuth.WriteByte(authDataFlagUP)
	binary.BigEndian.PutUint32(cnt[:], 2)
	assertAuth.Write(cnt[:])

	assertCD, _ := json.Marshal(map[string]string{
		"type":      "webauthn.get",
		"challenge": challenge,
		"origin":    appURL,
	})
	cdHash := sha256.Sum256(assertCD)
	signed := append(append([]byte(nil), assertAuth.Bytes()...), cdHash[:]...)
	sig := sign(signed)

	assertJSON, _ := json.Marshal(map[string]any{
		"id":   base64.RawURLEncoding.EncodeToString(credID),
		"type": "public-key",
		"response": map[string]any{
			"clientDataJSON":    base64.RawURLEncoding.EncodeToString(assertCD),
			"authenticatorData": base64.RawURLEncoding.EncodeToString(assertAuth.Bytes()),
			"signature":         base64.RawURLEncoding.EncodeToString(sig),
		},
	})

	res, err := verifyAssertionWithChallenge(challenge, appURL, "", reg.PublicKeyCOSE, reg.SignCount, assertJSON)
	if err != nil {
		t.Fatalf("verifyAssertionWithChallenge: %v", err)
	}
	if res.SignCount != 2 {
		t.Fatalf("assertion signCount got %d, want 2", res.SignCount)
	}

	// Replayed counter must fail.
	if _, err := verifyAssertionWithChallenge(challenge, appURL, "", reg.PublicKeyCOSE, 2, assertJSON); err == nil {
		t.Fatal("expected counter replay error")
	}
}

func encodeCOSEES256(pub *ecdsa.PublicKey) []byte {
	var buf bytes.Buffer
	buf.WriteByte(0xa5) // map(5)
	buf.Write(cborUint(1))
	buf.Write(cborUint(2)) // EC2
	buf.Write(cborUint(3))
	buf.Write(cborNegInt(-7)) // ES256
	buf.Write(cborNegInt(-1))
	buf.Write(cborUint(1)) // P-256
	buf.Write(cborNegInt(-2))
	buf.Write(cborBytes(pad32(pub.X)))
	buf.Write(cborNegInt(-3))
	buf.Write(cborBytes(pad32(pub.Y)))
	return buf.Bytes()
}

func encodeCOSERS256(pub *rsa.PublicKey) []byte {
	eBuf := big.NewInt(int64(pub.E)).Bytes()
	var buf bytes.Buffer
	buf.WriteByte(0xa4) // map(4)
	buf.Write(cborUint(1))
	buf.Write(cborUint(3)) // RSA
	buf.Write(cborUint(3))
	buf.Write(cborNegInt(-257)) // RS256
	buf.Write(cborNegInt(-1))
	buf.Write(cborBytes(pub.N.Bytes()))
	buf.Write(cborNegInt(-2))
	buf.Write(cborBytes(eBuf))
	return buf.Bytes()
}

func encodeCOSEEdDSA(pub ed25519.PublicKey) []byte {
	var buf bytes.Buffer
	buf.WriteByte(0xa4) // map(4)
	buf.Write(cborUint(1))
	buf.Write(cborUint(1)) // OKP
	buf.Write(cborUint(3))
	buf.Write(cborNegInt(-8)) // EdDSA
	buf.Write(cborNegInt(-1))
	buf.Write(cborUint(6)) // Ed25519
	buf.Write(cborNegInt(-2))
	buf.Write(cborBytes(pub))
	return buf.Bytes()
}

func pad32(n *big.Int) []byte {
	b := n.Bytes()
	if len(b) >= 32 {
		return b
	}
	out := make([]byte, 32)
	copy(out[32-len(b):], b)
	return out
}

func cborHead(major byte, n uint64) []byte {
	switch {
	case n < 24:
		return []byte{(major << 5) | byte(n)}
	case n <= 0xff:
		return []byte{(major << 5) | 24, byte(n)}
	case n <= 0xffff:
		var b [3]byte
		b[0] = (major << 5) | 25
		binary.BigEndian.PutUint16(b[1:], uint16(n))
		return b[:]
	default:
		var b [5]byte
		b[0] = (major << 5) | 26
		binary.BigEndian.PutUint32(b[1:], uint32(n))
		return b[:]
	}
}

func cborUint(n uint64) []byte  { return cborHead(0, n) }
func cborNegInt(n int64) []byte { return cborHead(1, uint64(-1-n)) }
func cborBytes(b []byte) []byte { return append(cborHead(2, uint64(len(b))), b...) }
func cborText(s string) []byte  { return append(cborHead(3, uint64(len(s))), s...) }
