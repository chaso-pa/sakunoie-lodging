package config

import (
	"crypto/ed25519"
	"encoding/base64"
	"strings"
	"testing"
)

func gatewayEnv() map[string]string {
	e := baseEnv()
	seed := make([]byte, ed25519.SeedSize)
	seed[0] = 7
	pub := ed25519.NewKeyFromSeed(seed).Public().(ed25519.PublicKey)
	e["IMAGE_GATEWAY_URL"] = "https://upload.sakunoie.example"
	e["IMAGE_GATEWAY_TICKET_SIGNING_KEY"] = base64.StdEncoding.EncodeToString(seed)
	e["IMAGE_GATEWAY_TICKET_KEY_ID"] = "sakunoie-2026-12"
	e["IMAGE_GATEWAY_RECEIPT_PUBLIC_KEYS"] = "gw-1:" + base64.StdEncoding.EncodeToString(pub) + ", gw-0:" + base64.StdEncoding.EncodeToString(pub)
	return e
}

func TestImageGatewayOffByDefault(t *testing.T) {
	c, err := load(baseEnv())
	if err != nil || c.ImageGateway != nil {
		t.Fatalf("got %+v, %v; want feature off", c.ImageGateway, err)
	}
}

func TestImageGatewayLoads(t *testing.T) {
	c, err := load(gatewayEnv())
	if err != nil {
		t.Fatal(err)
	}
	g := c.ImageGateway
	if g == nil || g.URL != "https://upload.sakunoie.example" || g.ClientID != "sakunoie" || g.Audience != "image-post-gateway" ||
		g.TicketKeyID != "sakunoie-2026-12" || len(g.TicketKey) != ed25519.PrivateKeySize || len(g.ReceiptKeys) != 2 {
		t.Fatalf("unexpected gateway config")
	}
}

func TestImageGatewayRefusals(t *testing.T) {
	cases := map[string]func(map[string]string){
		"partial":           func(e map[string]string) { delete(e, "IMAGE_GATEWAY_RECEIPT_PUBLIC_KEYS") },
		"url_with_path":     func(e map[string]string) { e["IMAGE_GATEWAY_URL"] = "https://upload.sakunoie.example/v1" },
		"url_not_origin":    func(e map[string]string) { e["IMAGE_GATEWAY_URL"] = "upload.sakunoie.example" },
		"bad_kid":           func(e map[string]string) { e["IMAGE_GATEWAY_TICKET_KEY_ID"] = "has space" },
		"bad_signing_key":   func(e map[string]string) { e["IMAGE_GATEWAY_TICKET_SIGNING_KEY"] = "c2hvcnQ=" },
		"receipt_no_kid":    func(e map[string]string) { e["IMAGE_GATEWAY_RECEIPT_PUBLIC_KEYS"] = "c2hvcnQ=" },
		"receipt_short_key": func(e map[string]string) { e["IMAGE_GATEWAY_RECEIPT_PUBLIC_KEYS"] = "gw-1:c2hvcnQ=" },
		"receipt_duplicates": func(e map[string]string) {
			e["IMAGE_GATEWAY_RECEIPT_PUBLIC_KEYS"] += ",gw-1:" + strings.Repeat("A", 43) + "="
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			e := gatewayEnv()
			mutate(e)
			if _, err := load(e); err == nil {
				t.Fatal("expected refusal")
			} else if strings.Contains(err.Error(), e["IMAGE_GATEWAY_TICKET_SIGNING_KEY"]) {
				t.Fatal("error echoes the signing key")
			}
		})
	}
}
