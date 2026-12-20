package services_test

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/chaso-pa/sakunoie-lodging/backend/internal/entities"
	"github.com/chaso-pa/sakunoie-lodging/backend/internal/services"
	"github.com/chaso-pa/sakunoie-lodging/backend/internal/utils"
)

// fakeGateway plays image-post-gateway for the relay: it verifies the ticket
// and answers by mode.
type fakeGateway struct {
	mu       sync.Mutex
	mode     string // ok | invalid | too_large | forge | down | ticket_invalid | throttled
	requests []gatewayRequest
}

type gatewayRequest struct {
	ticket   gotTicket
	filename string
	origin   string
	bytes    int
}

func (f *fakeGateway) handler(t *testing.T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		var c gotTicket
		raw := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if err := utils.VerifyJWS(raw, map[string]ed25519.PublicKey{"sakunoie-test": ticketKey.Public().(ed25519.PublicKey)}, &c); err != nil {
			t.Errorf("gateway got an invalid ticket: %v", err)
		}
		file, hdr, err := r.FormFile("file")
		if err != nil {
			t.Errorf("gateway: no file part: %v", err)
			return
		}
		data, _ := io.ReadAll(file)
		f.requests = append(f.requests, gatewayRequest{ticket: c, filename: hdr.Filename, origin: r.Header.Get("Origin"), bytes: len(data)})
		fail := func(status int, code string) {
			w.WriteHeader(status)
			_ = json.NewEncoder(w).Encode(map[string]any{"code": code, "message": "x", "details": []any{}, "request_id": "gw-req"})
		}
		switch f.mode {
		case "invalid":
			fail(http.StatusUnprocessableEntity, "image_invalid")
		case "too_large":
			fail(http.StatusRequestEntityTooLarge, "payload_too_large")
		case "down":
			fail(http.StatusBadGateway, "storage_unavailable")
		case "ticket_invalid":
			fail(http.StatusUnauthorized, "ticket_invalid")
		case "throttled":
			fail(http.StatusTooManyRequests, "rate_limited")
		default:
			key := receiptKey
			if f.mode == "forge" {
				key = seedKey(99)
			}
			sum := sha256.Sum256(data)
			rec, _ := utils.SignJWS(key, "gw-test", map[string]any{
				"iss": "image-post-gateway", "aud": c.Iss, "jti": c.Jti, "path": c.Path,
				"byte_size": len(data), "sha256": hex.EncodeToString(sum[:]), "width": 800, "height": 600,
				"stored_at": time.Now().UTC().Format(time.RFC3339), "iat": time.Now().Unix(),
			})
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{"upload_id": c.Jti, "receipt": rec})
		}
	}
}

func relayEnv(t *testing.T) (*env, *fakeGateway) {
	t.Helper()
	e := setup(t)
	fg := &fakeGateway{mode: "ok"}
	srv := httptest.NewServer(fg.handler(t))
	t.Cleanup(srv.Close)
	gw := testGateway()
	gw.UploadURL = srv.URL + "/v1/uploads"
	gw.HTTP = srv.Client()
	e.manage.WithImageGateway(gw)
	return e, fg
}

var jpegBytes = append([]byte{0xFF, 0xD8, 0xFF, 0xE0}, make([]byte, 1024)...)

func TestIntegrationPassportImageRelay(t *testing.T) {
	e, fg := relayEnv(t)
	ctx := context.Background()
	token, foreign, domestic := foreignRegistration(t, e)

	sum, err := e.manage.UploadPassportImage(ctx, token, foreign.PublicID, jpegBytes)
	if err != nil {
		t.Fatal(err)
	}
	if sum.Guests[0].PassportImages != 1 {
		t.Fatalf("passport_images = %d", sum.Guests[0].PassportImages)
	}
	req := fg.requests[0]
	if req.filename != "photo" || req.origin != "" || req.bytes != len(jpegBytes) || req.ticket.Aud != "image-post-gateway" {
		t.Fatalf("gateway request %+v", req)
	}

	// Refused locally, before the gateway: not an image, too large, a domestic guest.
	_, err = e.manage.UploadPassportImage(ctx, token, foreign.PublicID, []byte("%PDF-1.7 ..."))
	expectErr(t, err, services.ErrImageType)
	_, err = e.manage.UploadPassportImage(ctx, token, foreign.PublicID, make([]byte, services.PassportImageMaxBytes+1))
	expectErr(t, err, services.ErrImageTooLarge)
	_, err = e.manage.UploadPassportImage(ctx, token, domestic.PublicID, jpegBytes)
	expectErr(t, err, services.ErrFieldNotEditable)
	if len(fg.requests) != 1 {
		t.Fatalf("gateway called %d times, want 1", len(fg.requests))
	}
}

func TestIntegrationPassportImageRelayFailures(t *testing.T) {
	e, fg := relayEnv(t)
	ctx := context.Background()
	token, foreign, _ := foreignRegistration(t, e)

	cases := []struct {
		mode string
		want error
	}{
		{"invalid", services.ErrImageInvalid},
		{"too_large", services.ErrImageTooLarge},
		{"down", services.ErrImageStorage},
		{"ticket_invalid", services.ErrImageStorage},
		{"throttled", services.ErrImageStorage},
		{"forge", services.ErrImageStorage},
	}
	for _, tc := range cases {
		fg.mode = tc.mode
		_, err := e.manage.UploadPassportImage(ctx, token, foreign.PublicID, jpegBytes)
		expectErr(t, err, tc.want)
		// The guest-facing error never carries gateway details.
		for _, f := range services.FieldsOf(err) {
			if strings.Contains(f.Message, "gateway") || strings.Contains(f.Message, "ticket") {
				t.Fatalf("%s: detail leaks the relay: %q", tc.mode, f.Message)
			}
		}
	}
	// Six failures, yet none counts as pending (tickets released or never used):
	// the next upload is accepted.
	fg.mode = "ok"
	sum, err := e.manage.UploadPassportImage(ctx, token, foreign.PublicID, jpegBytes)
	if err != nil {
		t.Fatalf("upload after failures: %v", err)
	}
	if sum.Guests[0].PassportImages != 1 {
		t.Fatalf("passport_images = %d", sum.Guests[0].PassportImages)
	}
	var pending int64
	if err := e.db.Model(&entities.PassportImageUpload{}).
		Where("completed_at IS NULL AND ticket_expires_at > ?", e.clock.Now()).Count(&pending).Error; err != nil {
		t.Fatal(err)
	}
	// The forged receipt's ticket stays pending until it expires (the gateway stored a file).
	if pending != 1 {
		t.Fatalf("pending tickets = %d, want 1 (the forged one)", pending)
	}
}

func TestIntegrationPassportImageRelayUnreachable(t *testing.T) {
	e := setup(t)
	gw := testGateway()
	gw.UploadURL = "http://127.0.0.1:1/v1/uploads" // nothing listens
	gw.HTTP = &http.Client{Timeout: 2 * time.Second}
	e.manage.WithImageGateway(gw)
	token, foreign, _ := foreignRegistration(t, e)
	_, err := e.manage.UploadPassportImage(context.Background(), token, foreign.PublicID, jpegBytes)
	expectErr(t, err, services.ErrImageStorage)
}
