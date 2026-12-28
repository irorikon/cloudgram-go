import { ref } from 'vue'
import type { Component } from 'vue'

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
