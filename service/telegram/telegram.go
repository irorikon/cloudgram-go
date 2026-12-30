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

// TelegramDeleteWindow Telegram Bot API 只能删除发送时间在 48 小时内的消息，
// 超出窗口的历史消息（例如较早上传的文件分片）无法通过 Bot 删除。
const TelegramDeleteWindow = 48 * time.Hour

// TelegramMessage 待删除的 Telegram 消息及其发送时间
type TelegramMessage struct {
	MessageID int
	SentAt    time.Time
}

// TelegramDeleteResult 删除 Telegram 消息的结果统计
type TelegramDeleteResult struct {
	Requested int      `json:"requested"`
	Deleted   int      `json:"deleted"`
	Skipped   int      `json:"skipped"`
	Failed    int      `json:"failed"`
	Errors    []string `json:"errors,omitempty"`
}

// Merge 合并多次删除操作的统计结果
func (r *TelegramDeleteResult) Merge(other TelegramDeleteResult) {
	r.Requested += other.Requested
	r.Deleted += other.Deleted
	r.Skipped += other.Skipped
	r.Failed += other.Failed
	for _, msg := range other.Errors {
		r.addError(msg)
	}
}

// addError 记录去重后的错误信息（最多保留 3 条，避免响应体过大）
func (r *TelegramDeleteResult) addError(msg string) {
	if msg == "" {
		return
	}
	for _, existing := range r.Errors {
		if existing == msg {
			return
		}
	}
	if len(r.Errors) >= 3 {
		return
	}
	r.Errors = append(r.Errors, msg)
}

// classifyTelegramDeleteError 判断单条删除失败的原因：消息已不存在、超过 48 小时窗口无法删除，或其它错误
func classifyTelegramDeleteError(err error) (alreadyGone bool, tooOld bool) {
	if err == nil {
		return false, false
	}
	msg := strings.ToLower(err.Error())
	switch {
	case strings.Contains(msg, "message to delete not found"):
		return true, false
	case strings.Contains(msg, "message_id_invalid"),
		strings.Contains(msg, "message can't be deleted"),
		strings.Contains(msg, "message can't be deleted for everyone"):
		return false, true
	}
	return false, false
}

// DeleteTelegramMessages 删除一组 Telegram 消息，兼容 Bot API 的 48 小时删除窗口。
// 发送时间早于 now-48h 的消息本地直接跳过（Skipped），不计为失败；
// 批量接口失败时逐条重试并区分“已不存在 / 超过窗口 / 其它失败”，由调用方决定如何向用户提示。
func (t *TelegramBotService) DeleteTelegramMessages(ctx context.Context, bot *telego.Bot, chatID int64, messages []TelegramMessage, now time.Time) TelegramDeleteResult {
	result := TelegramDeleteResult{Requested: len(messages)}
	if len(messages) == 0 {
		return result
	}
	if now.IsZero() {
		now = time.Now()
	}
	if err := ensureBot(bot); err != nil {
		result.Failed = len(messages)
		result.addError(err.Error())
		return result
	}
	if chatID == 0 {
		result.Failed = len(messages)
		result.addError("chatID is required")
		return result
	}

	cutoff := now.Add(-TelegramDeleteWindow)
	eligible := make([]int, 0, len(messages))
	for _, message := range messages {
		// 超过 48 小时的消息 Bot 无法删除，本地先行跳过，避免无效请求
		if message.MessageID == 0 || (!message.SentAt.IsZero() && !message.SentAt.After(cutoff)) {
			result.Skipped++
			continue
		}
		eligible = append(eligible, message.MessageID)
	}

	for i := 0; i < len(eligible); i += 100 {
		batch := eligible[i:min(i+100, len(eligible))]
		err := bot.DeleteMessages(ctx, &telego.DeleteMessagesParams{
			ChatID:     tu.ID(chatID),
			MessageIDs: batch,
		})
		if err == nil {
			result.Deleted += len(batch)
			continue
		}
		// 批量接口失败时逐条重试：消息已不存在或已超窗口（如服务端时钟偏差）不应计为失败
		for _, messageID := range batch {
			singleErr := bot.DeleteMessage(ctx, &telego.DeleteMessageParams{
				ChatID:    tu.ID(chatID),
				MessageID: messageID,
			})
			if singleErr == nil {
				result.Deleted++
				continue
			}
			gone, tooOld := classifyTelegramDeleteError(singleErr)
			switch {
			case gone:
				// 消息已不存在（例如已被手动删除），视为删除成功
				result.Deleted++
			case tooOld:
				result.Skipped++
			default:
				result.Failed++
				result.addError(singleErr.Error())
			}
		}
	}
	return result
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
