import { ref } from 'vue'
import type { Component } from 'vue'
import type { TelegramDeleteResult } from '@/types'

export interface ToastItem {
  id: number
  type: 'success' | 'error' | 'warning' | 'info'
  message: string
}

const MAX_TOASTS = 4

let seed = 0
export const toasts = ref<ToastItem[]>([])

export function removeToast(id: number) {
  toasts.value = toasts.value.filter((item) => item.id !== id)
}

function pushToast(type: ToastItem['type'], message: string, duration = 3500) {
  const id = ++seed
  toasts.value = [...toasts.value, { id, type, message }]
  if (toasts.value.length > MAX_TOASTS) {
    toasts.value = toasts.value.slice(-MAX_TOASTS)
  }
  window.setTimeout(() => removeToast(id), duration)
}

/** 统一的消息提示（不依赖任何 UI 组件库） */
export const toast = {
  success: (message: string) => pushToast('success', message),
  error: (message: string) => pushToast('error', message, 4500),
  warning: (message: string) => pushToast('warning', message, 4000),
  info: (message: string) => pushToast('info', message),
}

/**
 * 展示彻底删除后 Telegram 分片消息的清理结果：
 * Bot 只能删除 48 小时内发送的消息，超时消息会被跳过并在此提示用户。
 */
export function notifyTelegramCleanup(report: TelegramDeleteResult | null | undefined) {
  if (!report || report.requested === 0) {
    return
  }
  if (report.deleted > 0) {
    toast.success(`已清理 Telegram 消息 ${report.deleted} 条`)
  }
  if (report.skipped > 0) {
    toast.warning(
      `有 ${report.skipped} 条 Telegram 消息超过 Bot 48 小时删除限制，已跳过（文件记录已删除，频道内可能残留旧消息）`
    )
  }
  if (report.failed > 0) {
    const detail = report.errors?.[0] ? `：${report.errors[0]}` : ''
    toast.error(`${report.failed} 条 Telegram 消息删除失败${detail}`)
  }
}

/** 从任意错误对象中提取可展示的消息 */
export function errorMessage(error: unknown, fallback = '操作失败'): string {
  if (error instanceof Error && error.message) {
    return error.message
  }
  if (typeof error === 'string' && error) {
    return error
  }
  return fallback
}
