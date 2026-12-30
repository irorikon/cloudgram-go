package telegram

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mymmrac/telego"
)

// newTestBot 启动本地假 Telegram Bot API，记录并响应删除消息相关请求
func newTestBot(t *testing.T, handler func(method string, params map[string]any) (int, any)) *telego.Bot {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method := r.URL.Path
		if idx := strings.LastIndex(method, "/"); idx >= 0 {
			method = method[idx+1:]
		}
		var params map[string]any
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &params)
		status, payload := handler(method, params)
		data, _ := json.Marshal(payload)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write(data)
	}))
	t.Cleanup(server.Close)
	// telego 要求 token 形如 \d+:[\w-]{35}
	bot, err := telego.NewBot("123456789:AAHdqTcvCH1vGWJxfSeofSAs0K5PALDsaw1", telego.WithAPIServer(server.URL), telego.WithDiscardLogger())
	if err != nil {
		t.Fatalf("create bot: %v", err)
	}
	return bot
}

func apiError(description string) (int, any) {
	return http.StatusBadRequest, map[string]any{"ok": false, "error_code": 400, "description": description}
}

// 超过 Bot 48 小时删除窗口的消息在本地直接跳过，不发送删除请求，也不计为失败
func TestDeleteTelegramMessagesSkipsExpiredWindow(t *testing.T) {
	now := time.Now()
	var batches [][]int
	bot := newTestBot(t, func(method string, params map[string]any) (int, any) {
		if method == "deleteMessages" {
			raw, _ := params["message_ids"].([]any)
			batch := make([]int, 0, len(raw))
			for _, item := range raw {
				if f, ok := item.(float64); ok {
					batch = append(batch, int(f))
				}
			}
			batches = append(batches, batch)
		}
		return http.StatusOK, map[string]any{"ok": true, "result": true}
	})

	svc := new(TelegramBotService)
	report := svc.DeleteTelegramMessages(context.Background(), bot, -1001111111111, []TelegramMessage{
		{MessageID: 1, SentAt: now.Add(-72 * time.Hour)},
		{MessageID: 2, SentAt: now.Add(-49 * time.Hour)},
		{MessageID: 3, SentAt: now.Add(-47 * time.Hour)},
		{MessageID: 4, SentAt: now.Add(-time.Hour)},
		{MessageID: 0, SentAt: now},
	}, now)

	if report.Requested != 5 || report.Deleted != 2 || report.Skipped != 3 || report.Failed != 0 {
		t.Fatalf("unexpected report: %+v", report)
	}
	if len(batches) != 1 || !reflect.DeepEqual(batches[0], []int{3, 4}) {
		t.Fatalf("expected only in-window messages to be deleted, got batches %v", batches)
	}
}

// 批量删除失败时逐条重试：已不存在视为成功、超窗口计入跳过、其它错误计入失败
func TestDeleteTelegramMessagesClassifiesFailures(t *testing.T) {
	var singleAttempts []int
	bot := newTestBot(t, func(method string, params map[string]any) (int, any) {
		switch method {
		case "deleteMessages":
			return apiError("Bad Request: message can't be deleted")
		case "deleteMessage":
			raw, _ := params["message_id"].(float64)
			messageID := int(raw)
			singleAttempts = append(singleAttempts, messageID)
			switch messageID {
			case 10:
				return apiError("Bad Request: message can't be deleted")
			case 11:
				return apiError("Bad Request: message to delete not found")
			default:
				return apiError("Bad Request: chat not found")
			}
		}
		return http.StatusOK, map[string]any{"ok": true, "result": true}
	})

	now := time.Now()
	sentAt := now.Add(-time.Hour)
	svc := new(TelegramBotService)
	report := svc.DeleteTelegramMessages(context.Background(), bot, -1001111111111, []TelegramMessage{
		{MessageID: 10, SentAt: sentAt},
		{MessageID: 11, SentAt: sentAt},
		{MessageID: 12, SentAt: sentAt},
	}, now)

	if report.Requested != 3 || report.Deleted != 1 || report.Skipped != 1 || report.Failed != 1 {
		t.Fatalf("unexpected report: %+v", report)
	}
	if !reflect.DeepEqual(singleAttempts, []int{10, 11, 12}) {
		t.Fatalf("expected per-message retries, got %v", singleAttempts)
	}
	if len(report.Errors) != 1 || !strings.Contains(report.Errors[0], "chat not found") {
		t.Fatalf("expected chat not found error to be reported, got %v", report.Errors)
	}
}

// 未配置 Bot 时所有消息计为失败，并且返回可读错误
func TestDeleteTelegramMessagesWithoutBot(t *testing.T) {
	svc := new(TelegramBotService)
	report := svc.DeleteTelegramMessages(context.Background(), nil, -1001111111111, []TelegramMessage{
		{MessageID: 1, SentAt: time.Now()},
	}, time.Now())
	if report.Failed != 1 || report.Deleted != 0 || len(report.Errors) != 1 {
		t.Fatalf("unexpected report: %+v", report)
	}
	if !strings.Contains(report.Errors[0], "bot is not initialized") {
		t.Fatalf("expected bot initialization error, got %v", report.Errors)
	}
}

// Merge 合并多次删除统计，错误信息去重且最多保留 3 条
func TestTelegramDeleteResultMerge(t *testing.T) {
	result := TelegramDeleteResult{Requested: 1, Deleted: 1}
	other := TelegramDeleteResult{Requested: 2, Skipped: 1, Failed: 1, Errors: []string{"a", "b"}}
	result.Merge(other)
	result.Merge(TelegramDeleteResult{Requested: 1, Failed: 1, Errors: []string{"a", "c", "d", "e"}})
	if result.Requested != 4 || result.Deleted != 1 || result.Skipped != 1 || result.Failed != 2 {
		t.Fatalf("unexpected merged counters: %+v", result)
	}
	if !reflect.DeepEqual(result.Errors, []string{"a", "b", "c"}) {
		t.Fatalf("expected deduplicated errors limited to 3, got %v", result.Errors)
	}
}
