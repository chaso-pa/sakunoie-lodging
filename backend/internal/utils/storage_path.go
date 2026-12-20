package utils

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// Passport image paths for image-post-gateway (docs/image-post-gateway.md
// §4.2). The gateway re-validates every segment (NFC, 1–120 bytes, no
// control or `\/:*?"<>|`, no leading/trailing space or dot, no Windows
// reserved names, `.jpg`); the helpers here only ever build paths that pass.

const (
	nameMaxRunes = 40
	nameMaxBytes = 60
)

var facilityCodeSegment = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)

// StorageName turns a guest's full name into a file-name stem: NFC,
// whitespace runs → "_", control/format characters and the characters SMB
// refuses dropped, at most 40 runes and 60 bytes. Empty → "guest".
func StorageName(fullName string) string {
	var b strings.Builder
	space := false
	for _, r := range norm.NFC.String(fullName) {
		switch {
		case unicode.IsSpace(r):
			space = true
			continue
		case unicode.IsControl(r), unicode.Is(unicode.Cf, r), strings.ContainsRune(`\/:*?"<>|.`, r):
			continue
		}
		if space && b.Len() > 0 {
			b.WriteByte('_')
		}
		space = false
		b.WriteRune(r)
	}
	s := b.String()
	runes, bytes := 0, 0
	for i, r := range s {
		n := utf8.RuneLen(r)
		if runes == nameMaxRunes || bytes+n > nameMaxBytes {
			s = s[:i]
			break
		}
		runes++
		bytes += n
	}
	s = strings.Trim(norm.NFC.String(s), "_")
	if s == "" {
		return "guest"
	}
	return s
}

// PassportImagePath is the gateway path, relative to the client namespace:
// <facility code>/<YYYYMMDD check-in>_<registration public_id>/<name>_<guest public_id[:8]>_<seq>.jpg
func PassportImagePath(facilityCode string, checkIn CivilDate, registrationPublicID, fullName, guestPublicID string, seq uint32) (string, error) {
	if !facilityCodeSegment.MatchString(facilityCode) || len(registrationPublicID) != 36 || len(guestPublicID) < 8 {
		return "", errors.New("passport image path: unexpected identifier format")
	}
	day := strings.ReplaceAll(checkIn.String(), "-", "")
	file := StorageName(fullName) + "_" + strings.ToLower(guestPublicID[:8]) + "_" + strconv.FormatUint(uint64(seq), 10) + ".jpg"
	return facilityCode + "/" + day + "_" + strings.ToLower(registrationPublicID) + "/" + file, nil
}
