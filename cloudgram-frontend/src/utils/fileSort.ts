import type { FileItem } from '@/types'

export type SortKey = 'name' | 'size' | 'updated'
export type SortDir = 'asc' | 'desc'

/**
 * 按指定字段排序文件列表：文件夹始终排在前面。
 * 抽成公共函数，保证文件列表与图片预览的「上一张 / 下一张」顺序一致。
 */
export function sortFiles(files: FileItem[], key: SortKey, dir: SortDir): FileItem[] {
  const direction = dir === 'asc' ? 1 : -1
  return [...files].sort((a, b) => {
    // 文件夹始终排在前面
    if (a.is_dir !== b.is_dir) {
      return a.is_dir ? -1 : 1
    }
    if (key === 'size') {
      return ((a.size ?? 0) - (b.size ?? 0)) * direction
    }
    if (key === 'updated') {
      const timeA = new Date(a.UpdatedAt || a.CreatedAt || 0).getTime()
      const timeB = new Date(b.UpdatedAt || b.CreatedAt || 0).getTime()
      return (timeA - timeB) * direction
    }
    return a.name.localeCompare(b.name, 'zh-CN', { numeric: true, sensitivity: 'base' }) * direction
  })
}
