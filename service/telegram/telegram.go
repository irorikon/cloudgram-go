package telegram

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/mymmrac/telego"
	tu "github.com/mymmrac/telego/telegoutil"
)

type TelegramBotService struct{}

var UserTelegramBotApp = new(TelegramBotService)

// errBotNotInitialized 未配置 Telegram Bot（配置文件未填写 telegram.bot_token）时返回的错误
var errBotNotInitialized = errors.New("bot is not initialized")

// ensureBot 校验 Telegram Bot 是否已初始化，避免未配置 token 时空指针崩溃
func ensureBot(bot *telego.Bot) error {
	if bot == nil {
		return errBotNotInitialized
	}
	return nil
}

// UploadFileToTelegram 上传文件到 Telegram
// ctx: 上下文
// chatID: 目标聊天 ID
// fileStream: 文件流
// fileName: 文件名
// isChunked: 是否为分块文件（当前未使用，保留扩展性）
func (t *TelegramBotService) UploadFileToTelegram(
	ctx context.Context,
	bot *telego.Bot,
	chatID int64,
	fileStream io.Reader,
	fileName string,
) (*telego.Message, error) {

	// 参数校验
	if err := ensureBot(bot); err != nil {
		return nil, err
	}
	if chatID == 0 {
		return nil, errors.New("chatID is required")
	}
	if fileStream == nil {
		return nil, errors.New("fileStream is required")
	}
	if strings.TrimSpace(fileName) == "" {
		return nil, errors.New("fileName is required")
	}

	// Telegram Bot API 文件大小限制
	const maxSize = 20 * 1024 * 1024 // 20MB

	// 使用 io.LimitReader 限制读取大小
	// 创建带大小检查的 Reader
	sizeCheckingReader := &sizeCheckingReader{
		reader:    fileStream,
		maxSize:   maxSize,
		totalRead: 0,
	}

	// 使用 telegoutil 工具包的正确方式上传文件
	params := tu.Document(
		tu.ID(chatID),
		tu.FileFromReader(sizeCheckingReader, fileName),
	)

	// 调用 API
	msg, err := bot.SendDocument(ctx, params.WithDisableContentTypeDetection())
	if err != nil {
		return nil, fmt.Errorf("Telegram API 错误: %w", err)
	}

	return msg, nil
}

// 带大小检查的 Reader
type sizeCheckingReader struct {
	reader    io.Reader
	maxSize   int64
	totalRead int64
}

func (sr *sizeCheckingReader) Read(p []byte) (n int, err error) {
	// 计算还能读取的字节数
	remaining := sr.maxSize - sr.totalRead
	if remaining <= 0 {
		return 0, fmt.Errorf("文件大小超过 %dMB 限制", sr.maxSize/(1024*1024))
	}

	// 限制本次读取的大小
	if int64(len(p)) > remaining {
		p = p[:remaining]
	}

	n, err = sr.reader.Read(p)
	sr.totalRead += int64(n)

	return n, err
}

func (t *TelegramBotService) GetTelegramFilePath(ctx context.Context, bot *telego.Bot, fileID string) (path string, err error) {
	if err := ensureBot(bot); err != nil {
		return "", err
	}
	// 校验参数
	if strings.TrimSpace(fileID) == "" {
		err = errors.New("fileName is required")
		return
	}
	fileInfo, err := bot.GetFile(ctx, &telego.GetFileParams{FileID: fileID})
	if err != nil {
		return
	}

	return fileInfo.FilePath, nil
}

const (
	// telegramFileURLTTL Telegram 返回的下载地址在其有效期内可直接复用，避免每次请求都调用 getFile
	telegramFileURLTTL = 30 * time.Minute
	// telegramGetFileTimeout 限制单次 getFile 调用时长，避免 Telegram 接口卡住时把整个响应挂死
	telegramGetFileTimeout = 15 * time.Second
	// telegramStreamRetryAttempts 获取分片下载流失败时的最大尝试次数（含首次）
	telegramStreamRetryAttempts = 3
)

type cachedTelegramFileURL struct {
	url       string
	expiresAt time.Time
}

// telegramFileURLCache 缓存 telegram_file_id 到临时下载地址的映射
var telegramFileURLCache sync.Map

func (t *TelegramBotService) GetTelegramFileUrl(ctx context.Context, bot *telego.Bot, fileID string) (url string, err error) {
	if cached, ok := telegramFileURLCache.Load(fileID); ok {
		entry := cached.(cachedTelegramFileURL)
		if time.Now().Before(entry.expiresAt) {
			return entry.url, nil
		}
		telegramFileURLCache.Delete(fileID)
	}

	getFileCtx, cancel := context.WithTimeout(ctx, telegramGetFileTimeout)
	defer cancel()
	path, err := t.GetTelegramFilePath(getFileCtx, bot, fileID)
	if err != nil {
		return
	}
	url = bot.FileDownloadURL(path)
	telegramFileURLCache.Store(fileID, cachedTelegramFileURL{
		url:       url,
		expiresAt: time.Now().Add(telegramFileURLTTL),
	})
	return url, nil
}

// retryTelegram 对网络抖动、Telegram 接口临时异常等错误做有限次重试；上下文取消时立即返回
func retryTelegram(ctx context.Context, fn func() error) error {
	var err error
	for attempt := 1; attempt <= telegramStreamRetryAttempts; attempt++ {
		err = fn()
		if err == nil {
			return nil
		}
		if ctx.Err() != nil || attempt == telegramStreamRetryAttempts {
			break
		}
		delay := time.Duration(attempt) * 300 * time.Millisecond
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay):
		}
	}
	return err
}

func (t *TelegramBotService) DownloadTelegramFile(ctx context.Context, bot *telego.Bot, fileID string) ([]byte, error) {
	if err := ensureBot(bot); err != nil {
		return nil, err
	}
	fileUrl, err := t.GetTelegramFileUrl(ctx, bot, fileID)
	if err != nil {
		return nil, err
	}
	return tu.DownloadFile(fileUrl)
}

func (t *TelegramBotService) DeleteTelegramFile(ctx context.Context, bot *telego.Bot, chatID int64, messageId int) (err error) {
	if err := ensureBot(bot); err != nil {
		return err
	}
	if messageId == 0 {
		return errors.New("messageId is empty")
	}
	if chatID == 0 {
		return errors.New("chatID is required")
	}

	err = bot.DeleteMessage(ctx, &telego.DeleteMessageParams{
		ChatID:    tu.ID(chatID),
		MessageID: messageId,
	})
	if err != nil {
		return
	}
	return
}

func (t *TelegramBotService) DeleteTelegramFiles(ctx context.Context, bot *telego.Bot, chatID int64, messageIds []int) (err error) {
	if err := ensureBot(bot); err != nil {
		return err
	}
	if messageIds == nil {
		return errors.New("messageIds is empty")
	}
	if chatID == 0 {
		return errors.New("chatID is required")
	}

	err = bot.DeleteMessages(ctx, &telego.DeleteMessagesParams{
		ChatID:     tu.ID(chatID),
		MessageIDs: messageIds,
	})
	if err != nil {
		return
	}
	return
}

// streamHTTPClient 用于流式下载 Telegram 文件（不设置整体超时，避免大文件传输被中断）
var streamHTTPClient = &http.Client{
	Transport: &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		ResponseHeaderTimeout: 30 * time.Second,
	},
}

// limitedReadCloser 组合 LimitedReader 与原始 Body 的关闭能力
type limitedReadCloser struct {
	io.Reader
	io.Closer
}

// DownloadTelegramFileStream 以流方式读取 Telegram 文件的指定字节区间
// offset 为起始偏移，length 为需要读取的字节数，返回的 ReadCloser 最多提供 length 字节
func (t *TelegramBotService) DownloadTelegramFileStream(ctx context.Context, bot *telego.Bot, fileID string, offset, length int64) (io.ReadCloser, error) {
	if err := ensureBot(bot); err != nil {
		return nil, err
	}
	if length <= 0 {
		return io.NopCloser(strings.NewReader("")), nil
	}

	var reader io.ReadCloser
	err := retryTelegram(ctx, func() error {
		rc, err := t.downloadTelegramFileRange(ctx, bot, fileID, offset, length)
		if err != nil {
			return err
		}
		reader = rc
		return nil
	})
	if err != nil {
		return nil, err
	}
	return reader, nil
}

// downloadTelegramFileRange 单次尝试：解析下载地址并按 Range 读取 Telegram 文件分片
func (t *TelegramBotService) downloadTelegramFileRange(ctx context.Context, bot *telego.Bot, fileID string, offset, length int64) (io.ReadCloser, error) {
	fileURL, err := t.GetTelegramFileUrl(ctx, bot, fileID)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fileURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", offset, offset+length-1))

	resp, err := streamHTTPClient.Do(req)
	if err != nil {
		return nil, err
	}

	switch resp.StatusCode {
	case http.StatusPartialContent:
		return resp.Body, nil
	case http.StatusOK:
		// 服务端忽略 Range 头时，手动跳过 offset 之前的字节并限制读取长度
		if offset > 0 {
			if _, err := io.CopyN(io.Discard, resp.Body, offset); err != nil {
				resp.Body.Close()
				return nil, err
			}
		}
		return &limitedReadCloser{Reader: io.LimitReader(resp.Body, length), Closer: resp.Body}, nil
	default:
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		resp.Body.Close()
		// 下载地址可能已失效，清掉缓存让重试重新获取
		if resp.StatusCode == http.StatusBadRequest || resp.StatusCode == http.StatusNotFound {
			telegramFileURLCache.Delete(fileID)
		}
		return nil, fmt.Errorf("Telegram 文件下载失败: status=%d body=%s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
}

func (t *TelegramBotService) CheckMe(ctx context.Context, bot *telego.Bot) (err error) {
	if err := ensureBot(bot); err != nil {
		return err
	}
	_, err = bot.GetMe(ctx)
	if err != nil {
		return
	}
	return
}

func (t *TelegramBotService) CheckChannel(ctx context.Context, bot *telego.Bot, channelID int64) (err error) {
	if err := ensureBot(bot); err != nil {
		return err
	}
	_, err = bot.GetChat(ctx, &telego.GetChatParams{
		ChatID: tu.ID(channelID),
	})
	if err != nil {
		return
	}
	return
}
