package services

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"regexp"
	"strconv"
	"time"

	"github.com/chaso-pa/sakunoie-lodging/backend/internal/entities"
	"github.com/chaso-pa/sakunoie-lodging/backend/internal/models"
	"github.com/chaso-pa/sakunoie-lodging/backend/internal/utils"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Passport photo upload (docs/image-post-gateway.md, CLAUDE.md §13). The
// browser sends the photo to this API only; the API relays it to the internal
// image-post-gateway with a short-lived ticket it signs, verifies the
// gateway's signed receipt and records the upload. Nothing the browser sees
// (responses, error codes, the OpenAPI text) names or points at the gateway.

const (
	// PassportImageTicketTTL is the ticket lifetime (the gateway allows up to 15 min).
	PassportImageTicketTTL = 10 * time.Minute
	// PassportImageMaxBytes is the upload body limit put in every ticket
	// (must not exceed the gateway client's max_upload_bytes).
	PassportImageMaxBytes int64 = 15 << 20
	// MaxPendingPassportImages caps unexpired, unfinished tickets per guest.
	MaxPendingPassportImages = 3
	// MaxPassportImages caps stored photos per guest.
	MaxPassportImages = 5

	receiptIssuer = "image-post-gateway"
)

var (
	ErrUploadLimitReached = errors.New("upload_limit_reached")
	// Errors of the photo itself, reported to the guest.
	ErrImageTooLarge   = errors.New("image_too_large")
	ErrImageType       = errors.New("image_unsupported_type")
	ErrImageInvalid    = errors.New("image_invalid")
	ErrImageStorage    = errors.New("image_storage_unavailable")
	ErrReceiptInvalid  = errors.New("receipt_invalid")
	ErrReceiptConflict = errors.New("receipt_conflict")
)

// ImageGateway holds what this API needs to talk to image-post-gateway.
type ImageGateway struct {
	UploadURL   string // <internal origin>/v1/uploads
	ClientID    string
	Audience    string
	TicketKey   ed25519.PrivateKey
	TicketKeyID string
	ReceiptKeys map[string]ed25519.PublicKey
	// HTTP is the client for the gateway (nil: a client with GatewayTimeout).
	HTTP *http.Client
}

// GatewayTimeout bounds one relay to the gateway (decode + re-encode + SMB write).
const GatewayTimeout = 60 * time.Second

// PassportImageTicket is a signed upload ticket (internal: it never leaves the API).
type PassportImageTicket struct {
	Ticket         string
	UploadPublicID string
	ExpiresAt      time.Time
	MaxBytes       int64
}

// WithImageGateway enables passport photo upload (nil keeps it off).
func (s *GuestManageService) WithImageGateway(g *ImageGateway) *GuestManageService {
	s.gateway = g
	return s
}

type ticketClaims struct {
	Iss      string `json:"iss"`
	Aud      string `json:"aud"`
	Jti      string `json:"jti"`
	Iat      int64  `json:"iat"`
	Nbf      int64  `json:"nbf"`
	Exp      int64  `json:"exp"`
	Path     string `json:"path"`
	MaxBytes int64  `json:"max_bytes"`
}

type receiptClaims struct {
	Iss      string `json:"iss"`
	Aud      string `json:"aud"`
	Jti      string `json:"jti"`
	Path     string `json:"path"`
	ByteSize int64  `json:"byte_size"`
	SHA256   string `json:"sha256"`
	Width    int    `json:"width"`
	Height   int    `json:"height"`
	StoredAt string `json:"stored_at"`
	Iat      int64  `json:"iat"`
}

var sha256Hex = regexp.MustCompile(`^[0-9a-f]{64}$`)

// IssuePassportImageTicket signs an upload ticket for one guest of the
// token's registration. Only guests with has_japan_address=false are
// eligible (403 field_not_editable otherwise). The registration row is
// locked by Resolve, so sequence numbers never collide.
func (s *GuestManageService) IssuePassportImageTicket(ctx context.Context, token, guestPublicID string) (*PassportImageTicket, error) {
	if s.gateway == nil {
		return nil, ErrNotFound
	}
	var out *PassportImageTicket
	err := s.manageTx(ctx, func(tx *gorm.DB) error {
		tok, reg, err := s.tokens.Resolve(tx, token)
		if err != nil {
			return err
		}
		var g entities.Guest
		err = tx.Where("public_id = ? AND registration_id = ?", guestPublicID, reg.ID).Take(&g).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if g.HasJapanAddress {
			return newDomainError(ErrFieldNotEditable, FieldError{"path.guest_public_id", "passport photos are only collected for guests without a Japanese address"})
		}
		now := s.clock.Now()
		var rows []entities.PassportImageUpload
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("guest_id = ?", g.ID).Find(&rows).Error; err != nil {
			return err
		}
		var completed, pending int
		var seq uint32
		for _, r := range rows {
			seq = max(seq, r.Sequence)
			switch {
			case r.CompletedAt != nil:
				completed++
			case r.TicketExpiresAt.After(now):
				pending++
			}
		}
		if completed >= MaxPassportImages {
			return newDomainError(ErrUploadLimitReached, FieldError{"path.guest_public_id", "the maximum number of photos is already stored"})
		}
		if pending >= MaxPendingPassportImages {
			return newDomainError(ErrUploadLimitReached, FieldError{"path.guest_public_id", "too many unfinished uploads; try again in a few minutes"})
		}
		seq++

		// The ticket never outlives the edit token that requested it.
		exp := now.Add(PassportImageTicketTTL)
		if tok.ExpiresAt.Before(exp) {
			exp = tok.ExpiresAt
		}
		if exp.Unix() <= now.Unix() {
			return ErrTokenExpired
		}
		var f entities.Facility
		if err := tx.Where("id = ?", reg.FacilityID).Take(&f).Error; err != nil {
			return err
		}
		// The path (and so the guest's unmasked name) is readable by the browser holding the
		// ticket: the edit-token holder, who registered these guests (spec §2).
		path, err := utils.PassportImagePath(f.Code, utils.CivilDateFromDB(reg.CheckInDate), reg.PublicID, g.FullName, g.PublicID, seq)
		if err != nil {
			return err
		}
		jti := uuid.NewString()
		row := entities.PassportImageUpload{
			PublicID:        jti,
			GuestID:         g.ID,
			Sequence:        seq,
			StoragePath:     path,
			TicketExpiresAt: time.Unix(exp.Unix(), 0).UTC(),
			CreatedAt:       now,
			UpdatedAt:       now,
		}
		if err := tx.Create(&row).Error; err != nil {
			return err
		}
		ticket, err := utils.SignJWS(s.gateway.TicketKey, s.gateway.TicketKeyID, ticketClaims{
			Iss: s.gateway.ClientID, Aud: s.gateway.Audience, Jti: jti,
			Iat: now.Unix(), Nbf: now.Unix(), Exp: exp.Unix(),
			Path: path, MaxBytes: PassportImageMaxBytes,
		})
		if err != nil {
			return err
		}
		if err := writeAuditMeta(tx, s.clock, reg.FacilityID, &reg.ID, entities.ActorGuestToken, nil, "passport_image.ticket_issued",
			map[string]string{"guest_public_id": g.PublicID, "upload_public_id": jti}); err != nil {
			return err
		}
		out = &PassportImageTicket{
			Ticket:         ticket,
			UploadPublicID: jti,
			ExpiresAt:      row.TicketExpiresAt,
			MaxBytes:       PassportImageMaxBytes,
		}
		return nil
	})
	return out, err
}

// RecordPassportImageReceipt verifies the gateway's receipt and marks the
// upload complete. A receipt only proves "the ticket with this jti stored
// this file"; it must name an upload of this token's registration with the
// same path. Recording the same receipt again is a no-op; a different file
// for a completed upload is 409 receipt_conflict.
func (s *GuestManageService) RecordPassportImageReceipt(ctx context.Context, token, receipt string) (*models.ManageSummary, error) {
	if s.gateway == nil {
		return nil, ErrNotFound
	}
	var c receiptClaims
	if err := utils.VerifyJWS(receipt, s.gateway.ReceiptKeys, &c); err != nil {
		return nil, newDomainError(ErrReceiptInvalid, FieldError{"body.receipt", "is not a valid receipt"})
	}
	if c.Iss != receiptIssuer || c.Aud != s.gateway.ClientID || !sha256Hex.MatchString(c.SHA256) || c.ByteSize <= 0 {
		return nil, newDomainError(ErrReceiptInvalid, FieldError{"body.receipt", "is not a valid receipt"})
	}
	var out *models.ManageSummary
	err := s.manageTx(ctx, func(tx *gorm.DB) error {
		tok, reg, err := s.tokens.Resolve(tx, token)
		if err != nil {
			return err
		}
		var row entities.PassportImageUpload
		err = tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Joins("JOIN guests ON guests.id = passport_image_uploads.guest_id").
			Where("passport_image_uploads.public_id = ? AND guests.registration_id = ?", c.Jti, reg.ID).
			Take(&row).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return newDomainError(ErrReceiptInvalid, FieldError{"body.receipt", "does not belong to this registration"})
		}
		if err != nil {
			return err
		}
		if c.Path != row.StoragePath {
			return newDomainError(ErrReceiptInvalid, FieldError{"body.receipt", "does not match the upload"})
		}
		if row.CompletedAt != nil {
			if row.SHA256 == nil || *row.SHA256 != c.SHA256 {
				return newDomainError(ErrReceiptConflict, FieldError{"body.receipt", "the upload was already recorded with another file"})
			}
		} else {
			now := s.clock.Now()
			size := uint64(c.ByteSize)
			if err := tx.Model(&entities.PassportImageUpload{}).Where("id = ?", row.ID).Updates(map[string]any{
				"completed_at": now, "byte_size": size, "sha256": c.SHA256, "updated_at": now,
			}).Error; err != nil {
				return err
			}
			var guestPublicID string
			if err := tx.Model(&entities.Guest{}).Where("id = ?", row.GuestID).Pluck("public_id", &guestPublicID).Error; err != nil {
				return err
			}
			if err := writeAuditMeta(tx, s.clock, reg.FacilityID, &reg.ID, entities.ActorGuestToken, nil, "passport_image.uploaded",
				map[string]string{"guest_public_id": guestPublicID, "upload_public_id": row.PublicID}); err != nil {
				return err
			}
		}
		out, err = s.summary(tx, tok, reg)
		return err
	})
	return out, err
}

// UploadPassportImage stores one photo for a guest of the token's
// registration: ticket (tx 1) → relay to the gateway (no transaction or lock
// held) → receipt (tx 2). A photo the gateway refuses releases its ticket, so
// it does not count as pending. Gateway details are logged by status and code
// only and reported to the guest as one of the image_* errors.
func (s *GuestManageService) UploadPassportImage(ctx context.Context, token, guestPublicID string, data []byte) (*models.ManageSummary, error) {
	if s.gateway == nil {
		return nil, ErrNotFound
	}
	switch {
	case int64(len(data)) > PassportImageMaxBytes:
		return nil, newDomainError(ErrImageTooLarge, FieldError{"body", "the photo must be 15 MB or smaller"})
	case !isSupportedImage(data):
		return nil, newDomainError(ErrImageType, FieldError{"body", "the photo must be JPEG, PNG or WebP"})
	}
	ticket, err := s.IssuePassportImageTicket(ctx, token, guestPublicID)
	if err != nil {
		return nil, err
	}
	receipt, err := s.gateway.upload(ctx, ticket.Ticket, data)
	if err != nil {
		s.releaseTicket(ticket.UploadPublicID)
		return nil, err
	}
	sum, err := s.RecordPassportImageReceipt(ctx, token, receipt)
	if errors.Is(err, ErrReceiptInvalid) || errors.Is(err, ErrReceiptConflict) {
		// The gateway answered with a receipt we cannot accept: a server-side fault.
		slog.ErrorContext(ctx, "image storage receipt rejected", "request_id", utils.RequestID(ctx), "error_kind", ErrorKind(err))
		return nil, newDomainError(ErrImageStorage)
	}
	return sum, err
}

// isSupportedImage checks the magic bytes of JPEG, PNG and WebP (the
// Content-Type header is not trusted; the gateway checks again).
func isSupportedImage(b []byte) bool {
	switch {
	case len(b) >= 3 && b[0] == 0xFF && b[1] == 0xD8 && b[2] == 0xFF:
		return true
	case len(b) >= 8 && bytes.Equal(b[:8], []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1A, '\n'}):
		return true
	case len(b) >= 12 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WEBP":
		return true
	}
	return false
}

// releaseTicket expires an unfinished ticket the gateway did not use, so it
// no longer counts against the pending limit. Best effort.
func (s *GuestManageService) releaseTicket(jti string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = s.db.WithContext(ctx).Model(&entities.PassportImageUpload{}).
		Where("public_id = ? AND completed_at IS NULL", jti).
		Updates(map[string]any{"ticket_expires_at": s.clock.Now(), "updated_at": s.clock.Now()}).Error
}

type gatewayAnswer struct {
	Receipt string `json:"receipt"`
	Code    string `json:"code"`
}

// upload posts the photo to the gateway and returns its receipt.
func (g *ImageGateway) upload(ctx context.Context, ticket string, data []byte) (string, error) {
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, err := mw.CreateFormFile("file", "photo")
	if err != nil {
		return "", err
	}
	if _, err := part.Write(data); err != nil {
		return "", err
	}
	if err := mw.Close(); err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.UploadURL, &body)
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+ticket)
	client := g.HTTP
	if client == nil {
		client = &http.Client{Timeout: GatewayTimeout}
	}
	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		slog.WarnContext(ctx, "image storage unreachable", "request_id", utils.RequestID(ctx), "error_kind", "network")
		return "", newDomainError(ErrImageStorage)
	}
	defer resp.Body.Close()
	var ans gatewayAnswer
	_ = json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&ans)
	if resp.StatusCode == http.StatusCreated && ans.Receipt != "" {
		return ans.Receipt, nil
	}
	switch {
	case resp.StatusCode == http.StatusRequestEntityTooLarge:
		return "", newDomainError(ErrImageTooLarge, FieldError{"body", "the photo must be 15 MB or smaller"})
	case resp.StatusCode == http.StatusUnsupportedMediaType:
		return "", newDomainError(ErrImageType, FieldError{"body", "the photo must be JPEG, PNG or WebP"})
	case resp.StatusCode == http.StatusUnprocessableEntity && ans.Code == "image_invalid":
		return "", newDomainError(ErrImageInvalid, FieldError{"body", "the photo could not be read"})
	}
	// Ticket refusals, storage failures, throttling: a server-side problem.
	slog.WarnContext(ctx, "image storage refused upload", "request_id", utils.RequestID(ctx),
		"error_kind", "gateway_"+strconv.Itoa(resp.StatusCode), "gateway_code", safeCode(ans.Code))
	return "", newDomainError(ErrImageStorage)
}

var codePattern = regexp.MustCompile(`^[a-z_]{1,40}$`)

// safeCode keeps a gateway error code only if it looks like one (no free text in logs).
func safeCode(c string) string {
	if codePattern.MatchString(c) {
		return c
	}
	return "other"
}

// passportImageStat is the stored photos of one guest.
type passportImageStat struct {
	Count int
	Last  *time.Time
}

// completedPassportImages returns the stored photos per guest ID.
func completedPassportImages(tx *gorm.DB, guestIDs []uint64) (map[uint64]passportImageStat, error) {
	out := map[uint64]passportImageStat{}
	if len(guestIDs) == 0 {
		return out, nil
	}
	var rows []struct {
		GuestID uint64
		N       int
		Last    *time.Time
	}
	err := tx.Model(&entities.PassportImageUpload{}).
		Select("guest_id, COUNT(*) AS n, MAX(completed_at) AS last").
		Where("guest_id IN ? AND completed_at IS NOT NULL", guestIDs).
		Group("guest_id").Scan(&rows).Error
	for _, r := range rows {
		out[r.GuestID] = passportImageStat{Count: r.N, Last: r.Last}
	}
	return out, err
}
