package file

import (
	"testing"

	"github.com/irorikon/cloudgram-go/model"
)

func TestResolveContentType(t *testing.T) {
	cases := []struct {
		name     string
		mimeType string
		fileName string
		want     string
	}{
		{"已有视频类型直接使用", "video/mp4", "a.mp4", "video/mp4"},
		{"带参数的类型去掉参数", "video/webm; codecs=vp9", "a.webm", "video/webm"},
		{"通用二进制按扩展名推断 mp4", "application/octet-stream", "movie.mp4", "video/mp4"},
		{"空类型按扩展名推断大写的扩展名", "", "MOVIE.MKV", "video/x-matroska"},
		{"空类型按扩展名推断音频", "", "song.mp3", "audio/mpeg"},
		{"空类型按扩展名推断图片", "", "cover.png", "image/png"},
		{"空类型按扩展名推断 Word 文档", "", "report.docx", "application/vnd.openxmlformats-officedocument.wordprocessingml.document"},
		{"空类型按扩展名推断电子表格", "", "data.xlsx", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"},
		{"空类型按扩展名推断演示文稿", "", "slides.pptx", "application/vnd.openxmlformats-officedocument.presentationml.presentation"},
		{"空类型按扩展名推断 EPUB", "", "book.epub", "application/epub+zip"},
		{"空类型按扩展名推断字体", "", "font.woff2", "font/woff2"},
		{"空类型按扩展名推断压缩包", "", "archive.zip", "application/zip"},
		{"空类型按扩展名推断字幕", "", "movie.vtt", "text/vtt"},
		{"未知扩展名保持二进制", "application/octet-stream", "data.bin", "application/octet-stream"},
		{"无扩展名保持二进制", "", "README", "application/octet-stream"},
		{"已有非通用类型不被扩展名覆盖", "text/plain", "a.mp4", "text/plain"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := resolveContentType(tc.mimeType, tc.fileName); got != tc.want {
				t.Fatalf("resolveContentType(%q, %q) = %q, want %q", tc.mimeType, tc.fileName, got, tc.want)
			}
		})
	}
}

func TestParseRange(t *testing.T) {
	const size = int64(100)

	cases := []struct {
		name      string
		header    string
		wantStart int64
		wantEnd   int64
		wantOk    bool
	}{
		{"无 Range 返回完整区间", "", 0, 99, true},
		{"省略结束位置表示到末尾", "bytes=10-", 10, 99, true},
		{"带结束位置的区间", "bytes=10-19", 10, 19, true},
		{"多个区间只取第一个", "bytes=0-9, 20-29", 0, 9, true},
		{"后缀区间取末尾 N 字节", "bytes=-10", 90, 99, true},
		{"后缀大于文件大小取完整文件", "bytes=-1000", 0, 99, true},
		{"结束位置超出文件大小被截断", "bytes=90-999", 90, 99, true},
		{"起始位置越界返回失败", "bytes=100-", 0, 0, false},
		{"结束位置小于起始位置返回失败", "bytes=20-10", 0, 0, false},
		{"非法头部返回失败", "bytes=abc", 0, 0, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			start, end, ok := parseRange(tc.header, size)
			if ok != tc.wantOk || (ok && (start != tc.wantStart || end != tc.wantEnd)) {
				t.Fatalf("parseRange(%q, %d) = (%d, %d, %v), want (%d, %d, %v)",
					tc.header, size, start, end, ok, tc.wantStart, tc.wantEnd, tc.wantOk)
			}
		})
	}

	// 0 字节文件即使没有 Range 也返回空区间
	if start, end, ok := parseRange("", 0); !ok || start != 0 || end != -1 {
		t.Fatalf("parseRange(\"\", 0) = (%d, %d, %v), want (0, -1, true)", start, end, ok)
	}
}

func TestResolveChunkSpans(t *testing.T) {
	chunks := []*model.FileChunk{
		{ChunkIndex: 0, ChunkSize: 100},
		{ChunkIndex: 1, ChunkSize: 100},
		{ChunkIndex: 2, ChunkSize: 50},
	}
	const total = int64(250)

	cases := []struct {
		name  string
		start int64
		end   int64
		want  []chunkSpan
	}{
		{
			name:  "整个文件",
			start: 0,
			end:   total - 1,
			want: []chunkSpan{
				{index: 0, readStart: 0, readLen: 100},
				{index: 1, readStart: 0, readLen: 100},
				{index: 2, readStart: 0, readLen: 50},
			},
		},
		{
			name:  "单个分片内区间",
			start: 10,
			end:   19,
			want:  []chunkSpan{{index: 0, readStart: 10, readLen: 10}},
		},
		{
			name:  "跨分片区间",
			start: 90,
			end:   109,
			want: []chunkSpan{
				{index: 0, readStart: 90, readLen: 10},
				{index: 1, readStart: 0, readLen: 10},
			},
		},
		{
			name:  "末尾分片尾部偏移",
			start: 240,
			end:   249,
			want:  []chunkSpan{{index: 2, readStart: 40, readLen: 10}},
		},
		{
			name:  "空区间不产生分段",
			start: 10,
			end:   9,
			want:  nil,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := resolveChunkSpans(chunks, tc.start, tc.end)
			if len(got) != len(tc.want) {
				t.Fatalf("resolveChunkSpans(%d, %d) returned %d spans, want %d: %+v", tc.start, tc.end, len(got), len(tc.want), got)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Fatalf("resolveChunkSpans(%d, %d)[%d] = %+v, want %+v", tc.start, tc.end, i, got[i], tc.want[i])
				}
			}
		})
	}
}

func TestMustForceDownload(t *testing.T) {
	cases := []struct {
		name        string
		contentType string
		want        bool
	}{
		{"HTML 文档强制下载", "text/html", true},
		{"HTML 带参数", "text/html; charset=utf-8", true},
		{"类型大小写不敏感", "TEXT/HTML", true},
		{"XHTML 强制下载", "application/xhtml+xml", true},
		{"SVG 强制下载", "image/svg+xml", true},
		{"XML 强制下载", "text/xml", true},
		{"application/xml 强制下载", "application/xml", true},
		{"+xml 后缀强制下载", "application/rss+xml", true},
		{"JavaScript 强制下载", "application/javascript", true},
		{"text/javascript 强制下载", "text/javascript", true},
		{"视频可以内联播放", "video/mp4", false},
		{"图片可以内联预览", "image/png", false},
		{"PDF 可以内联预览", "application/pdf", false},
		{"纯文本可以内联预览", "text/plain", false},
		{"二进制文件不强制下载", "application/octet-stream", false},
		{"空类型不强制下载", "", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := mustForceDownload(tc.contentType); got != tc.want {
				t.Fatalf("mustForceDownload(%q) = %v, want %v", tc.contentType, got, tc.want)
			}
		})
	}
}
