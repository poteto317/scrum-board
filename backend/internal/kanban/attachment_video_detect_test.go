package kanban

import (
	"bytes"
	"testing"
)

func ebmlWithWebmAt(total, at int) []byte {
	out := bytes.Repeat([]byte{0x01}, total)
	copy(out, []byte{0x1a, 0x45, 0xdf, 0xa3})
	copy(out[at:], "webm")
	return out
}

func TestDetectAttachmentMIMEVideoBoundaries(t *testing.T) {
	shifted := mp4Bytes(32)
	shifted = append([]byte{0}, shifted...) // "ftyp" at 5..9, not 4..8
	cases := []struct {
		name string
		in   []byte
		want string
	}{
		{"hevc is not a video brand we accept", videoFtyp("hevc", 32), ""},
		{"hevx", videoFtyp("hevx", 32), ""},
		{"heim", videoFtyp("heim", 32), ""},
		{"heis", videoFtyp("heis", 32), ""},
		{"heic stays rejected", videoFtyp("heic", 32), ""},
		{"exactly 12 bytes is enough", mp4Bytes(32)[:12], "video/mp4"},
		{"11 bytes", mp4Bytes(32)[:11], ""},
		{"4 bytes", mp4Bytes(32)[:4], ""},
		{"empty", nil, ""},
		{"ftyp one byte late", shifted, ""},
		{"ftyp one byte early", append([]byte("ftyp"), mp4Bytes(32)[8:]...), ""},
		{"webm as the last 4 bytes of the 64-byte window", ebmlWithWebmAt(200, 64), "video/webm"},
		{"webm straddles the end of the window", ebmlWithWebmAt(200, 65), ""},
		{"webm right after the window", ebmlWithWebmAt(200, 68), ""},
		{"webm at the first byte after the magic", ebmlWithWebmAt(200, 4), "video/webm"},
		{"EBML header shorter than the window", ebmlWithWebmAt(8, 4), "video/webm"},
		{"EBML magic only", []byte{0x1a, 0x45, 0xdf, 0xa3}, ""},
	}
	for _, tc := range cases {
		if got := detectAttachmentMIME(tc.in); got != tc.want {
			t.Errorf("%s: got %q want %q", tc.name, got, tc.want)
		}
	}
}

func TestDetectFtypMIMEBrands(t *testing.T) {
	for brand, want := range map[string]string{
		"qt  ": "video/quicktime", "isom": "video/mp4", "mp42": "video/mp4",
		"hevc": "", "hevx": "", "heim": "", "heis": "", "heic": "", "heix": "", "avif": "", "avis": "",
		"mif2": "", "avci": "", "avcs": "", "hevm": "", "hevs": "", "jp2 ": "", "jpx ": "", "jpm ": "",
		"mjp2": "video/mp4",
	} {
		if got := detectFtypMIME([]byte(brand)); got != want {
			t.Errorf("%q: got %q want %q", brand, got, want)
		}
	}
}

func TestValidateAttachmentMIMEDeclaredVersusContent(t *testing.T) {
	for _, c := range []struct {
		name     string
		declared string
		data     []byte
	}{
		{"declared webm, content mp4", "video/webm", mp4Bytes(64)},
		{"declared quicktime, content mp4", "video/quicktime", mp4Bytes(64)},
		{"declared mp4, content webm", "video/mp4", webmBytes(64)},
		{"declared mp4, content hevc brand", "video/mp4", videoFtyp("hevc", 64)},
		{"declared mp4, 11 bytes", "video/mp4", mp4Bytes(32)[:11]},
	} {
		if err := validateAttachmentMIME(c.declared, c.data); err == nil {
			t.Errorf("%s: accepted", c.name)
		}
		if err := validateProjectAIChatImageMIME(c.declared, c.data); err == nil {
			t.Errorf("%s (chat): accepted", c.name)
		}
	}
}
