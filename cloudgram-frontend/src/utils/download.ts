import { useGuestStore } from '@/store/guest'
import { useUserStore } from '@/store/user'
import { API_BASE_URL } from '@/utils/request'

/**
 * 拼装文件流地址。
 * 后端 JWT 中间件允许 GET/HEAD 通过 ?token= 传递令牌，
 * 因此该地址可以直接用于 <img> / <video> / <audio> / <iframe> / <a download>。
 * 访客模式（未登录且管理员开启访客访问）下改用无需登录的访客流地址。
 */
export function streamUrl(fileId: string, options: { download?: boolean } = {}): string {
  const token = useUserStore().token
  const guest = !token && useGuestStore().enabled
  const params = new URLSearchParams()
  if (options.download) {
    params.set('download', '1')
  }
  if (token) {
    params.set('token', token)
  }
  const query = params.toString()
  const endpoint = guest ? 'guest/file/stream' : 'file/stream'
  return `${API_BASE_URL}/${endpoint}/${encodeURIComponent(fileId)}${query ? `?${query}` : ''}`
}

/** 触发浏览器下载（同源 a[download]） */
export function triggerDownload(url: string, filename?: string) {
  const link = document.createElement('a')
  link.href = url
  link.rel = 'noopener'
  if (filename) {
    link.download = filename
  }
  document.body.appendChild(link)
  link.click()
  link.remove()
}

/** 直接下载单个文件（服务端会返回 Content-Disposition: attachment） */
export function downloadFile(file: { id: string; name: string }) {
  triggerDownload(streamUrl(file.id, { download: true }), file.name)
}
