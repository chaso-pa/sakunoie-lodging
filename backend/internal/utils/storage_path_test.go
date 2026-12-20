package utils

import (
	"strings"
	"testing"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

func TestStorageName(t *testing.T) {
	cases := map[string]string{
		"Taro Yamada":            "Taro_Yamada",
		"  Taro \t  Yamada  ":    "Taro_Yamada",
		"山田　太郎":                  "山田_太郎",
		"김 민준":                   "김_민준",
		"王 小明":                   "王_小明",
		`a/b\c:d*e?f"g<h>i|j.k`:  "abcdefghijk",
		"evil‮gpj.exe":           "evilgpjexe",
		"ctl\x00\x1f\u0085x":     "ctl_x", // NEL (U+0085) is whitespace
		"":                       "guest",
		" . ":                    "guest",
		"José":                  "José",
		strings.Repeat("Ab", 30): strings.Repeat("Ab", 20),
		strings.Repeat("山", 30):  strings.Repeat("山", 20),
	}
	for in, want := range cases {
		if got := StorageName(in); got != want {
			t.Errorf("StorageName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestStorageNameLimits(t *testing.T) {
	for _, in := range []string{strings.Repeat("😀", 50), strings.Repeat("a b ", 40), strings.Repeat("é", 50)} {
		got := StorageName(in)
		if len(got) > nameMaxBytes || utf8.RuneCountInString(got) > nameMaxRunes || !norm.NFC.IsNormalString(got) {
			t.Errorf("StorageName(%q) = %q exceeds limits or is not NFC", in, got)
		}
		if strings.HasPrefix(got, "_") || strings.HasSuffix(got, "_") {
			t.Errorf("StorageName(%q) = %q has edge underscore", in, got)
		}
	}
}

func TestPassportImagePath(t *testing.T) {
	d, _ := ParseCivilDate("2026-12-24")
	got, err := PassportImagePath("saku-no-ie", d, "0B1F6C2E-0000-4000-8000-00000000A91D", "Yamada Taro", "7C2A1234-0000-4000-8000-000000000001", 2)
	if err != nil {
		t.Fatal(err)
	}
	want := "saku-no-ie/20261224_0b1f6c2e-0000-4000-8000-00000000a91d/Yamada_Taro_7c2a1234_2.jpg"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	for _, seg := range strings.Split(got, "/") {
		if len(seg) > 120 {
			t.Fatalf("segment too long: %q", seg)
		}
	}
	long, err := PassportImagePath("saku-no-ie", d, "0b1f6c2e-0000-4000-8000-00000000a91d", strings.Repeat("😀", 50), "7c2a1234-0000-4000-8000-000000000001", 4294967295)
	if err != nil {
		t.Fatal(err)
	}
	for _, seg := range strings.Split(long, "/") {
		if len(seg) > 120 {
			t.Fatalf("segment too long: %d bytes", len(seg))
		}
	}
	for _, code := range []string{"../x", "Saku", "", "a/b"} {
		if _, err := PassportImagePath(code, d, "0b1f6c2e-0000-4000-8000-00000000a91d", "x", "7c2a1234-0000-4000-8000-000000000001", 1); err == nil {
			t.Errorf("facility code %q accepted", code)
		}
	}
}
