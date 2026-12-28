package file

import (
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/irorikon/cloudgram-go/config"
	"github.com/irorikon/cloudgram-go/logger"
	"github.com/irorikon/cloudgram-go/model"
	"github.com/irorikon/cloudgram-go/model/response"
)

// Stream 以流方式输出文件内容
// 支持 Range 请求（浏览器内预览、音视频拖动、断点续传），?download=1 时以附件形式下载
func (f *FileApi) Stream(c *gin.Context) {
	startedAt := time.Now()
	diag := c.Query("_diag")
	defer func() {
		logger.SysLogF("stream %s %s range=%q status=%d size=%d cost=%s ua=%q diag=%q",
			c.Request.Method, c.Param("file_id"), c.GetHeader("Range"),
			c.Writer.Status(), c.Writer.Size(), time.Since(startedAt).Round(time.Millisecond),
			c.GetHeader("User-Agent"), diag)
	}()

	fileID, ok := f.parseUUID(c, c.Param("file_id"), "file_id")
	if !ok {
		return
	}

	file, err := fileService.GetFileInfo(fileID)
	if err != nil {
		response.FailWithMessage("file not found", c)
		return
	}
	if file.IsDir {
		response.FailWithMessage("cannot stream a directory", c)
		return
	}

	f.streamFile(c, file)
}

// streamFile 输出文件内容：支持 Range 请求（浏览器内预览、音视频拖动、断点续传），?download=1 时以附件形式下载
func (f *FileApi) streamFile(c *gin.Context, file *model.File) {
	chunks, err := fileChunkService.GetFileChunksByFileIDs([]uuid.UUID{file.ID})
	if err != nil {
		response.FailWithMessage("failed to get file chunks", c)
		return
	}
	if len(chunks) == 0 {
		response.FailWithMessage("file has no chunks", c)
		return
	}

	// 分片按 chunk_index ASC 返回，累加得到文件实际大小
	var totalSize int64
	for _, chunk := range chunks {
		totalSize += int64(chunk.ChunkSize)
	}

	rangeHeader := c.GetHeader("Range")
	start, end, ok := parseRange(rangeHeader, totalSize)
	if !ok {
		c.Header("Content-Range", fmt.Sprintf("bytes */%d", totalSize))
		c.Status(http.StatusRequestedRangeNotSatisfiable)
		return
	}
	length := end - start + 1
	if length < 0 {
		length = 0
	}

	contentType := resolveContentType(file.MimeType, file.Name)
	// 浏览器会内联执行文档/脚本类内容（HTML、SVG、XML 等）：即使在同源下通过新标签页打开也可能执行脚本，
	// 这类文件一律强制以附件下载，避免存储型 XSS 借同源身份读取登录令牌或调用管理接口
	forceDownload := mustForceDownload(contentType)
	download := c.Query("download") != "" || forceDownload

	// 把请求区间拆成每个分片内的连续区间
	spans := resolveChunkSpans(chunks, start, end)

	// 先建立第一个分片的读取流：Telegram 侧失败时还能返回明确的错误响应，
	// 而不是发完 206 响应头后直接断开连接（浏览器只能看到笼统的播放失败）
	var firstReader io.ReadCloser
	if c.Request.Method != http.MethodHead && length > 0 && len(spans) > 0 {
		span := spans[0]
		reader, err := telegramService.DownloadTelegramFileStream(c.Request.Context(), config.TeleBot, chunks[span.index].TelegramFileID, span.readStart, span.readLen)
		if err != nil {
			logger.SysErrorF("stream file %s failed at chunk %d: %v", file.ID, chunks[span.index].ChunkIndex, err)
			c.JSON(http.StatusBadGateway, response.Response{
				Code:    response.Error,
				Message: "读取文件内容失败，请稍后重试",
			})
			return
		}
		firstReader = reader
	}

	status := http.StatusOK
	if rangeHeader != "" {
		status = http.StatusPartialContent
		c.Header("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, totalSize))
	}
	c.Header("Content-Type", contentType)
	c.Header("Content-Length", strconv.FormatInt(length, 10))
	c.Header("Accept-Ranges", "bytes")
	c.Header("Content-Disposition", contentDisposition(file.Name, download))
	// 禁止浏览器按内容嗅探改变类型；强制下载的类型额外加 sandbox CSP 兜底
	c.Header("X-Content-Type-Options", "nosniff")
	if forceDownload {
		c.Header("Content-Security-Policy", "default-src 'none'; sandbox")
	}
	c.Status(status)

	if c.Request.Method == http.MethodHead || length == 0 {
		if firstReader != nil {
			_ = firstReader.Close()
		}
		return
	}

	// 立即发送响应头，避免第一个分片取数据较慢时浏览器只能干等
	flusher, _ := c.Writer.(http.Flusher)
	if flusher != nil {
		flusher.Flush()
	}

	for i, span := range spans {
		reader := firstReader
		if i > 0 {
			var err error
			reader, err = telegramService.DownloadTelegramFileStream(c.Request.Context(), config.TeleBot, chunks[span.index].TelegramFileID, span.readStart, span.readLen)
			if err != nil {
				logger.SysErrorF("stream file %s failed at chunk %d: %v", file.ID, chunks[span.index].ChunkIndex, err)
				c.Abort()
				return
			}
		}

		_, copyErr := io.CopyN(c.Writer, reader, span.readLen)
		_ = reader.Close()
		if copyErr != nil {
			if c.Request.Context().Err() != nil {
				// 浏览器切换 Range 请求（例如 moov 在文件末尾的 mp4 会先探测再跳到末尾）时会主动断开旧连接，
				// 这种情况属于正常现象，不按错误记录
				logger.SysLogF("stream file %s chunk %d aborted by client: %v", file.ID, chunks[span.index].ChunkIndex, copyErr)
				c.Abort()
				return
			}
			logger.SysErrorF("stream file %s failed at chunk %d: %v", file.ID, chunks[span.index].ChunkIndex, copyErr)
			c.Abort()
			return
		}
		if flusher != nil {
			flusher.Flush()
		}
	}
}

type chunkSpan struct {
	index     int
	readStart int64
	readLen   int64
}

// resolveChunkSpans 计算请求字节区间在各分片内对应的读取区间
func resolveChunkSpans(chunks []*model.FileChunk, start, end int64) []chunkSpan {
	var spans []chunkSpan
	var chunkOffset int64
	for i, chunk := range chunks {
		chunkStart := chunkOffset
		chunkEnd := chunkOffset + int64(chunk.ChunkSize) - 1
		chunkOffset += int64(chunk.ChunkSize)
		if chunkEnd < start || chunkStart > end {
			continue
		}
		readStart := max(start, chunkStart) - chunkStart
		readEnd := min(end, chunkEnd) - chunkStart
		if readEnd < readStart {
			continue
		}
		spans = append(spans, chunkSpan{index: i, readStart: readStart, readLen: readEnd - readStart + 1})
	}
	return spans
}

// streamMimeByExt 常见可预览类型的扩展名兜底。
// 精简镜像（如 alpine）没有 /etc/mime.types，mime.TypeByExtension 对 mp4/mkv 等会返回空。
var streamMimeByExt = map[string]string{
	".mp4":  "video/mp4",
	".m4v":  "video/x-m4v",
	".mov":  "video/quicktime",
	".webm": "video/webm",
	".mkv":  "video/x-matroska",
	".avi":  "video/x-msvideo",
	".ts":   "video/mp2t",
	".flv":  "video/x-flv",
	".mp3":  "audio/mpeg",
	".wav":  "audio/wav",
	".flac": "audio/flac",
	".aac":  "audio/aac",
	".m4a":  "audio/mp4",
	".ogg":  "audio/ogg",
	".opus": "audio/ogg",
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".png":  "image/png",
	".gif":  "image/gif",
	".webp": "image/webp",
	".bmp":  "image/bmp",
	".svg":  "image/svg+xml",
	".avif": "image/avif",
	".ico":  "image/x-icon",
	".pdf":  "application/pdf",
}

// resolveContentType 计算响应的 Content-Type。
// 数据库里记录的类型为空或通用二进制（上传时浏览器未提供 file.type）时，按扩展名兜底推断，
// 否则浏览器无法用 <video>/<audio> 播放。
func resolveContentType(mimeType, fileName string) string {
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
}

// mustForceDownload 判断响应类型是否必须强制作为附件下载：
// HTML / SVG / XML（含 +xml、+html 后缀）与脚本类型若内联返回，可能在本站源下执行脚本
func mustForceDownload(contentType string) bool {
	mediaType := strings.ToLower(strings.TrimSpace(strings.Split(contentType, ";")[0]))
	if mediaType == "" {
		return false
	}
	if inlineUnsafeContentTypes[mediaType] {
		return true
	}
	return strings.HasSuffix(mediaType, "+xml") || strings.HasSuffix(mediaType, "+html")
}

// parseRange 解析 Range 请求头（仅处理单个区间），返回起止字节位置（闭区间）
func parseRange(rangeHeader string, size int64) (int64, int64, bool) {
	rangeHeader = strings.TrimSpace(rangeHeader)
	if rangeHeader == "" || !strings.HasPrefix(rangeHeader, "bytes=") {
		return 0, size - 1, true
	}
	if size == 0 {
		return 0, -1, true
	}

	// 多个区间时只取第一个
	spec := strings.TrimSpace(strings.Split(strings.TrimPrefix(rangeHeader, "bytes="), ",")[0])
	parts := strings.SplitN(spec, "-", 2)
	if len(parts) != 2 {
		return 0, 0, false
	}
	startStr, endStr := strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1])

	var start, end int64 = 0, size - 1
	if startStr == "" {
		// 后缀范围：bytes=-N 表示最后 N 个字节
		suffix, err := strconv.ParseInt(endStr, 10, 64)
		if err != nil || suffix <= 0 {
			return 0, 0, false
		}
		if suffix > size {
			suffix = size
		}
		start = size - suffix
	} else {
		parsedStart, err := strconv.ParseInt(startStr, 10, 64)
		if err != nil || parsedStart < 0 || parsedStart >= size {
			return 0, 0, false
		}
		start = parsedStart
		if endStr != "" {
			parsedEnd, err := strconv.ParseInt(endStr, 10, 64)
			if err != nil || parsedEnd < start {
				return 0, 0, false
			}
			end = parsedEnd
		}
	}
	if end >= size {
		end = size - 1
	}
	return start, end, true
}

// contentDisposition 生成兼容中文文件名的 Content-Disposition 响应头
func contentDisposition(name string, download bool) string {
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
