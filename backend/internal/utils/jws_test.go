package utils

import (
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
)

func edKey(b byte) ed25519.PrivateKey {
	seed := make([]byte, ed25519.SeedSize)
	seed[0] = b
	return ed25519.NewKeyFromSeed(seed)
}

type demoClaims struct {
	Sub string `json:"sub"`
}

func TestJWSRoundTrip(t *testing.T) {
	k := edKey(1)
	tok, err := SignJWS(k, "k1", demoClaims{Sub: "x"})
	if err != nil {
		t.Fatal(err)
	}
	var c demoClaims
	if err := VerifyJWS(tok, map[string]ed25519.PublicKey{"k1": k.Public().(ed25519.PublicKey)}, &c); err != nil || c.Sub != "x" {
		t.Fatalf("verify: %v %+v", err, c)
	}
}

func TestJWSRejects(t *testing.T) {
	k := edKey(1)
	pub := k.Public().(ed25519.PublicKey)
	good, _ := SignJWS(k, "k1", demoClaims{Sub: "x"})
	parts := strings.Split(good, ".")
	enc := base64.RawURLEncoding.EncodeToString
	cases := map[string]struct {
		token string
		keys  map[string]ed25519.PublicKey
		want  error
	}{
		"wrong key":     {good, map[string]ed25519.PublicKey{"k1": edKey(2).Public().(ed25519.PublicKey)}, ErrJWSSignature},
		"unknown kid":   {good, map[string]ed25519.PublicKey{"other": pub}, ErrJWSSignature},
		"alg none":      {enc([]byte(`{"alg":"none","kid":"k1"}`)) + "." + parts[1] + ".", map[string]ed25519.PublicKey{"k1": pub}, ErrJWSMalformed},
		"alg HS256":     {enc([]byte(`{"alg":"HS256","kid":"k1"}`)) + "." + parts[1] + "." + parts[2], map[string]ed25519.PublicKey{"k1": pub}, ErrJWSMalformed},
		"no kid":        {enc([]byte(`{"alg":"EdDSA"}`)) + "." + parts[1] + "." + parts[2], map[string]ed25519.PublicKey{"": pub}, ErrJWSMalformed},
		"crit header":   {enc([]byte(`{"alg":"EdDSA","kid":"k1","crit":["x"]}`)) + "." + parts[1] + "." + parts[2], map[string]ed25519.PublicKey{"k1": pub}, ErrJWSMalformed},
		"payload swap":  {parts[0] + "." + enc([]byte(`{"sub":"y"}`)) + "." + parts[2], map[string]ed25519.PublicKey{"k1": pub}, ErrJWSSignature},
		"two parts":     {parts[0] + "." + parts[1], map[string]ed25519.PublicKey{"k1": pub}, ErrJWSMalformed},
		"empty":         {"", map[string]ed25519.PublicKey{"k1": pub}, ErrJWSMalformed},
		"oversized":     {strings.Repeat("a", 9000), map[string]ed25519.PublicKey{"k1": pub}, ErrJWSMalformed},
		"bad signature": {parts[0] + "." + parts[1] + ".AAAA", map[string]ed25519.PublicKey{"k1": pub}, ErrJWSMalformed},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			var c demoClaims
			if err := VerifyJWS(tc.token, tc.keys, &c); !errors.Is(err, tc.want) {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
		})
	}
}

func TestParseEd25519Keys(t *testing.T) {
	k := edKey(3)
	if got, err := ParseEd25519PrivateKey(base64.StdEncoding.EncodeToString(k.Seed())); err != nil || !got.Equal(k) {
		t.Fatalf("seed: %v", err)
	}
	if got, err := ParseEd25519PrivateKey(base64.RawURLEncoding.EncodeToString(k)); err != nil || !got.Equal(k) {
		t.Fatalf("full key: %v", err)
	}
	bad := append([]byte{}, k...)
	bad[40] ^= 1
	if _, err := ParseEd25519PrivateKey(base64.StdEncoding.EncodeToString(bad)); err == nil {
		t.Fatal("mismatched halves accepted")
	}
	if _, err := ParseEd25519PrivateKey("bm90IGEga2V5"); err == nil {
		t.Fatal("short key accepted")
	}
	pub := k.Public().(ed25519.PublicKey)
	if got, err := ParseEd25519PublicKey(base64.StdEncoding.EncodeToString(pub)); err != nil || !got.Equal(pub) {
		t.Fatalf("public: %v", err)
	}
	if _, err := ParseEd25519PublicKey(base64.StdEncoding.EncodeToString(k.Seed()[:16])); err == nil {
		t.Fatal("short public key accepted")
	}
}
