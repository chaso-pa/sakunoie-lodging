package services_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/csv"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/chaso-pa/sakunoie-lodging/backend/internal/entities"
	"github.com/chaso-pa/sakunoie-lodging/backend/internal/models"
	"github.com/chaso-pa/sakunoie-lodging/backend/internal/services"
	"github.com/chaso-pa/sakunoie-lodging/backend/internal/testutil"
	"github.com/chaso-pa/sakunoie-lodging/backend/internal/utils"
)

// Synthetic keys: the ticket key stands for this API, the receipt key for
// image-post-gateway.
var (
	ticketKey  = seedKey(11)
	receiptKey = seedKey(12)
)

func seedKey(b byte) ed25519.PrivateKey {
	s := make([]byte, ed25519.SeedSize)
	s[0] = b
	return ed25519.NewKeyFromSeed(s)
}

func testGateway() *services.ImageGateway {
	return &services.ImageGateway{
		UploadURL: "https://upload.test.example/v1/uploads", ClientID: "sakunoie", Audience: "image-post-gateway",
		TicketKey: ticketKey, TicketKeyID: "sakunoie-test",
		ReceiptKeys: map[string]ed25519.PublicKey{"gw-test": receiptKey.Public().(ed25519.PublicKey)},
	}
}

type gotTicket struct {
	Iss      string `json:"iss"`
	Aud      string `json:"aud"`
	Jti      string `json:"jti"`
	Iat      int64  `json:"iat"`
	Nbf      int64  `json:"nbf"`
	Exp      int64  `json:"exp"`
	Path     string `json:"path"`
	MaxBytes int64  `json:"max_bytes"`
}

func decodeTicket(t *testing.T, raw string) gotTicket {
	t.Helper()
	var c gotTicket
	if err := utils.VerifyJWS(raw, map[string]ed25519.PublicKey{"sakunoie-test": ticketKey.Public().(ed25519.PublicKey)}, &c); err != nil {
		t.Fatalf("ticket does not verify: %v", err)
	}
	return c
}

// receiptFor plays the gateway: it signs a receipt for the ticket's jti/path.
func receiptFor(t *testing.T, key ed25519.PrivateKey, kid string, c gotTicket, mutate func(map[string]any)) string {
	t.Helper()
	claims := map[string]any{
		"iss": "image-post-gateway", "aud": "sakunoie", "jti": c.Jti, "path": c.Path,
		"byte_size": 812345, "sha256": strings.Repeat("ab", 32), "width": 2400, "height": 1700,
		"stored_at": "2026-11-20T03:00:00Z", "iat": 1795143600,
	}
	if mutate != nil {
		mutate(claims)
	}
	r, err := utils.SignJWS(key, kid, claims)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// foreignRegistration creates a registration whose representative has no
// Japanese address, plus one domestic companion.
func foreignRegistration(t *testing.T, e *env) (token string, foreign, domestic models.ManageGuest) {
	t.Helper()
	res := e.mustCreate(t, newKey(), sakuBody(2,
		testutil.ForeignRepresentative("Test Foreign Rep", "TP1234567"),
		testutil.ForeignGuest("Test Companion", "TP7654321")))
	token = *res.Body.EditToken
	sum, err := e.manage.Summary(context.Background(), token)
	if err != nil {
		t.Fatal(err)
	}
	foreign = sum.Guests[0]
	domestic = sum.Guests[1]
	// Make the companion domestic directly: the token cannot change it.
	if err := e.db.Model(&entities.Guest{}).Where("public_id = ?", domestic.PublicID).
		Updates(map[string]any{"has_japan_address": true, "nationality": nil, "passport_number_ciphertext": nil, "passport_number_last4": nil}).Error; err != nil {
		t.Fatal(err)
	}
	return token, foreign, domestic
}

func TestIntegrationPassportImageTicketAndReceipt(t *testing.T) {
	e := setup(t)
	e.manage.WithImageGateway(testGateway())
	ctx := context.Background()
	token, foreign, domestic := foreignRegistration(t, e)

	sum, err := e.manage.Summary(ctx, token)
	if err != nil {
		t.Fatal(err)
	}
	if !sum.PassportImageUpload || !sum.Guests[0].CanUploadImage || sum.Guests[1].CanUploadImage {
		t.Fatalf("upload flags: enabled=%v foreign=%v domestic=%v", sum.PassportImageUpload, sum.Guests[0].CanUploadImage, sum.Guests[1].CanUploadImage)
	}
	version := sum.Version

	tk, err := e.manage.IssuePassportImageTicket(ctx, token, foreign.PublicID)
	if err != nil {
		t.Fatal(err)
	}
	c := decodeTicket(t, tk.Ticket)
	reg := e.registration(t, sum.PublicID)
	wantPrefix := "saku-no-ie/20261201_" + reg.PublicID + "/Test_Foreign_Rep_" + foreign.PublicID[:8] + "_1.jpg"
	if c.Iss != "sakunoie" || c.Aud != "image-post-gateway" || c.Jti != tk.UploadPublicID || c.Path != wantPrefix ||
		c.MaxBytes != services.PassportImageMaxBytes || c.Exp-c.Iat != int64(services.PassportImageTicketTTL/time.Second) || c.Nbf != c.Iat {
		t.Fatalf("unexpected ticket claims %+v (want path %q)", c, wantPrefix)
	}
	if tk.UploadURL != "https://upload.test.example/v1/uploads" || tk.MaxBytes != services.PassportImageMaxBytes {
		t.Fatalf("ticket response %+v", tk)
	}

	// Receipt → recorded; ETag unchanged; summary shows the photo.
	rec := receiptFor(t, receiptKey, "gw-test", c, nil)
	sum, err = e.manage.RecordPassportImageReceipt(ctx, token, rec)
	if err != nil {
		t.Fatal(err)
	}
	if sum.Guests[0].PassportImages != 1 || sum.Version != version {
		t.Fatalf("after receipt: images=%d version %s→%s", sum.Guests[0].PassportImages, version, sum.Version)
	}
	// Same receipt again: no-op.
	if _, err := e.manage.RecordPassportImageReceipt(ctx, token, rec); err != nil {
		t.Fatalf("replayed receipt: %v", err)
	}
	// Another file for the recorded upload: conflict.
	_, err = e.manage.RecordPassportImageReceipt(ctx, token, receiptFor(t, receiptKey, "gw-test", c, func(m map[string]any) {
		m["sha256"] = strings.Repeat("cd", 32)
	}))
	expectErr(t, err, services.ErrReceiptConflict)

	var row entities.PassportImageUpload
	if err := e.db.Where("public_id = ?", c.Jti).Take(&row).Error; err != nil {
		t.Fatal(err)
	}
	if row.CompletedAt == nil || row.ByteSize == nil || *row.ByteSize != 812345 || row.SHA256 == nil || row.Sequence != 1 {
		t.Fatalf("row not completed: %+v", row)
	}

	// The next ticket takes sequence 2.
	tk2, err := e.manage.IssuePassportImageTicket(ctx, token, foreign.PublicID)
	if err != nil {
		t.Fatal(err)
	}
	if p := decodeTicket(t, tk2.Ticket).Path; !strings.HasSuffix(p, "_2.jpg") {
		t.Fatalf("second path %q", p)
	}

	// Domestic guests and unknown guests are refused.
	_, err = e.manage.IssuePassportImageTicket(ctx, token, domestic.PublicID)
	expectErr(t, err, services.ErrFieldNotEditable)
	_, err = e.manage.IssuePassportImageTicket(ctx, token, "00000000-0000-4000-8000-000000000000")
	expectErr(t, err, services.ErrNotFound)

	// Audit rows carry public IDs only, never the path or name.
	var audits []entities.AuditLog
	if err := e.db.Where("registration_id = ? AND action LIKE 'passport_image.%'", reg.ID).Find(&audits).Error; err != nil {
		t.Fatal(err)
	}
	if len(audits) != 3 {
		t.Fatalf("audit rows = %d, want 3 (2 tickets, 1 upload)", len(audits))
	}
	for _, a := range audits {
		if a.ChangedFieldsJSON == nil || strings.Contains(*a.ChangedFieldsJSON, "Foreign") || strings.Contains(*a.ChangedFieldsJSON, ".jpg") {
			t.Fatalf("audit leaks PII: %v", a.ChangedFieldsJSON)
		}
	}
}

func TestIntegrationPassportImageReceiptRejections(t *testing.T) {
	e := setup(t)
	e.manage.WithImageGateway(testGateway())
	ctx := context.Background()
	token, foreign, _ := foreignRegistration(t, e)
	otherToken, otherForeign, _ := foreignRegistration(t, e)

	tk, err := e.manage.IssuePassportImageTicket(ctx, token, foreign.PublicID)
	if err != nil {
		t.Fatal(err)
	}
	c := decodeTicket(t, tk.Ticket)
	cases := map[string]string{
		"wrong key":    receiptFor(t, seedKey(99), "gw-test", c, nil),
		"unknown kid":  receiptFor(t, receiptKey, "gw-other", c, nil),
		"wrong aud":    receiptFor(t, receiptKey, "gw-test", c, func(m map[string]any) { m["aud"] = "other-client" }),
		"wrong iss":    receiptFor(t, receiptKey, "gw-test", c, func(m map[string]any) { m["iss"] = "someone" }),
		"path changed": receiptFor(t, receiptKey, "gw-test", c, func(m map[string]any) { m["path"] = "saku-no-ie/x/y.jpg" }),
		"unknown jti":  receiptFor(t, receiptKey, "gw-test", c, func(m map[string]any) { m["jti"] = "00000000-0000-4000-8000-000000000000" }),
		"bad sha256":   receiptFor(t, receiptKey, "gw-test", c, func(m map[string]any) { m["sha256"] = "XYZ" }),
		"zero size":    receiptFor(t, receiptKey, "gw-test", c, func(m map[string]any) { m["byte_size"] = 0 }),
		"not a jws":    "not-a-receipt",
	}
	for name, rec := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := e.manage.RecordPassportImageReceipt(ctx, token, rec)
			expectErr(t, err, services.ErrReceiptInvalid)
		})
	}
	// A valid receipt presented with another registration's edit token.
	_, err = e.manage.RecordPassportImageReceipt(ctx, otherToken, receiptFor(t, receiptKey, "gw-test", c, nil))
	expectErr(t, err, services.ErrReceiptInvalid)
	_, err = e.manage.IssuePassportImageTicket(ctx, otherToken, foreign.PublicID)
	expectErr(t, err, services.ErrNotFound)
	_ = otherForeign

	var row entities.PassportImageUpload
	if err := e.db.Where("public_id = ?", c.Jti).Take(&row).Error; err != nil {
		t.Fatal(err)
	}
	if row.CompletedAt != nil {
		t.Fatal("rejected receipt completed the upload")
	}
}

func TestIntegrationPassportImageLimitsAndExpiry(t *testing.T) {
	e := setup(t)
	e.manage.WithImageGateway(testGateway())
	ctx := context.Background()
	token, foreign, _ := foreignRegistration(t, e)

	for range services.MaxPendingPassportImages {
		if _, err := e.manage.IssuePassportImageTicket(ctx, token, foreign.PublicID); err != nil {
			t.Fatal(err)
		}
	}
	_, err := e.manage.IssuePassportImageTicket(ctx, token, foreign.PublicID)
	expectErr(t, err, services.ErrUploadLimitReached)

	// Expired tickets no longer count as pending.
	e.clock.Advance(services.PassportImageTicketTTL + time.Second)
	var last gotTicket
	for range services.MaxPassportImages {
		tk, err := e.manage.IssuePassportImageTicket(ctx, token, foreign.PublicID)
		if err != nil {
			t.Fatal(err)
		}
		last = decodeTicket(t, tk.Ticket)
		if _, err := e.manage.RecordPassportImageReceipt(ctx, token, receiptFor(t, receiptKey, "gw-test", last, nil)); err != nil {
			t.Fatal(err)
		}
	}
	if !strings.HasSuffix(last.Path, "_8.jpg") {
		t.Fatalf("sequence after 3 expired + 5 stored: %q", last.Path)
	}
	_, err = e.manage.IssuePassportImageTicket(ctx, token, foreign.PublicID)
	expectErr(t, err, services.ErrUploadLimitReached)

	// Off: 404, and the summary says so.
	e.manage.WithImageGateway(nil)
	_, err = e.manage.IssuePassportImageTicket(ctx, token, foreign.PublicID)
	expectErr(t, err, services.ErrNotFound)
	sum, err := e.manage.Summary(ctx, token)
	if err != nil {
		t.Fatal(err)
	}
	if sum.PassportImageUpload || sum.Guests[0].CanUploadImage || sum.Guests[0].PassportImages != 5 {
		t.Fatalf("off summary: %+v", sum.Guests[0])
	}
}

// The ticket never outlives the edit token: near the end of the checkout
// day the expiry is the token's.
func TestIntegrationPassportImageTicketCappedByEditToken(t *testing.T) {
	e := setup(t)
	e.manage.WithImageGateway(testGateway())
	ctx := context.Background()
	token, foreign, _ := foreignRegistration(t, e)

	// Checkout 2026-12-03, Asia/Tokyo: the token ends 2026-12-03 14:59:59.999999 UTC.
	e.clock.Set(time.Date(2026, 12, 3, 14, 57, 0, 0, time.UTC))
	tk, err := e.manage.IssuePassportImageTicket(ctx, token, foreign.PublicID)
	if err != nil {
		t.Fatal(err)
	}
	c := decodeTicket(t, tk.Ticket)
	if want := time.Date(2026, 12, 3, 14, 59, 59, 0, time.UTC).Unix(); c.Exp != want {
		t.Fatalf("exp = %v, want %v", time.Unix(c.Exp, 0).UTC(), time.Unix(want, 0).UTC())
	}
	e.clock.Set(time.Date(2026, 12, 3, 15, 0, 0, 0, time.UTC))
	_, err = e.manage.IssuePassportImageTicket(ctx, token, foreign.PublicID)
	expectErr(t, err, services.ErrTokenExpired)
}

func TestIntegrationPassportImageAdminViews(t *testing.T) {
	e := setup(t)
	e.manage.WithImageGateway(testGateway())
	ctx := context.Background()
	token, foreign, _ := foreignRegistration(t, e)
	tk, err := e.manage.IssuePassportImageTicket(ctx, token, foreign.PublicID)
	if err != nil {
		t.Fatal(err)
	}
	sum, err := e.manage.RecordPassportImageReceipt(ctx, token, receiptFor(t, receiptKey, "gw-test", decodeTicket(t, tk.Ticket), nil))
	if err != nil {
		t.Fatal(err)
	}

	testutil.GrantAdmin(t, e.db, "uid-photo-admin", services.RoleOwner, testutil.FacilitySaku)
	auth := services.NewAdminAuthService(e.db, testutil.FakeVerifier{"tok": "uid-photo-admin"})
	scope, err := auth.Authenticate(ctx, "tok")
	if err != nil {
		t.Fatal(err)
	}
	d, err := e.admin.Detail(ctx, *scope, sum.PublicID, false)
	if err != nil {
		t.Fatal(err)
	}
	if d.Guests[0].PassportImages != 1 || d.Guests[0].PassportImageAt == nil || d.Guests[1].PassportImages != 0 {
		t.Fatalf("admin detail photos: %+v / %+v", d.Guests[0], d.Guests[1])
	}

	res, err := e.admin.Export(ctx, *scope, services.ExportFilter{FacilityID: testutil.FacilityID(t, e.db, testutil.FacilitySaku)})
	if err != nil {
		t.Fatal(err)
	}
	recs, err := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(res.CSV, []byte("\xEF\xBB\xBF")))).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	col := len(services.ExportColumns) - 1
	if recs[0][col] != "passport_image_count" || recs[1][col] != "1" || recs[2][col] != "0" {
		t.Fatalf("CSV photo column: %v / %v / %v", recs[0][col], recs[1][col], recs[2][col])
	}
	if bytes.Contains(res.CSV, []byte(".jpg")) {
		t.Fatal("CSV leaks the storage path")
	}
}

// Concurrent ticket requests for one guest never share a sequence number
// (the registration row lock serializes them); exactly the pending cap wins.
func TestIntegrationPassportImageConcurrentTickets(t *testing.T) {
	e := setup(t)
	e.manage.WithImageGateway(testGateway())
	token, foreign, _ := foreignRegistration(t, e)

	const n = 8
	errs := make([]error, n)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, errs[i] = e.manage.IssuePassportImageTicket(context.Background(), token, foreign.PublicID)
		}()
	}
	close(start)
	wg.Wait()
	ok, limited := 0, 0
	for _, err := range errs {
		switch {
		case err == nil:
			ok++
		case errors.Is(err, services.ErrUploadLimitReached):
			limited++
		default:
			t.Errorf("unexpected error: %v", err)
		}
	}
	if ok != services.MaxPendingPassportImages || limited != n-ok {
		t.Fatalf("ok=%d limited=%d", ok, limited)
	}
	var seqs []uint32
	if err := e.db.Model(&entities.PassportImageUpload{}).Order("sequence").Pluck("sequence", &seqs).Error; err != nil {
		t.Fatal(err)
	}
	if len(seqs) != 3 || seqs[0] != 1 || seqs[1] != 2 || seqs[2] != 3 {
		t.Fatalf("sequences %v", seqs)
	}
}
