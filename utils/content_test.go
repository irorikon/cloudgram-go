package utils

import (
	"strings"
	"testing"
)

func TestResolveContentType(t *testing.T) {
	cases := []struct {
		stored, name, want string
	}{
		{"", "movie.mp4", "video/mp4"},
		{"", "clip.webm", "video/webm"},
		{"", "sound.mp3", "audio/mpeg"},
		{"", "voice.ogg", "audio/ogg"},
		{"", "evil.html", "text/html; charset=utf-8"},
		{"", "evil.svg", "image/svg+xml"},
		{"", "note.txt", "text/plain; charset=utf-8"},
		{"", "unknown.bin", "application/octet-stream"},
		{"text/html", "whatever.txt", "text/html"},
		{"  image/png ; charset=utf-8", "x.bin", "image/png"},
		{"application/octet-stream", "photo.jpg", "image/jpeg"},
	}
	for _, tc := range cases {
		if got := ResolveContentType(tc.stored, tc.name); got != tc.want {
			t.Errorf("ResolveContentType(%q,%q)=%q, want %q", tc.stored, tc.name, got, tc.want)
		}
	}
}

func TestMustForceDownload(t *testing.T) {
	unsafe := []string{
		"text/html", "text/html; charset=utf-8", "application/xhtml+xml",
		"image/svg+xml", "text/xml", "application/xml",
		"application/rss+xml", "application/xhtml+xml; charset=utf-8",
		"text/javascript", "application/javascript", "application/x-javascript",
		"application/xml-dtd", "text/xsl",
	}
	for _, ct := range unsafe {
		if !MustForceDownload(ct) {
			t.Errorf("expected %q unsafe", ct)
		}
	}
	safe := []string{"", "text/plain", "image/png", "image/jpeg", "video/mp4", "audio/mpeg", "application/pdf", "application/zip", "application/octet-stream"}
	for _, ct := range safe {
		if MustForceDownload(ct) {
			t.Errorf("expected %q safe", ct)
		}
	}
}

func TestContentDisposition(t *testing.T) {
	plain := ContentDisposition("hello.txt", true)
	if !strings.HasPrefix(plain, `attachment; filename="hello.txt"`) {
		t.Fatalf("unexpected plain disposition: %q", plain)
	}
	inline := ContentDisposition("hello.txt", false)
	if !strings.HasPrefix(inline, `inline; filename="hello.txt"`) {
		t.Fatalf("unexpected inline disposition: %q", inline)
	}
	quoted := ContentDisposition(`a"b.txt`, true)
	if strings.Contains(quoted, `"a"b.txt"`) || !strings.Contains(quoted, `filename="a_b.txt"`) {
		t.Fatalf("quotes must be sanitized in ASCII filename: %q", quoted)
	}
	utf8 := ContentDisposition("报告.pdf", true)
	if !strings.Contains(utf8, "filename*=UTF-8''%E6%8A%A5%E5%91%8A.pdf") {
		t.Fatalf("expected UTF-8 filename parameter: %q", utf8)
	}
	// 控制字符/换行不得进入响应头
	dirty := ContentDisposition("bad\r\nname.txt", true)
	if strings.ContainsAny(dirty, "\r\n") {
		t.Fatalf("disposition must not contain CRLF: %q", dirty)
	}
}
