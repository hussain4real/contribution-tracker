package authflow

import (
	"crypto"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/big"
	"net"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/web"

	"app/models"
)

const (
	sessionPasskeyRegistrationChallenge = "passkeys.registration.challenge"
	sessionPasskeyLoginChallenge        = "passkeys.login.challenge"

	passkeyTimeoutMillis = 60000

	coseAlgES256 int64 = -7
	coseAlgEdDSA int64 = -8
	coseAlgRS256 int64 = -257

	authDataFlagUP byte = 1 << 0
	authDataFlagBE byte = 1 << 3
	authDataFlagBS byte = 1 << 4
	authDataFlagAT byte = 1 << 6

	maxCBORDepth = 16
)

var (
	ErrPasskeyChallengeMissing = errors.New("passkey challenge is missing or expired")
	ErrPasskeyChallengeInvalid = errors.New("passkey challenge did not match")
	ErrPasskeyOriginInvalid    = errors.New("passkey origin is not allowed")
	ErrPasskeyTypeInvalid      = errors.New("passkey client data type is invalid")
	ErrPasskeyRPIDInvalid      = errors.New("passkey relying party ID mismatch")
	ErrPasskeyUserNotPresent   = errors.New("passkey user presence flag is not set")
	ErrPasskeyCredentialData   = errors.New("passkey attested credential data is missing or malformed")
	ErrPasskeyCOSEKeyInvalid   = errors.New("passkey public key format is unsupported or invalid")
	ErrPasskeySignatureInvalid = errors.New("passkey signature verification failed")
	ErrPasskeyCounterInvalid   = errors.New("passkey signature counter did not advance")
	ErrCBORInvalid             = errors.New("invalid CBOR payload")
)

type VerifiedRegistration struct {
	CredentialID   string
	PublicKeyCOSE  []byte
	Algorithm      int64
	SignCount      uint32
	Transports     []string
	AAGUID         string
	BackupEligible bool
	BackupState    bool
	Authenticator  string
}

type VerifiedAssertion struct {
	SignCount      uint32
	BackupEligible bool
	BackupState    bool
}

type clientDataJSON struct {
	Type      string `json:"type"`
	Challenge string `json:"challenge"`
	Origin    string `json:"origin"`
}

type registrationPayload struct {
	ID       string `json:"id"`
	RawID    string `json:"rawId"`
	Type     string `json:"type"`
	Response struct {
		ClientDataJSON    string   `json:"clientDataJSON"`
		AttestationObject string   `json:"attestationObject"`
		Transports        []string `json:"transports"`
	} `json:"response"`
}

type assertionPayload struct {
	ID       string `json:"id"`
	RawID    string `json:"rawId"`
	Type     string `json:"type"`
	Response struct {
		ClientDataJSON    string `json:"clientDataJSON"`
		AuthenticatorData string `json:"authenticatorData"`
		Signature         string `json:"signature"`
		UserHandle        string `json:"userHandle"`
	} `json:"response"`
}

// PasskeyRelyingPartyID extracts the relying party host from APP_URL.
func PasskeyRelyingPartyID(appURL string) string {
	u, err := url.Parse(strings.TrimSpace(appURL))
	if err != nil || u.Hostname() == "" {
		return "localhost"
	}

	return strings.ToLower(u.Hostname())
}

// PasskeyAllowedOrigins returns the deduplicated list of origins permitted to complete WebAuthn ceremonies.
func PasskeyAllowedOrigins(appURL, configuredOrigins string) []string {
	origins := make([]string, 0, 4)

	if appOrigin := originFromURL(appURL); appOrigin != "" {
		origins = append(origins, appOrigin)
	}
	if localHTTPS := localHTTPSOrigin(appURL); localHTTPS != "" {
		origins = append(origins, localHTTPS)
	}
	for _, part := range strings.Split(configuredOrigins, ",") {
		if norm := originFromURL(part); norm != "" {
			origins = append(origins, norm)
		}
	}

	result := make([]string, 0, len(origins))
	for _, origin := range origins {
		if !slices.Contains(result, origin) {
			result = append(result, origin)
		}
	}

	return result
}

func originFromURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}

	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}

	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return ""
	}

	host := strings.ToLower(strings.Trim(u.Hostname(), "[]"))
	if host == "" {
		return ""
	}

	formatted := formatOriginHost(host)
	if port := u.Port(); port != "" {
		return scheme + "://" + formatted + ":" + port
	}

	return scheme + "://" + formatted
}

func localHTTPSOrigin(appURL string) string {
	u, err := url.Parse(strings.TrimSpace(appURL))
	if err != nil {
		return ""
	}
	if strings.ToLower(u.Scheme) != "http" {
		return ""
	}

	host := strings.ToLower(strings.Trim(u.Hostname(), "[]"))
	if !isLocalDevelopmentHost(host) {
		return ""
	}

	formatted := formatOriginHost(host)
	if port := u.Port(); port != "" {
		return "https://" + formatted + ":" + port
	}

	return "https://" + formatted
}

func isLocalDevelopmentHost(host string) bool {
	return host == "localhost" ||
		host == "::1" ||
		host == "127.0.0.1" ||
		strings.HasPrefix(host, "127.") ||
		strings.HasSuffix(host, ".localhost") ||
		strings.HasSuffix(host, ".test")
}

func formatOriginHost(host string) string {
	if ip := net.ParseIP(host); ip != nil && ip.To4() == nil {
		return "[" + host + "]"
	}

	return host
}

// PasskeyUserHandle derives a stable opaque WebAuthn user.id for user.
func PasskeyUserHandle(ctxKey string, userID int64) string {
	mac := hmac.New(sha256.New, []byte("familyfund-passkey-user-handle:"+ctxKey))
	mac.Write([]byte(strconv.FormatInt(userID, 10)))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func BuildRegistrationOptions(r *web.Request, user *models.User, existingCredentialIDs []string) (map[string]any, error) {
	cfg := config.From(r)
	challenge, err := randomChallenge()
	if err != nil {
		return nil, err
	}

	r.Session().Put(sessionPasskeyRegistrationChallenge, challenge)

	exclude := make([]map[string]any, 0, len(existingCredentialIDs))
	for _, id := range existingCredentialIDs {
		if id == "" {
			continue
		}
		exclude = append(exclude, map[string]any{
			"type": "public-key",
			"id":   id,
		})
	}

	return map[string]any{
		"challenge": challenge,
		"rp": map[string]any{
			"name": cfg.App.Name,
			"id":   PasskeyRelyingPartyID(cfg.App.URL),
		},
		"user": map[string]any{
			"id":          PasskeyUserHandle(cfg.App.Key, user.ID),
			"name":        user.Email,
			"displayName": user.Name,
		},
		"pubKeyCredParams": []map[string]any{
			{"type": "public-key", "alg": coseAlgES256},
			{"type": "public-key", "alg": coseAlgEdDSA},
			{"type": "public-key", "alg": coseAlgRS256},
		},
		"excludeCredentials": exclude,
		"authenticatorSelection": map[string]any{
			"residentKey":      "preferred",
			"userVerification": "preferred",
		},
		"attestation": "none",
		"timeout":     passkeyTimeoutMillis,
	}, nil
}

func VerifyRegistration(r *web.Request, appURL, configuredOrigins string, credentialJSON []byte) (*VerifiedRegistration, error) {
	expectedChallenge, ok := r.Session().Pull[string](sessionPasskeyRegistrationChallenge)
	if !ok || expectedChallenge == "" {
		return nil, ErrPasskeyChallengeMissing
	}

	return verifyRegistrationWithChallenge(expectedChallenge, appURL, configuredOrigins, credentialJSON)
}

func verifyRegistrationWithChallenge(expectedChallenge, appURL, configuredOrigins string, credentialJSON []byte) (*VerifiedRegistration, error) {
	var payload registrationPayload
	if err := json.Unmarshal(credentialJSON, &payload); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrPasskeyCredentialData, err)
	}

	clientDataBytes, err := decodeBase64URL(payload.Response.ClientDataJSON)
	if err != nil {
		return nil, fmt.Errorf("%w: bad clientDataJSON encoding", ErrPasskeyCredentialData)
	}
	if err := verifyClientData(clientDataBytes, "webauthn.create", expectedChallenge, appURL, configuredOrigins); err != nil {
		return nil, err
	}

	attestationBytes, err := decodeBase64URL(payload.Response.AttestationObject)
	if err != nil {
		return nil, fmt.Errorf("%w: bad attestationObject encoding", ErrPasskeyCredentialData)
	}

	val, rest, err := decodeCBOR(attestationBytes, 0)
	if err != nil || len(rest) != 0 {
		return nil, fmt.Errorf("%w: bad attestationObject CBOR", ErrPasskeyCredentialData)
	}
	attMap, ok := val.(map[any]any)
	if !ok {
		return nil, fmt.Errorf("%w: attestationObject must be a CBOR map", ErrPasskeyCredentialData)
	}
	authData, ok := mapLookup(attMap, "authData").([]byte)
	if !ok {
		return nil, fmt.Errorf("%w: missing authData", ErrPasskeyCredentialData)
	}

	parsed, err := parseAuthenticatorData(authData, true)
	if err != nil {
		return nil, err
	}

	rpHash := sha256.Sum256([]byte(PasskeyRelyingPartyID(appURL)))
	if subtle.ConstantTimeCompare(parsed.rpIDHash, rpHash[:]) != 1 {
		return nil, ErrPasskeyRPIDInvalid
	}
	if parsed.flags&authDataFlagUP == 0 {
		return nil, ErrPasskeyUserNotPresent
	}

	_, alg, err := parseCOSEPublicKey(parsed.coseKey)
	if err != nil {
		return nil, err
	}

	credID := base64.RawURLEncoding.EncodeToString(parsed.credentialID)

	return &VerifiedRegistration{
		CredentialID:   credID,
		PublicKeyCOSE:  parsed.coseKey,
		Algorithm:      alg,
		SignCount:      parsed.signCount,
		Transports:     payload.Response.Transports,
		AAGUID:         hex.EncodeToString(parsed.aaguid),
		BackupEligible: parsed.flags&authDataFlagBE != 0,
		BackupState:    parsed.flags&authDataFlagBS != 0,
		Authenticator:  authenticatorLabel(parsed.aaguid),
	}, nil
}

func BuildLoginOptions(r *web.Request, allowCredentialIDs []string) (map[string]any, error) {
	cfg := config.From(r)
	challenge, err := randomChallenge()
	if err != nil {
		return nil, err
	}

	r.Session().Put(sessionPasskeyLoginChallenge, challenge)

	allow := make([]map[string]any, 0, len(allowCredentialIDs))
	for _, id := range allowCredentialIDs {
		if id == "" {
			continue
		}
		allow = append(allow, map[string]any{
			"type": "public-key",
			"id":   id,
		})
	}

	opts := map[string]any{
		"challenge":        challenge,
		"rpId":             PasskeyRelyingPartyID(cfg.App.URL),
		"userVerification": "preferred",
		"timeout":          passkeyTimeoutMillis,
	}
	if len(allow) > 0 {
		opts["allowCredentials"] = allow
	}

	return opts, nil
}

func VerifyAssertion(
	r *web.Request,
	appURL, configuredOrigins string,
	storedCOSEKey []byte,
	storedSignCount uint32,
	assertionJSON []byte,
) (*VerifiedAssertion, error) {
	expectedChallenge, ok := r.Session().Pull[string](sessionPasskeyLoginChallenge)
	if !ok || expectedChallenge == "" {
		return nil, ErrPasskeyChallengeMissing
	}

	return verifyAssertionWithChallenge(expectedChallenge, appURL, configuredOrigins, storedCOSEKey, storedSignCount, assertionJSON)
}

func verifyAssertionWithChallenge(
	expectedChallenge, appURL, configuredOrigins string,
	storedCOSEKey []byte,
	storedSignCount uint32,
	assertionJSON []byte,
) (*VerifiedAssertion, error) {
	var payload assertionPayload
	if err := json.Unmarshal(assertionJSON, &payload); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrPasskeyCredentialData, err)
	}

	clientDataBytes, err := decodeBase64URL(payload.Response.ClientDataJSON)
	if err != nil {
		return nil, fmt.Errorf("%w: bad clientDataJSON encoding", ErrPasskeyCredentialData)
	}
	if err := verifyClientData(clientDataBytes, "webauthn.get", expectedChallenge, appURL, configuredOrigins); err != nil {
		return nil, err
	}

	authData, err := decodeBase64URL(payload.Response.AuthenticatorData)
	if err != nil {
		return nil, fmt.Errorf("%w: bad authenticatorData encoding", ErrPasskeyCredentialData)
	}

	signature, err := decodeBase64URL(payload.Response.Signature)
	if err != nil {
		return nil, fmt.Errorf("%w: bad signature encoding", ErrPasskeyCredentialData)
	}

	parsed, err := parseAuthenticatorData(authData, false)
	if err != nil {
		return nil, err
	}

	rpHash := sha256.Sum256([]byte(PasskeyRelyingPartyID(appURL)))
	if subtle.ConstantTimeCompare(parsed.rpIDHash, rpHash[:]) != 1 {
		return nil, ErrPasskeyRPIDInvalid
	}
	if parsed.flags&authDataFlagUP == 0 {
		return nil, ErrPasskeyUserNotPresent
	}

	pub, alg, err := parseCOSEPublicKey(storedCOSEKey)
	if err != nil {
		return nil, err
	}

	clientHash := sha256.Sum256(clientDataBytes)
	signed := make([]byte, 0, len(authData)+len(clientHash))
	signed = append(signed, authData...)
	signed = append(signed, clientHash[:]...)

	if !verifySignature(pub, alg, signed, signature) {
		return nil, ErrPasskeySignatureInvalid
	}

	if (storedSignCount > 0 || parsed.signCount > 0) && parsed.signCount <= storedSignCount {
		return nil, ErrPasskeyCounterInvalid
	}

	return &VerifiedAssertion{
		SignCount:      parsed.signCount,
		BackupEligible: parsed.flags&authDataFlagBE != 0,
		BackupState:    parsed.flags&authDataFlagBS != 0,
	}, nil
}

func EncodeCredentialRecord(reg *VerifiedRegistration, userHandle string) map[string]any {
	return map[string]any{
		"credentialId":   reg.CredentialID,
		"publicKeyCose":  base64.RawURLEncoding.EncodeToString(reg.PublicKeyCOSE),
		"algorithm":      reg.Algorithm,
		"signCount":      reg.SignCount,
		"transports":     reg.Transports,
		"aaguid":         reg.AAGUID,
		"backupEligible": reg.BackupEligible,
		"backupState":    reg.BackupState,
		"authenticator":  reg.Authenticator,
		"userHandle":     userHandle,
	}
}

func DecodeStoredCredential(cred map[string]any) ([]byte, uint32, error) {
	if cred == nil {
		return nil, 0, ErrPasskeyCOSEKeyInvalid
	}

	rawKey, ok := cred["publicKeyCose"].(string)
	if !ok || rawKey == "" {
		return nil, 0, ErrPasskeyCOSEKeyInvalid
	}
	coseKey, err := decodeBase64URL(rawKey)
	if err != nil {
		return nil, 0, ErrPasskeyCOSEKeyInvalid
	}

	var signCount uint32
	switch v := cred["signCount"].(type) {
	case float64:
		if v >= 0 && v <= math.MaxUint32 {
			signCount = uint32(v)
		}
	case int64:
		if v >= 0 && v <= math.MaxUint32 {
			signCount = uint32(v)
		}
	case int:
		if v >= 0 && int64(v) <= math.MaxUint32 {
			signCount = uint32(v)
		}
	case json.Number:
		if n, err := v.Int64(); err == nil && n >= 0 && n <= math.MaxUint32 {
			signCount = uint32(n)
		}
	}

	return coseKey, signCount, nil
}

func verifyClientData(raw []byte, wantType, wantChallenge, appURL, configuredOrigins string) error {
	var cd clientDataJSON
	if err := json.Unmarshal(raw, &cd); err != nil {
		return fmt.Errorf("%w: invalid clientDataJSON", ErrPasskeyCredentialData)
	}
	if cd.Type != wantType {
		return ErrPasskeyTypeInvalid
	}
	if subtle.ConstantTimeCompare([]byte(cd.Challenge), []byte(wantChallenge)) != 1 {
		return ErrPasskeyChallengeInvalid
	}

	gotOrigin := originFromURL(cd.Origin)
	allowed := PasskeyAllowedOrigins(appURL, configuredOrigins)
	if gotOrigin == "" || !slices.Contains(allowed, gotOrigin) {
		return ErrPasskeyOriginInvalid
	}

	return nil
}

type parsedAuthData struct {
	rpIDHash     []byte
	flags        byte
	signCount    uint32
	aaguid       []byte
	credentialID []byte
	coseKey      []byte
}

func parseAuthenticatorData(data []byte, expectAttested bool) (*parsedAuthData, error) {
	if len(data) < 37 {
		return nil, ErrPasskeyCredentialData
	}

	out := &parsedAuthData{
		rpIDHash:  data[:32],
		flags:     data[32],
		signCount: binary.BigEndian.Uint32(data[33:37]),
	}

	if !expectAttested {
		return out, nil
	}

	if out.flags&authDataFlagAT == 0 {
		return nil, ErrPasskeyCredentialData
	}
	if len(data) < 55 {
		return nil, ErrPasskeyCredentialData
	}

	out.aaguid = data[37:53]
	credIDLen := int(binary.BigEndian.Uint16(data[53:55]))
	offset := 55 + credIDLen
	if credIDLen == 0 || len(data) <= offset {
		return nil, ErrPasskeyCredentialData
	}

	out.credentialID = data[55:offset]
	coseSlice := data[offset:]
	_, rest, err := decodeCBOR(coseSlice, 0)
	if err != nil {
		return nil, ErrPasskeyCOSEKeyInvalid
	}
	keyLen := len(coseSlice) - len(rest)
	if keyLen <= 0 {
		return nil, ErrPasskeyCOSEKeyInvalid
	}
	out.coseKey = append([]byte(nil), coseSlice[:keyLen]...)

	return out, nil
}

func parseCOSEPublicKey(coseBytes []byte) (crypto.PublicKey, int64, error) {
	val, rest, err := decodeCBOR(coseBytes, 0)
	if err != nil || len(rest) != 0 {
		return nil, 0, ErrPasskeyCOSEKeyInvalid
	}

	m, ok := val.(map[any]any)
	if !ok {
		return nil, 0, ErrPasskeyCOSEKeyInvalid
	}

	kty, ok := asInt64(mapLookup(m, int64(1)))
	if !ok {
		return nil, 0, ErrPasskeyCOSEKeyInvalid
	}
	alg, ok := asInt64(mapLookup(m, int64(3)))
	if !ok {
		return nil, 0, ErrPasskeyCOSEKeyInvalid
	}

	switch {
	case kty == 2 && alg == coseAlgES256:
		crv, ok := asInt64(mapLookup(m, int64(-1)))
		if !ok || crv != 1 {
			return nil, 0, ErrPasskeyCOSEKeyInvalid
		}
		xBytes, okX := mapLookup(m, int64(-2)).([]byte)
		yBytes, okY := mapLookup(m, int64(-3)).([]byte)
		if !okX || !okY || len(xBytes) != 32 || len(yBytes) != 32 {
			return nil, 0, ErrPasskeyCOSEKeyInvalid
		}
		uncompressed := make([]byte, 65)
		uncompressed[0] = 0x04
		copy(uncompressed[1:33], xBytes)
		copy(uncompressed[33:65], yBytes)
		if _, err := ecdh.P256().NewPublicKey(uncompressed); err != nil {
			return nil, 0, ErrPasskeyCOSEKeyInvalid
		}
		pub := &ecdsa.PublicKey{
			Curve: elliptic.P256(),
			X:     new(big.Int).SetBytes(xBytes),
			Y:     new(big.Int).SetBytes(yBytes),
		}
		return pub, alg, nil

	case kty == 3 && alg == coseAlgRS256:
		nBytes, okN := mapLookup(m, int64(-1)).([]byte)
		eBytes, okE := mapLookup(m, int64(-2)).([]byte)
		if !okN || !okE || len(nBytes) == 0 || len(eBytes) == 0 || len(eBytes) > 8 {
			return nil, 0, ErrPasskeyCOSEKeyInvalid
		}
		eBig := new(big.Int).SetBytes(eBytes)
		if !eBig.IsInt64() {
			return nil, 0, ErrPasskeyCOSEKeyInvalid
		}
		e := int(eBig.Int64())
		if e < 3 || e%2 == 0 {
			return nil, 0, ErrPasskeyCOSEKeyInvalid
		}
		return &rsa.PublicKey{
			N: new(big.Int).SetBytes(nBytes),
			E: e,
		}, alg, nil

	case kty == 1 && alg == coseAlgEdDSA:
		crv, ok := asInt64(mapLookup(m, int64(-1)))
		if !ok || crv != 6 {
			return nil, 0, ErrPasskeyCOSEKeyInvalid
		}
		xBytes, okX := mapLookup(m, int64(-2)).([]byte)
		if !okX || len(xBytes) != ed25519.PublicKeySize {
			return nil, 0, ErrPasskeyCOSEKeyInvalid
		}
		return ed25519.PublicKey(append([]byte(nil), xBytes...)), alg, nil

	default:
		return nil, 0, ErrPasskeyCOSEKeyInvalid
	}
}

func verifySignature(pub crypto.PublicKey, alg int64, signedData, signature []byte) bool {
	switch alg {
	case coseAlgES256:
		key, ok := pub.(*ecdsa.PublicKey)
		if !ok {
			return false
		}
		digest := sha256.Sum256(signedData)
		return ecdsa.VerifyASN1(key, digest[:], signature)
	case coseAlgRS256:
		key, ok := pub.(*rsa.PublicKey)
		if !ok {
			return false
		}
		digest := sha256.Sum256(signedData)
		return rsa.VerifyPKCS1v15(key, crypto.SHA256, digest[:], signature) == nil
	case coseAlgEdDSA:
		key, ok := pub.(ed25519.PublicKey)
		if !ok {
			return false
		}
		return ed25519.Verify(key, signedData, signature)
	default:
		return false
	}
}

func randomChallenge() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}

	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func decodeBase64URL(s string) ([]byte, error) {
	s = strings.TrimRight(strings.TrimSpace(s), "=")
	return base64.RawURLEncoding.DecodeString(s)
}

func authenticatorLabel(aaguid []byte) string {
	allZero := true
	for _, b := range aaguid {
		if b != 0 {
			allZero = false
			break
		}
	}
	if allZero {
		return "Passkey"
	}

	return hex.EncodeToString(aaguid)
}

func mapLookup(m map[any]any, key any) any {
	for k, v := range m {
		if k == key {
			return v
		}
		if ki, ok := asInt64(k); ok {
			if ti, ok2 := asInt64(key); ok2 && ki == ti {
				return v
			}
		}
	}

	return nil
}

func asInt64(v any) (int64, bool) {
	switch n := v.(type) {
	case int64:
		return n, true
	case uint64:
		if n > math.MaxInt64 {
			return 0, false
		}
		return int64(n), true
	case int:
		return int64(n), true
	default:
		return 0, false
	}
}

// decodeCBOR decodes a single CBOR data item and returns (value, remaining, err).
func decodeCBOR(data []byte, depth int) (any, []byte, error) {
	if depth > maxCBORDepth || len(data) == 0 {
		return nil, nil, ErrCBORInvalid
	}

	initial := data[0]
	major := initial >> 5
	additional := initial & 0x1f

	arg, rest, err := readCBORArg(additional, data[1:])
	if err != nil {
		return nil, nil, err
	}

	switch major {
	case 0: // unsigned integer
		return arg, rest, nil

	case 1: // negative integer: -1 - arg
		if arg > uint64(math.MaxInt64) {
			return nil, nil, ErrCBORInvalid
		}
		return -1 - int64(arg), rest, nil

	case 2: // byte string
		if arg > uint64(len(rest)) {
			return nil, nil, ErrCBORInvalid
		}
		out := append([]byte(nil), rest[:arg]...)
		return out, rest[arg:], nil

	case 3: // text string
		if arg > uint64(len(rest)) {
			return nil, nil, ErrCBORInvalid
		}
		out := string(rest[:arg])
		return out, rest[arg:], nil

	case 4: // array
		if arg > uint64(len(rest)) {
			return nil, nil, ErrCBORInvalid
		}
		items := make([]any, 0, arg)
		cur := rest
		for range arg {
			item, next, err := decodeCBOR(cur, depth+1)
			if err != nil {
				return nil, nil, err
			}
			items = append(items, item)
			cur = next
		}
		return items, cur, nil

	case 5: // map
		if arg > uint64(len(rest)) {
			return nil, nil, ErrCBORInvalid
		}
		m := make(map[any]any, arg)
		cur := rest
		for range arg {
			k, next, err := decodeCBOR(cur, depth+1)
			if err != nil {
				return nil, nil, err
			}
			v, next2, err := decodeCBOR(next, depth+1)
			if err != nil {
				return nil, nil, err
			}
			switch k.(type) {
			case uint64, int64, string, bool:
				m[k] = v
			default:
				return nil, nil, ErrCBORInvalid
			}
			cur = next2
		}
		return m, cur, nil

	case 7: // simple values
		switch additional {
		case 20:
			return false, rest, nil
		case 21:
			return true, rest, nil
		case 22, 23:
			return nil, rest, nil
		default:
			return nil, nil, ErrCBORInvalid
		}

	default:
		return nil, nil, ErrCBORInvalid
	}
}

func readCBORArg(additional byte, data []byte) (uint64, []byte, error) {
	switch {
	case additional < 24:
		return uint64(additional), data, nil
	case additional == 24:
		if len(data) < 1 {
			return 0, nil, ErrCBORInvalid
		}
		return uint64(data[0]), data[1:], nil
	case additional == 25:
		if len(data) < 2 {
			return 0, nil, ErrCBORInvalid
		}
		return uint64(binary.BigEndian.Uint16(data[:2])), data[2:], nil
	case additional == 26:
		if len(data) < 4 {
			return 0, nil, ErrCBORInvalid
		}
		return uint64(binary.BigEndian.Uint32(data[:4])), data[4:], nil
	case additional == 27:
		if len(data) < 8 {
			return 0, nil, ErrCBORInvalid
		}
		return binary.BigEndian.Uint64(data[:8]), data[8:], nil
	default:
		return 0, nil, ErrCBORInvalid
	}
}
