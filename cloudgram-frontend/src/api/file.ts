import { request } from '@/utils/request'
import type { FileItem } from '@/types'

/** 根据文件 ID 获取文件详情 */
export function getFileById(fileId: string) {
  return request.get<FileItem>(`file/detail/${fileId}`)
}

/** 获取指定频道、指定父目录下的文件列表 */
export function getFilesByParentId(parentId: string | null, channelId: number) {
  return request.post<FileItem[]>('file/list', { parent_id: parentId, channel_id: channelId })
}

/** 获取指定频道、指定父目录下的文件夹列表 */
export function getFoldersByParentId(parentId: string | null, channelId: number) {
  return request.post<FileItem[]>('file/dir', { parent_id: parentId, channel_id: channelId })
}

/** 检查指定频道下文件或目录是否已存在 */
export function exists(name: string, parentId: string | null, channelId: number) {
  return request.post<{ exists: boolean; file: FileItem | null }>('file/exists', {
    file_name: name,
    parent_id: parentId,
    channel_id: channelId,
  })
}

/** 在指定频道、指定目录下创建文件夹 */
export function createFolder(fileName: string, parentId: string | null, channelId: number) {
  return request.post<FileItem>('file/create', {
    file_name: fileName,
    parent_id: parentId,
    channel_id: channelId,
    is_dir: true,
  })
}

/** 重命名文件或文件夹 */
export function renameFile(fileId: string, newName: string) {
  return request.post<FileItem>('file/update', {
    active: 'rename',
    id: fileId,
    new_name: newName,
  })
}

/** 批量移动文件到指定目录（空字符串表示根目录） */
export function moveFiles(fileIds: string[], newParentId: string | null) {
  return request.post<FileItem[]>('file/update', {
    active: 'move',
    ids: fileIds,
    parent_id: newParentId ?? '',
  })
}

/** 删除文件或文件夹 */
export function deleteFile(fileId: string, deleteWithTg = false, recursive = false) {
  return request.post('file/delete', {
    id: fileId,
    recursive,
    delete_with_tg: deleteWithTg,
  })
}

/** 读取文件开头的文本内容（文本 / 代码 / Markdown 预览） */
export function fetchFileText(fileId: string, maxBytes = 512 * 1024) {
  return request.get<string>(`file/stream/${fileId}`, {
    responseType: 'text',
    headers: { Range: `bytes=0-${maxBytes - 1}` },
    timeout: 60000,
  })
}

/** 以 Blob 形式读取完整文件（zip 打包下载、离线预览） */
export function fetchFileBlob(
  fileId: string,
  options: { signal?: AbortSignal; onProgress?: (loaded: number) => void } = {}
) {
  const { signal, onProgress } = options
  return request.get<Blob>(`file/stream/${fileId}`, {
    responseType: 'blob',
    timeout: 0,
    signal,
    onDownloadProgress: (event) => {
      if (onProgress && typeof event.loaded === 'number') {
        onProgress(event.loaded)
      }
    },
  })
}
