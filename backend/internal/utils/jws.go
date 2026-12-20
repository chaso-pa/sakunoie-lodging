package utils

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
)

// Compact JWS with alg=EdDSA (Ed25519) only, the format image-post-gateway
// uses for upload tickets (signed here) and receipts (verified here).
// No other algorithm exists in this code, so there is nothing to confuse.

const jwsAlg = "EdDSA"

// jwsMaxBytes bounds what ParseJWS accepts before decoding anything.
const jwsMaxBytes = 8 << 10

var (
	ErrJWSMalformed = errors.New("jws: malformed token")
	ErrJWSSignature = errors.New("jws: signature invalid")
)

var jwsB64 = base64.RawURLEncoding

type jwsHeader struct {
	Alg  string   `json:"alg"`
	Kid  string   `json:"kid,omitempty"`
	Typ  string   `json:"typ,omitempty"`
	Crit []string `json:"crit,omitempty"`
}

// SignJWS returns header.payload.signature for the JSON encoding of claims.
func SignJWS(key ed25519.PrivateKey, kid string, claims any) (string, error) {
	h, err := json.Marshal(jwsHeader{Alg: jwsAlg, Kid: kid, Typ: "JWT"})
	if err != nil {
		return "", err
	}
	p, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	input := jwsB64.EncodeToString(h) + "." + jwsB64.EncodeToString(p)
	return input + "." + jwsB64.EncodeToString(ed25519.Sign(key, []byte(input))), nil
}

// VerifyJWS checks token against the key named by its kid header and decodes
// the payload into claims (one JSON object, nothing after it). Every failure
// is ErrJWSMalformed or ErrJWSSignature; the reason is not echoed further.
func VerifyJWS(token string, keys map[string]ed25519.PublicKey, claims any) error {
	if token == "" || len(token) > jwsMaxBytes {
		return ErrJWSMalformed
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return ErrJWSMalformed
	}
	hb, err := jwsB64.DecodeString(parts[0])
	if err != nil {
		return ErrJWSMalformed
	}
	var h jwsHeader
	if strictJSON(hb, &h) != nil || h.Alg != jwsAlg || len(h.Crit) > 0 || h.Kid == "" {
		return ErrJWSMalformed
	}
	key, ok := keys[h.Kid]
	if !ok || len(key) != ed25519.PublicKeySize {
		return ErrJWSSignature
	}
	sig, err := jwsB64.DecodeString(parts[2])
	if err != nil || len(sig) != ed25519.SignatureSize {
		return ErrJWSMalformed
	}
	if !ed25519.Verify(key, []byte(parts[0]+"."+parts[1]), sig) {
		return ErrJWSSignature
	}
	payload, err := jwsB64.DecodeString(parts[1])
	if err != nil || strictJSON(payload, claims) != nil {
		return ErrJWSMalformed
	}
	return nil
}

func strictJSON(b []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(b))
	if err := dec.Decode(v); err != nil {
		return err
	}
	if dec.More() {
		return ErrJWSMalformed
	}
	return nil
}

// ParseEd25519PrivateKey accepts base64 (standard or URL, padded or not) of
// a 32-byte seed or a 64-byte private key (the gateway's keygen prints the
// seed).
func ParseEd25519PrivateKey(s string) (ed25519.PrivateKey, error) {
	b, err := decodeAnyBase64(s)
	if err != nil {
		return nil, errors.New("not valid base64")
	}
	switch len(b) {
	case ed25519.SeedSize:
		return ed25519.NewKeyFromSeed(b), nil
	case ed25519.PrivateKeySize:
		k := ed25519.NewKeyFromSeed(b[:ed25519.SeedSize])
		if !k.Public().(ed25519.PublicKey).Equal(ed25519.PublicKey(b[ed25519.SeedSize:])) {
			return nil, errors.New("private key halves do not match")
		}
		return k, nil
	}
	return nil, errors.New("must be a 32-byte seed or a 64-byte private key")
}

// ParseEd25519PublicKey accepts base64 of a 32-byte public key.
func ParseEd25519PublicKey(s string) (ed25519.PublicKey, error) {
	b, err := decodeAnyBase64(s)
	if err != nil {
		return nil, errors.New("not valid base64")
	}
	if len(b) != ed25519.PublicKeySize {
		return nil, errors.New("must be 32 bytes")
	}
	return ed25519.PublicKey(b), nil
}

func decodeAnyBase64(s string) ([]byte, error) {
	s = strings.TrimSpace(s)
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		if b, err := enc.DecodeString(s); err == nil {
			return b, nil
		}
	}
	return nil, errors.New("invalid base64")
}
