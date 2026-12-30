package file

import (
	"fmt"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/irorikon/cloudgram-go/config"
	"github.com/irorikon/cloudgram-go/model/request"
	"github.com/irorikon/cloudgram-go/model/response"
	"github.com/irorikon/cloudgram-go/service/telegram"
)

// ListTrash 列出指定频道回收站中的顶层条目
func (f *FileApi) ListTrash(c *gin.Context) {
	var req request.FileRequest
	if !f.parseRequest(c, &req) {
		return
	}
	if req.ChannelID == 0 {
		response.FailWithMessage("channel_id is required", c)
		return
	}
	items, err := fileService.GetTrashList(req.ChannelID)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OKWithData(items, c)
}

// RestoreTrash 从回收站恢复条目（目录会连同子项整组恢复）
func (f *FileApi) RestoreTrash(c *gin.Context) {
	var req request.FileRequest
	if !f.parseRequest(c, &req) {
		return
	}
	fileID, ok := f.parseUUID(c, req.ID, "id")
	if !ok {
		return
	}
	restored, err := fileService.RestoreFile(fileID)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OKWithData(restored, c)
}

// DeleteTrash 彻底删除回收站中的条目（不可恢复），可选同时删除 Telegram 中的分片消息
func (f *FileApi) DeleteTrash(c *gin.Context) {
	var req request.FileRequest
	if !f.parseRequest(c, &req) {
		return
	}
	fileID, ok := f.parseUUID(c, req.ID, "id")
	if !ok {
		return
	}
	deleted, report, err := purgeTrashItem(c, fileID, req.DeleteWithTG)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OKWithData(gin.H{"deleted_files": deleted, "telegram": report}, c)
}

// ClearTrash 清空指定频道的回收站
func (f *FileApi) ClearTrash(c *gin.Context) {
	var req request.FileRequest
	if !f.parseRequest(c, &req) {
		return
	}
	if req.ChannelID == 0 {
		response.FailWithMessage("channel_id is required", c)
		return
	}
	items, err := fileService.GetTrashList(req.ChannelID)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	total := 0
	var report *telegram.TelegramDeleteResult
	for _, item := range items {
		deleted, part, err := purgeTrashItem(c, item.ID, req.DeleteWithTG)
		if err != nil {
			// 已彻底删除的条目无法回滚，返回中断说明已删除的数量
			response.FailWithMessage(fmt.Sprintf("清空回收站中断：已彻底删除 %d 个记录，%s", total, err.Error()), c)
			return
		}
		total += deleted
		if part != nil {
			if report == nil {
				report = &telegram.TelegramDeleteResult{}
			}
			report.Merge(*part)
		}
	}
	response.OKWithData(gin.H{"deleted_files": total, "telegram": report}, c)
}

// purgeTrashItem 彻底删除单个回收站条目（含其子项），可选删除对应的 Telegram 分片消息
func purgeTrashItem(c *gin.Context, fileID uuid.UUID, deleteWithTg bool) (int, *telegram.TelegramDeleteResult, error) {
	ids, err := fileService.GetTrashGroupIDs(fileID)
	if err != nil {
		return 0, nil, err
	}
	var report *telegram.TelegramDeleteResult
	if deleteWithTg {
		result := deleteTelegramChunks(c, ids)
		report = &result
	}
	if err := fileService.PurgeTrashedFiles(fileID); err != nil {
		return 0, report, err
	}
	return len(ids), report, nil
}

// deleteTelegramChunks 删除一组文件分片对应的 Telegram 消息，
// 超过 Bot 48 小时删除窗口的旧消息会被跳过并计入 Skipped，由调用方向用户提示。
func deleteTelegramChunks(c *gin.Context, fileIDs []uuid.UUID) telegram.TelegramDeleteResult {
	report := telegram.TelegramDeleteResult{}
	if len(fileIDs) == 0 {
		return report
	}
	chunks, err := fileChunkService.GetFileChunksByFileIDs(fileIDs)
	if err != nil {
		report.Failed = 1
		report.Errors = []string{err.Error()}
		return report
	}
	// 按频道分组，保留分片记录的创建时间作为 Telegram 消息的发送时间
	byChannel := make(map[int64][]telegram.TelegramMessage)
	for _, chunk := range chunks {
		byChannel[chunk.ChannelID] = append(byChannel[chunk.ChannelID], telegram.TelegramMessage{
			MessageID: chunk.TelegramMsgID,
			SentAt:    chunk.CreatedAt,
		})
	}
	now := time.Now()
	for channelID, messages := range byChannel {
		part := telegramService.DeleteTelegramMessages(c, config.TeleBot, channelID, messages, now)
		report.Merge(part)
	}
	return report
}
