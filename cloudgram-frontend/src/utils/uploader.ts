import { cleanupUploadSession, mergeFile, uploadChunk } from '@/api/upload'
import type { FileItem } from '@/types'
import { mimeFromFileName } from '@/utils/fileType'

/** 分片大小：10 MB */
export const CHUNK_SIZE = 10 * 1024 * 1024

/** 用户主动取消上传时抛出的错误 */
export class UploadCanceledError extends Error {}

export interface UploadFileOptions {
  channelId: number
  parentId: string | null
  /** 上传进度回调（0-100） */
  onProgress?: (progress: number) => void
  /** 返回 true 时中止上传并抛出 UploadCanceledError */
  shouldCancel?: () => boolean
}

export function createUploadId(): string {
  if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') {
    return crypto.randomUUID()
  }
  return `${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 11)}`
}

async function safeCleanup(uploadId: string, channelId: number) {
  try {
    await cleanupUploadSession(uploadId, channelId)
  } catch {
    // 清理失败不影响主流程
  }
}

function checkCanceled(shouldCancel?: () => boolean) {
  if (shouldCancel?.()) {
    throw new UploadCanceledError('已取消')
  }
}

/**
 * 分片上传单个文件并合并为文件记录。
 * 未合并成功时会自动清理临时分片（同时删除 Telegram 中的消息）。
 */
export async function uploadFileToChannel(file: File, options: UploadFileOptions): Promise<FileItem> {
  const { channelId, parentId, onProgress, shouldCancel } = options
  const uploadId = createUploadId()
  const totalChunks = file.size <= CHUNK_SIZE ? 1 : Math.ceil(file.size / CHUNK_SIZE)
  let messageId = 0
  let merged = false

  try {
    for (let index = 0; index < totalChunks; index += 1) {
      checkCanceled(shouldCancel)
      const start = index * CHUNK_SIZE
      const end = Math.min(start + CHUNK_SIZE, file.size)
      const chunk = new File([file.slice(start, end)], file.name, { type: file.type })
      const record = await uploadChunk(uploadId, totalChunks, index, chunk.size, chunk, channelId)
      if (record && typeof record.telegram_msg_id === 'number') {
        messageId = record.telegram_msg_id
      }
      onProgress?.(Math.min(99, Math.round(((index + 1) / totalChunks) * 100)))
    }

    checkCanceled(shouldCancel)

    const created = await mergeFile(
      uploadId,
      file.name,
      parentId,
      file.size,
      file.type || mimeFromFileName(file.name) || 'application/octet-stream',
      totalChunks,
      channelId,
      messageId
    )
    merged = true
    onProgress?.(100)
    return created
  } catch (error) {
    if (!merged) {
      await safeCleanup(uploadId, channelId)
    }
    throw error
  }
}
