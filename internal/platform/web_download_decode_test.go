package platform

import (
	"bytes"
	"encoding/base64"
	"strings"
	"testing"
)

func TestDecodeDownloadFileNameHandlesChineseEncodings(t *testing.T) {
	// GBK bytes for "项目周报.pdf".
	gbkBytes := []byte{0xCF, 0xEE, 0xC4, 0xBF, 0xD6, 0xDC, 0xB1, 0xA8, '.', 'p', 'd', 'f'}
	stubDecoder := func(raw []byte, charset string) (string, bool) {
		switch strings.ToLower(strings.TrimSpace(charset)) {
		case "gbk", "gb2312", "gb18030":
			if bytes.Equal(raw, gbkBytes) {
				return "项目周报.pdf", true
			}
			// Simulate a real GB18030 codec that would decode any 2-byte lead+ASCII sequence
			// if the caller mistakenly fed Latin-1 text like "résumé.pdf" to it.
			if bytes.Contains(raw, []byte{0xE9, 's'}) {
				return "r閟um.pdf", true
			}
		}
		return "", false
	}

	// Simulate HTTP stacks that decode raw header bytes as ISO-8859-1.
	toLatin1 := func(raw []byte) string {
		runes := make([]rune, len(raw))
		for i, b := range raw {
			runes[i] = rune(b)
		}
		return string(runes)
	}

	utf8Mojibake := toLatin1([]byte("项目周报.pdf"))
	gbkMojibake := toLatin1(gbkBytes)
	rfc2047GBK := "=?GBK?B?" + base64.StdEncoding.EncodeToString(gbkBytes) + "?="
	rfc2047UTF8 := "=?UTF-8?B?" + base64.StdEncoding.EncodeToString([]byte("项目周报.pdf")) + "?="

	cases := []struct {
		name        string
		disposition string
		suggested   string
		address     string
		want        string
	}{
		{
			name:        "RFC 5987 UTF-8 filename*",
			disposition: `attachment; filename="fallback.pdf"; filename*=UTF-8''%E9%A1%B9%E7%9B%AE%E5%91%A8%E6%8A%A5.pdf`,
			suggested:   "fallback.pdf",
			want:        "项目周报.pdf",
		},
		{
			name:        "RFC 5987 GBK filename*",
			disposition: `attachment; filename*=GBK''%CF%EE%C4%BF%D6%DC%B1%A8.pdf`,
			want:        "项目周报.pdf",
		},
		{
			name:        "Latin-1 mojibake of UTF-8 in header",
			disposition: `attachment; filename="` + utf8Mojibake + `"`,
			suggested:   utf8Mojibake,
			want:        "项目周报.pdf",
		},
		{
			name:        "Latin-1 mojibake of GBK in header",
			disposition: `attachment; filename="` + gbkMojibake + `"`,
			suggested:   gbkMojibake,
			want:        "项目周报.pdf",
		},
		{
			name:        "RFC 2047 GBK encoded word",
			disposition: `attachment; filename="` + rfc2047GBK + `"`,
			want:        "项目周报.pdf",
		},
		{
			name:        "RFC 2047 UTF-8 encoded word",
			disposition: `attachment; filename="` + rfc2047UTF8 + `"`,
			want:        "项目周报.pdf",
		},
		{
			name:        "Percent-encoded UTF-8 filename in header",
			disposition: `attachment; filename="%E9%A1%B9%E7%9B%AE%E5%91%A8%E6%8A%A5.pdf"`,
			want:        "项目周报.pdf",
		},
		{
			name:        "Percent-encoded GBK filename in header",
			disposition: `attachment; filename="%CF%EE%C4%BF%D6%DC%B1%A8.pdf"`,
			want:        "项目周报.pdf",
		},
		{
			name:        "Literal ASCII percent escape in header stays intact",
			disposition: `attachment; filename="100%25.txt"`,
			want:        "100%25.txt",
		},
		{
			name:        "Legitimate Latin-1 filename in header is not turned into CJK",
			disposition: `attachment; filename="résumé.pdf"`,
			want:        "résumé.pdf",
		},
		{
			name:      "Engine-provided suggested name is not percent-decoded",
			suggested: "100%25.txt",
			want:      "100%25.txt",
		},
		{
			name:      "Engine-provided Latin-1 suggested name is preserved untouched",
			suggested: "café résumé.pdf",
			want:      "café résumé.pdf",
		},
		{
			name:      "Already valid UTF-8 Chinese suggested filename",
			suggested: "项目周报.pdf",
			want:      "项目周报.pdf",
		},
		{
			name:      "Literal percent sign in valid suggested filename",
			suggested: "完成率100%.pdf",
			want:      "完成率100%.pdf",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := DecodeDownloadFileName(tc.disposition, tc.suggested, tc.address, stubDecoder); got != tc.want {
				t.Fatalf("DecodeDownloadFileName(%q, %q) = %q, want %q", tc.disposition, tc.suggested, got, tc.want)
			}
		})
	}
}

func FuzzDecodeDownloadFileName(f *testing.F) {
	f.Add(`attachment; filename="report.pdf"`, "report.pdf", "https://example.com/report.pdf")
	f.Add(`attachment; filename*=UTF-8''%E9%A1%B9%E7%9B%AE.pdf`, "fallback.pdf", "https://example.com/a")
	f.Add(`attachment; filename="=?UTF-8?B?5rWL6K+VLnBkZg==?="`, "", "")
	f.Add(`attachment; filename="../../etc/passwd"`, "../evil", "https://example.com/../../a")
	f.Add(`attachment; filename="CON.txt"`, "NUL", "")
	f.Add("", "100%25.txt", "https://example.com/100%25.txt")
	f.Add("", "", "")

	f.Fuzz(func(t *testing.T, disposition, suggested, address string) {
		got := DecodeDownloadFileName(disposition, suggested, address, nil)
		if got == "" {
			t.Fatal("DecodeDownloadFileName returned empty name")
		}
		if got == "." || got == ".." {
			t.Fatalf("DecodeDownloadFileName returned %q", got)
		}
		if strings.ContainsAny(got, `/\`) {
			t.Fatalf("DecodeDownloadFileName returned path separator in %q", got)
		}
		if strings.HasPrefix(got, ".") || strings.HasSuffix(got, ".") ||
			strings.HasPrefix(got, " ") || strings.HasSuffix(got, " ") {
			t.Fatalf("DecodeDownloadFileName left leading/trailing dot or space in %q", got)
		}
		for _, r := range got {
			if r < ' ' || r == 0x7f {
				t.Fatalf("DecodeDownloadFileName left control character %U in %q", r, got)
			}
		}
	})
}

func BenchmarkDecodeDownloadFileName(b *testing.B) {
	b.Run("suggested_only", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			_ = DecodeDownloadFileName("", "quarterly-report.pdf", "https://example.com/files/quarterly-report.pdf", nil)
		}
	})
	b.Run("ascii_content_disposition", func(b *testing.B) {
		b.ReportAllocs()
		header := `attachment; filename="quarterly-report.pdf"`
		for b.Loop() {
			_ = DecodeDownloadFileName(header, "quarterly-report.pdf", "https://example.com/download", nil)
		}
	})
	b.Run("rfc5987_utf8", func(b *testing.B) {
		b.ReportAllocs()
		header := `attachment; filename="fallback.pdf"; filename*=UTF-8''%E9%A1%B9%E7%9B%AE%E5%91%A8%E6%8A%A5.pdf`
		for b.Loop() {
			_ = DecodeDownloadFileName(header, "fallback.pdf", "https://example.com/download", nil)
		}
	})
}
