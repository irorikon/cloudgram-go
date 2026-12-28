/**
 * 文件大小格式化
 */
export function formatSize(bytes?: number | null): string {
  const value = Number(bytes ?? 0)
  if (!Number.isFinite(value) || value <= 0) {
    return '0 B'
  }
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  let size = value
  let index = 0
  while (size >= 1024 && index < units.length - 1) {
    size /= 1024
    index++
  }
  const unit = units[index] ?? 'B'
  const digits = index === 0 || size >= 100 ? 0 : 1
  return `${size.toFixed(digits)} ${unit}`
}

/**
 * 日期格式化，后端返回 Go 的 time.Time（RFC3339）或自定义字符串
 */
export function formatDate(input?: string | number | null): string {
  if (!input) {
    return '-'
  }
  const date = new Date(input)
  if (Number.isNaN(date.getTime())) {
    return '-'
  }
  const pad = (value: number) => String(value).padStart(2, '0')
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}`
}
