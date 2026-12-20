package entities

import "time"

// PassportImageUpload is one upload ticket for image-post-gateway
// (docs/image-post-gateway.md §4.1). StoragePath contains the guest's name:
// never return it from an API or log it.
type PassportImageUpload struct {
	ID              uint64 `gorm:"primaryKey"`
	PublicID        string // = the ticket's jti
	GuestID         uint64
	Sequence        uint32
	StoragePath     string
	TicketExpiresAt time.Time
	CompletedAt     *time.Time
	ByteSize        *uint64
	SHA256          *string `gorm:"column:sha256"`
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

func (PassportImageUpload) TableName() string { return "passport_image_uploads" }
