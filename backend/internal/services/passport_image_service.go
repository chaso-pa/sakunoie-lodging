package services

import (
	"context"
	"crypto/ed25519"
	"errors"
	"regexp"
	"time"

	"github.com/chaso-pa/sakunoie-lodging/backend/internal/entities"
	"github.com/chaso-pa/sakunoie-lodging/backend/internal/models"
	"github.com/chaso-pa/sakunoie-lodging/backend/internal/utils"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Passport photo upload through image-post-gateway
// (docs/image-post-gateway.md §2, §4). The browser gets a short-lived ticket
// signed here, posts the image to the gateway, and hands the gateway's
// signed receipt back. The gateway never calls this API and vice versa.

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
	ErrReceiptInvalid     = errors.New("receipt_invalid")
	ErrReceiptConflict    = errors.New("receipt_conflict")
)

// ImageGateway holds what this API needs to talk to image-post-gateway.
type ImageGateway struct {
	UploadURL   string // <origin>/v1/uploads
	ClientID    string
	Audience    string
	TicketKey   ed25519.PrivateKey
	TicketKeyID string
	ReceiptKeys map[string]ed25519.PublicKey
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
func (s *GuestManageService) IssuePassportImageTicket(ctx context.Context, token, guestPublicID string) (*models.PassportImageTicket, error) {
	if s.gateway == nil {
		return nil, ErrNotFound
	}
	var out *models.PassportImageTicket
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
		out = &models.PassportImageTicket{
			Ticket:         ticket,
			UploadURL:      s.gateway.UploadURL,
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
