package utils

import (
	"fmt"
	"mime"
	"net/url"
	"path"
	"strings"
)

// streamMimeByExt 常见媒体类型的扩展名映射。
// mime.TypeByExtension 的结果依赖运行环境的 MIME 数据库，这里对音视频等类型显式兜底。
var streamMimeByExt = map[string]string{
	".mp4":   "video/mp4",
	".m4v":   "video/x-m4v",
	".mov":   "video/quicktime",
	".webm":  "video/webm",
	".mkv":   "video/x-matroska",
	".avi":   "video/x-msvideo",
	".ogv":   "video/ogg",
	".ts":    "video/mp2t",
	".m2ts":  "video/mp2t",
	".flv":   "video/x-flv",
	".mp3":   "audio/mpeg",
	".wav":   "audio/wav",
	".flac":  "audio/flac",
	".aac":   "audio/aac",
	".m4a":   "audio/mp4",
	".ogg":   "audio/ogg",
	".opus":  "audio/ogg",
	".jpg":   "image/jpeg",
	".jpeg":  "image/jpeg",
	".png":   "image/png",
	".gif":   "image/gif",
	".webp":  "image/webp",
	".bmp":   "image/bmp",
	".svg":   "image/svg+xml",
	".avif":  "image/avif",
	".ico":   "image/x-icon",
	".pdf":   "application/pdf",
	".doc":   "application/msword",
	".docx":  "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
	".docm":  "application/vnd.ms-word.document.macroEnabled.12",
	".xls":   "application/vnd.ms-excel",
	".xlsx":  "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
	".xlsm":  "application/vnd.ms-excel.sheet.macroEnabled.12",
	".xlsb":  "application/vnd.ms-excel.sheet.binary.macroEnabled.12",
	".ods":   "application/vnd.oasis.opendocument.spreadsheet",
	".ppt":   "application/vnd.ms-powerpoint",
	".pptx":  "application/vnd.openxmlformats-officedocument.presentationml.presentation",
	".pptm":  "application/vnd.ms-powerpoint.presentation.macroEnabled.12",
	".epub":  "application/epub+zip",
	".zip":   "application/zip",
	".rar":   "application/vnd.rar",
	".7z":    "application/x-7z-compressed",
	".tar":   "application/x-tar",
	".gz":    "application/gzip",
	".tgz":   "application/gzip",
	".bz2":   "application/x-bzip2",
	".xz":    "application/x-xz",
	".json":  "application/json",
	".md":    "text/markdown",
	".csv":   "text/csv",
	".tsv":   "text/tab-separated-values",
	".srt":   "application/x-subrip",
	".vtt":   "text/vtt",
	".ass":   "text/x-ssa",
	".ssa":   "text/x-ssa",
	".lrc":   "text/plain",
	".ttf":   "font/ttf",
	".otf":   "font/otf",
	".woff":  "font/woff",
	".woff2": "font/woff2",
}

// ResolveContentType 计算响应的 Content-Type。
// 数据库里记录的类型为空或通用二进制（上传时浏览器未提供 file.type）时，按扩展名兜底推断，
// 否则浏览器无法用 <video>/<audio> 播放。
func ResolveContentType(mimeType, fileName string) string {
	contentType := strings.TrimSpace(strings.Split(mimeType, ";")[0])
	lower := strings.ToLower(contentType)
	if lower == "" || lower == "application/octet-stream" || lower == "binary/octet-stream" {
		ext := strings.ToLower(path.Ext(fileName))
		if byExt, ok := streamMimeByExt[ext]; ok {
			return byExt
		}
		if byExt := mime.TypeByExtension(ext); byExt != "" {
			return byExt
		}
		return "application/octet-stream"
	}
	return contentType
}

// inlineUnsafeContentTypes 会被浏览器当作可执行文档内联渲染的类型（可能执行脚本）
var inlineUnsafeContentTypes = map[string]bool{
	"text/html":                true,
	"application/xhtml+xml":    true,
	"image/svg+xml":            true,
	"text/xml":                 true,
	"application/xml":          true,
	"application/javascript":   true,
	"text/javascript":          true,
	"application/x-javascript": true,
	"application/ecmascript":   true,
	"text/ecmascript":          true,
	"application/xml-dtd":      true,
	"text/xsl":                 true,
}

// MustForceDownload 判断响应类型是否必须强制作为附件下载：
// HTML / SVG / XML（含 +xml、+html 后缀）与脚本类型若内联返回，可能在本站源下执行脚本
func MustForceDownload(contentType string) bool {
	mediaType := strings.ToLower(strings.TrimSpace(strings.Split(contentType, ";")[0]))
	if mediaType == "" {
		return false
	}
	if inlineUnsafeContentTypes[mediaType] {
		return true
	}
	return strings.HasSuffix(mediaType, "+xml") || strings.HasSuffix(mediaType, "+html")
}

// ContentDisposition 生成兼容中文文件名的 Content-Disposition 响应头
func ContentDisposition(name string, download bool) string {
	disposition := "inline"
	if download {
		disposition = "attachment"
	}
	asciiName := strings.Map(func(r rune) rune {
		if r < 32 || r > 126 || r == '"' || r == '\\' {
			return '_'
		}
		return r
	}, name)
	return fmt.Sprintf("%s; filename=\"%s\"; filename*=UTF-8''%s", disposition, asciiName, url.PathEscape(name))
}
