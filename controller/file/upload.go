package file

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/irorikon/cloudgram-go/config"
	"github.com/irorikon/cloudgram-go/logger"
	"github.com/irorikon/cloudgram-go/model/request"
	"github.com/irorikon/cloudgram-go/model/response"
	"github.com/irorikon/cloudgram-go/service/telegram"
	fileSvc "github.com/irorikon/cloudgram-go/service/file"
)

const (
	// maxUploadChunkSize 单个上传分片的最大字节数：前端按 10MB 切片，Telegram Bot API 文档上限 20MB
	maxUploadChunkSize = 20 << 20
	// maxUploadBodySize 分片上传请求体的上限（文件 + multipart 表单开销）
	maxUploadBodySize = maxUploadChunkSize + (1 << 20)
	// maxUploadIDLength 客户端上传会话 ID 的最大长度
	maxUploadIDLength = 128
)

type UploadChunkApi struct{}

func (u *UploadChunkApi) UploadChunk(c *gin.Context) {
	// 限制分片请求体大小，避免超大 multipart 请求占用内存/磁盘
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxUploadBodySize)
	var req request.UploadRequest
	if err := c.ShouldBind(&req); err != nil {
		response.FailWithBindError(err, "Request body must be valid Form", c)
		return
	}

	if req.ChannelID == 0 || req.ChunkIndex < 0 || req.ChunkSize < 0 || req.TotalChunks <= 0 ||
		req.ChunkIndex >= req.TotalChunks || req.File == nil || req.UploadID == "" || len(req.UploadID) > maxUploadIDLength {
		response.FailWithMessage("Invalid request body", c)
		return
	}
	if req.ChunkSize > maxUploadChunkSize {
		response.FailWithMessage("Chunk too large", c)
		return
	}
	req.FileName = strings.TrimSpace(req.FileName)
	if err := fileSvc.ValidateFileName(req.FileName); err != nil {
		response.FailWithMessage("Invalid file name", c)
		return
	}
	// 分片大小必须与实际收到的文件大小一致，防止客户端虚报分片大小
	if req.File.Size != int64(req.ChunkSize) {
		response.FailWithMessage("Chunk size mismatch", c)
		return
	}
	channel, err := channelService.GetChannelByID(req.ChannelID)
	if err != nil {
		response.FailWithMessage("Get channel failed", c)
		return
	}
	if channel == nil {
		response.FailWithMessage("channel not found", c)
		return
	}
	file, err := req.File.Open()
	if err != nil {
		response.FailWithMessage("File open failed", c)
		return
	}
	defer file.Close()

	res, err := telegramService.UploadFileToTelegram(c, config.TeleBot, req.ChannelID, file, req.FileName)
	if err != nil {
		errorMsg := err.Error()
		if strings.Contains(strings.ToLower(errorMsg), "network") ||
			strings.Contains(strings.ToLower(errorMsg), "timeout") ||
			strings.Contains(strings.ToLower(errorMsg), "connection") {
			response.FailWithMessage("Network connection failed, please try again.", c)
			return
		}
		response.FailWithMessage("Upload failed", c)
		return
	}
	if res.Document.FileID == "" {
		response.FailWithMessage("Upload failed", c)
		return
	}
	// 创建临时分片记录
	fileChunkRecord, err := fileChunkService.CreateTempChunkRecord(
		req.UploadID,
		req.ChunkIndex,
		req.ChunkSize,
		req.ChannelID,
		res.Document.FileID,
		res.MessageID,
	)
	if err != nil {
		response.FailWithMessage("CreateTempChunkRecord failed", c)
		return
	}
	_, err = channelService.UpdateTGChannelMessageId(req.ChannelID, res.MessageID, false)
	if err != nil {
		response.FailWithMessage("Update channel message id failed", c)
		return
	}
	response.OKWithData(fileChunkRecord, c)
}

func (u *UploadChunkApi) MergeChunks(c *gin.Context) {
	var req request.MergeChunksRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		logger.SysError(err.Error())
		response.FailWithBindError(err, "Request body must be valid JSON", c)
		return
	}
	if len(req.UploadID) > maxUploadIDLength {
		response.FailWithMessage("Invalid upload_id", c)
		return
	}

	var parentID *uuid.UUID
	if req.ParentID != "" {
		parsedID, err := uuid.Parse(req.ParentID)
		if err != nil {
			response.FailWithMessage("Invalid parentId format", c)
			return
		}
		parentID = &parsedID
	} else {
		// 父目录ID为空字符串时，表示根目录，设置为nil
		parentID = nil
	}

	channel, err := channelService.GetChannelByID(req.ChannelID)
	if err != nil {
		response.FailWithMessage("Get channel failed", c)
		return
	}
	if channel == nil {
		response.FailWithMessage("channel not found", c)
		return
	}

	tempChunks, err := fileChunkService.GetTempChunkRecordsByUploadID(req.UploadID)
	if err != nil {
		response.FailWithMessage("Failed to get total chunks", c)
		return
	}

	if len(tempChunks) == 0 || len(tempChunks) != req.UploadCount {
		response.FailWithMessage("Total chunks mismatch", c)
		return
	}

	// 分片必须全部上传到同一个目标频道，索引覆盖 0..upload_count-1 且不重复，
	// 分片大小之和必须等于声明的文件大小
	var totalSize int64
	seenIndexes := make(map[int]bool, len(tempChunks))
	for _, tempChunk := range tempChunks {
		if tempChunk.ChannelID != req.ChannelID {
			response.FailWithMessage("Chunks do not belong to the specified channel", c)
			return
		}
		if tempChunk.ChunkIndex < 0 || tempChunk.ChunkIndex >= req.UploadCount || seenIndexes[tempChunk.ChunkIndex] {
			response.FailWithMessage("Invalid chunk indexes", c)
			return
		}
		seenIndexes[tempChunk.ChunkIndex] = true
		totalSize += int64(tempChunk.ChunkSize)
	}
	if req.Size < 0 || totalSize != req.Size {
		response.FailWithMessage("File size does not match chunks", c)
		return
	}

	file, err := fileService.AddFileInfo(
		req.ChannelID,
		req.FileName,
		req.MimeType,
		parentID, // 这里已经是指针类型
		false,
		req.Size,
	)

	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}

	if _, err = channelService.UpdateTGChannelMessageId(req.ChannelID, req.MessageID, true); err != nil {
		// 回滚刚创建的文件记录，避免留下无分片的空文件
		_ = fileService.DeleteFile(file.ID, false)
		response.FailWithMessage(err.Error(), c)
		return
	}

	if _, err := fileChunkService.TransferTempChunksToFile(req.UploadID, file.ID); err != nil {
		_ = fileService.DeleteFile(file.ID, false)
		response.FailWithMessage(err.Error(), c)
		return
	}

	response.OKWithData(file, c)
}

func (u *UploadChunkApi) CleanChunks(c *gin.Context) {
	var req request.ClearTempChunksRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithBindError(err, "Request body must be valid JSON", c)
		return
	}
	if len(req.UploadID) > maxUploadIDLength {
		response.FailWithMessage("Invalid upload_id", c)
		return
	}
	tempChunks, err := fileChunkService.GetTempChunkRecordsByUploadID(req.UploadID)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	var messages []telegram.TelegramMessage
	for _, tempChunk := range tempChunks {
		// 清理前确认临时分片属于请求指定的频道，避免用错误频道 ID 触发 Telegram 删除操作
		if tempChunk.ChannelID != req.ChannelID {
			response.FailWithMessage("Chunks do not belong to the specified channel", c)
			return
		}
		messages = append(messages, telegram.TelegramMessage{
			MessageID: tempChunk.TelegramMsgID,
			SentAt:    tempChunk.CreatedAt,
		})
	}
	// 已清理过（或没有临时分片）时保持幂等成功，避免重复取消上传时报错。
	// 超过 Bot 48 小时删除窗口的临时分片消息无法删除，此时只记录日志，不影响本地记录清理。
	if len(messages) > 0 {
		report := telegramService.DeleteTelegramMessages(c, config.TeleBot, req.ChannelID, messages, time.Now())
		if report.Skipped > 0 || report.Failed > 0 {
			logger.SysLogF("清理临时分片时部分 Telegram 消息未删除（超过 48 小时 %d 条，失败 %d 条）: %v", report.Skipped, report.Failed, report.Errors)
		}
	}
	if _, err := fileChunkService.DeleteTempChunkRecordsByUploadID(req.UploadID); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OKWithData(true, c)
}
