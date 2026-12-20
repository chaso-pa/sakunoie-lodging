package services_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"testing"
	"time"

	"github.com/chaso-pa/sakunoie-lodging/backend/internal/models"
	"github.com/chaso-pa/sakunoie-lodging/backend/internal/services"
	"github.com/chaso-pa/sakunoie-lodging/backend/internal/testutil"
	"github.com/chaso-pa/sakunoie-lodging/backend/internal/utils"
)

// TestContractImageGateway relays a photo through a real image-post-gateway
// (memory storage is enough): ticket → upload → receipt. Opt-in:
//
//	IMAGE_GATEWAY_CONTRACT_URL=http://127.0.0.1:18090
//	IMAGE_GATEWAY_CONTRACT_TICKET_KEY=<private key registered in the gateway's clients.yaml as client "sakunoie">
//	IMAGE_GATEWAY_CONTRACT_TICKET_KID=<its kid>
//	IMAGE_GATEWAY_CONTRACT_RECEIPT_PUBLIC_KEY=<gateway receipt public key>
//	IMAGE_GATEWAY_CONTRACT_RECEIPT_KID=<GATEWAY_RECEIPT_KEY_ID>
//
// plus TEST_DATABASE_URL like the other integration tests.
func TestContractImageGateway(t *testing.T) {
	url := os.Getenv("IMAGE_GATEWAY_CONTRACT_URL")
	if url == "" {
		t.Skip("SKIP: contract test needs IMAGE_GATEWAY_CONTRACT_URL and keys (see the test comment)")
	}
	tk, err := utils.ParseEd25519PrivateKey(os.Getenv("IMAGE_GATEWAY_CONTRACT_TICKET_KEY"))
	if err != nil {
		t.Fatalf("ticket key: %v", err)
	}
	rk, err := utils.ParseEd25519PublicKey(os.Getenv("IMAGE_GATEWAY_CONTRACT_RECEIPT_PUBLIC_KEY"))
	if err != nil {
		t.Fatalf("receipt key: %v", err)
	}
	e := setup(t)
	// The gateway checks exp against the real clock.
	e.clock.Set(time.Now().UTC().Truncate(time.Microsecond))
	e.manage.WithImageGateway(&services.ImageGateway{
		UploadURL: url + "/v1/uploads", ClientID: "sakunoie", Audience: "image-post-gateway",
		TicketKey: tk, TicketKeyID: os.Getenv("IMAGE_GATEWAY_CONTRACT_TICKET_KID"),
		ReceiptKeys: map[string]ed25519.PublicKey{os.Getenv("IMAGE_GATEWAY_CONTRACT_RECEIPT_KID"): rk},
	})
	ctx := context.Background()
	res := e.mustCreate(t, newKey(), contractBody(e))
	token := *res.Body.EditToken
	sum, err := e.manage.Summary(ctx, token)
	if err != nil {
		t.Fatal(err)
	}
	guest := sum.Guests[0]

	img := image.NewRGBA(image.Rect(0, 0, 640, 480))
	for y := range 480 {
		for x := range 640 {
			img.Set(x, y, color.RGBA{uint8(x), uint8(y), 128, 255})
		}
	}
	var pic bytes.Buffer
	if err := jpeg.Encode(&pic, img, nil); err != nil {
		t.Fatal(err)
	}
	// The API relays the photo: ticket → gateway → receipt, all server-side.
	sum, err = e.manage.UploadPassportImage(ctx, token, guest.PublicID, pic.Bytes())
	if err != nil {
		t.Fatalf("upload through the gateway: %v", err)
	}
	if sum.Guests[0].PassportImages != 1 {
		t.Fatalf("passport_images = %d", sum.Guests[0].PassportImages)
	}
	// A non-image is refused by the API before the gateway is called.
	_, err = e.manage.UploadPassportImage(ctx, token, guest.PublicID, []byte("%PDF-1.7"))
	expectErr(t, err, services.ErrImageType)
}

// contractBody is a stay starting today in Tokyo, so the invitation and the
// edit token are valid on the real clock.
func contractBody(e *env) *models.CreateGuestRegistrationBody {
	tokyo, _ := time.LoadLocation("Asia/Tokyo")
	in := utils.CivilDateIn(e.clock.Now(), tokyo).ToDB()
	return testutil.CreateBody(testutil.FacilitySaku, in.Format("2006-01-02"), in.AddDate(0, 0, 2).Format("2006-01-02"), 1,
		testutil.ForeignRepresentative("Test Contract Guest", "TP1234567"))
}
