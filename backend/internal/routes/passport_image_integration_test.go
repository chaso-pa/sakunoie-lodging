package routes_test

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/chaso-pa/sakunoie-lodging/backend/internal/models"
	"github.com/chaso-pa/sakunoie-lodging/backend/internal/services"
	"github.com/chaso-pa/sakunoie-lodging/backend/internal/testutil"
	"github.com/chaso-pa/sakunoie-lodging/backend/internal/utils"
	"github.com/google/uuid"
)

func edSeed(b byte) ed25519.PrivateKey {
	s := make([]byte, ed25519.SeedSize)
	s[0] = b
	return ed25519.NewKeyFromSeed(s)
}

// The browser talks to the API only: the photo is the raw request body, and
// nothing in the answers (body, headers, errors) or the logs points at the
// internal storage service or carries the guest's name.
func TestPassportImageUploadOverHTTP(t *testing.T) {
	h := newHarness(t)
	ticketKey, receiptKey := edSeed(21), edSeed(22)
	down := false
	gw := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var c struct{ Iss, Jti, Path string }
		_ = utils.VerifyJWS(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "),
			map[string]ed25519.PublicKey{"t": ticketKey.Public().(ed25519.PublicKey)}, &c)
		f, _, err := r.FormFile("file")
		if err != nil || down {
			w.Header().Set("X-Request-Id", "internal-gw-request")
			w.WriteHeader(http.StatusBadGateway)
			_, _ = w.Write([]byte(`{"code":"storage_unavailable","message":"smb down","details":[],"request_id":"internal-gw-request"}`))
			return
		}
		data, _ := io.ReadAll(f)
		sum := sha256.Sum256(data)
		rec, _ := utils.SignJWS(receiptKey, "r", map[string]any{
			"iss": "image-post-gateway", "aud": c.Iss, "jti": c.Jti, "path": c.Path, "byte_size": len(data),
			"sha256": hex.EncodeToString(sum[:]), "width": 1, "height": 1, "stored_at": time.Now().UTC().Format(time.RFC3339), "iat": time.Now().Unix(),
		})
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]string{"receipt": rec})
	}))
	defer gw.Close()
	h.manage.WithImageGateway(&services.ImageGateway{
		UploadURL: gw.URL + "/v1/uploads", ClientID: "sakunoie", Audience: "image-post-gateway",
		TicketKey: ticketKey, TicketKeyID: "t",
		ReceiptKeys: map[string]ed25519.PublicKey{"r": receiptKey.Public().(ed25519.PublicKey)}, HTTP: gw.Client(),
	})

	inv := h.invite(t, testutil.FacilitySaku, "2026-12-01", "2026-12-03")
	w := h.do(http.MethodPost, "/api/v1/guest-registrations",
		testutil.CreateBody(testutil.FacilitySaku, "2026-12-01", "2026-12-03", 1, foreignRep(secretPassport)),
		createHeaders("test-"+uuid.NewString(), inv))
	if w.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", w.Code, w.Body.String())
	}
	var created models.CreateGuestRegistrationResult
	_ = json.Unmarshal(w.Body.Bytes(), &created)
	auth := "Bearer " + *created.EditToken
	w = h.do(http.MethodGet, "/api/v1/guest-registrations/manage", nil, map[string]string{"Authorization": auth})
	var sum models.ManageSummary
	_ = json.Unmarshal(w.Body.Bytes(), &sum)
	if !sum.PassportImageUpload || !sum.Guests[0].CanUploadImage {
		t.Fatalf("upload not offered: %s", w.Body.String())
	}
	path := "/api/v1/guest-registrations/manage/guests/" + sum.Guests[0].PublicID + "/passport-images"

	upload := func(body []byte, contentType string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body))
		req.RemoteAddr = "192.0.2.10:1234"
		req.Header.Set("Authorization", auth)
		req.Header.Set("Content-Type", contentType)
		req.Header.Set("Origin", testWebOrigin)
		rec := httptest.NewRecorder()
		h.engine.ServeHTTP(rec, req)
		return rec
	}
	var answers string

	jpeg := append([]byte{0xFF, 0xD8, 0xFF, 0xE0}, make([]byte, 4096)...)
	w = upload(jpeg, "image/jpeg")
	if w.Code != http.StatusOK || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("upload: %d %s", w.Code, w.Body.String())
	}
	_ = json.Unmarshal(w.Body.Bytes(), &sum)
	if sum.Guests[0].PassportImages != 1 {
		t.Fatalf("passport_images = %d", sum.Guests[0].PassportImages)
	}
	answers += w.Body.String()

	cases := []struct {
		name        string
		body        []byte
		contentType string
		status      int
		code        string
	}{
		{"not an image", []byte("%PDF-1.7"), "application/pdf", http.StatusUnsupportedMediaType, "image_unsupported_type"},
		{"too large", append(jpeg[:4:4], make([]byte, services.PassportImageMaxBytes)...), "image/jpeg", http.StatusRequestEntityTooLarge, "payload_too_large"},
	}
	for _, tc := range cases {
		w = upload(tc.body, tc.contentType)
		if w.Code != tc.status || envelope(t, w)["code"] != tc.code {
			t.Fatalf("%s: %d %s", tc.name, w.Code, w.Body.String())
		}
		answers += w.Body.String()
	}

	down = true
	w = upload(jpeg, "image/jpeg")
	if w.Code != http.StatusServiceUnavailable || envelope(t, w)["code"] != "image_storage_unavailable" {
		t.Fatalf("storage down: %d %s", w.Code, w.Body.String())
	}
	if w.Header().Get("Access-Control-Allow-Origin") != testWebOrigin {
		t.Fatal("error answers keep CORS for the web origin")
	}
	answers += w.Body.String()
	for _, k := range []string{"X-Request-Id", "Location"} {
		answers += w.Header().Get(k)
	}

	host := strings.TrimPrefix(gw.URL, "http://")
	for _, leak := range []string{host, "gateway", "internal-gw-request", "smb", "ticket", "receipt", ".jpg", secretName} {
		if strings.Contains(strings.ToLower(answers), strings.ToLower(leak)) {
			t.Errorf("an answer leaks %q", leak)
		}
	}
	logs := h.logs.String()
	for _, leak := range []string{secretName, "Test_Redaction_Person", ".jpg", *created.EditToken} {
		if strings.Contains(logs, leak) {
			t.Errorf("logs leak %q", leak)
		}
	}
}
