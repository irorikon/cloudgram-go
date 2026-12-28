import { request } from '@/utils/request'
import type { FileItem, GuestStatus } from '@/types'

/** 获取访客访问状态（公开接口，未开启时返回 enabled=false） */
export function getGuestStatus() {
  return request.get<GuestStatus>('guest/status', { skipAuth: true })
}

/** 访客：列出访客访问范围内的目录内容，parentId 为空时列出访客根目录 */
export function guestListFiles(parentId: string | null) {
  return request.post<FileItem[]>(
    'guest/file/list',
    { parent_id: parentId ?? '' },
    { skipAuth: true }
  )
}

/** 访客：获取访客访问范围内的文件或目录详情 */
export function guestGetFileDetail(fileId: string) {
  return request.get<FileItem>(`guest/file/detail/${fileId}`, { skipAuth: true })
}
