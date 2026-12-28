import { request } from '@/utils/request'
import type { FileItem, TempChunk } from '@/types'

const MAX_RETRY = 3

function isRetryable(error: unknown): boolean {
  const message = error instanceof Error ? error.message : String(error)
  const lower = message.toLowerCase()
  return (
    lower.includes('timeout') ||
    lower.includes('超时') ||
    lower.includes('network') ||
    lower.includes('网络') ||
    lower.includes('503') ||
    lower.includes('504')
  )
}

/**
 * 上传单个分片，失败时按指数退避重试（最多 3 次）
 */
export async function uploadChunk(
  uploadId: string,
  totalChunks: number,
  chunkIndex: number,
  chunkSize: number,
  file: File,
  channelId: number
): Promise<TempChunk> {
  const formData = new FormData()
  formData.append('upload_id', uploadId)
  formData.append('total_chunks', String(totalChunks))
  formData.append('chunk_index', String(chunkIndex))
  formData.append('chunk_size', String(chunkSize))
  formData.append('file_name', file.name)
  formData.append('file', file, file.name)
  formData.append('channel_id', String(channelId))

  let lastError: unknown = null
  for (let attempt = 1; attempt <= MAX_RETRY; attempt++) {
    try {
      return await request.upload<TempChunk>('upload/chunk', formData, {
        timeout: 20 * 60 * 1000,
      })
    } catch (error) {
      lastError = error
      if (attempt < MAX_RETRY && isRetryable(error)) {
        await new Promise((resolve) => window.setTimeout(resolve, 2 ** (attempt - 1) * 1000))
        continue
      }
      throw error
    }
  }
  throw lastError instanceof Error ? lastError : new Error('分片上传失败')
}

/** 合并分片，生成文件记录 */
export function mergeFile(
  uploadId: string,
  fileName: string,
  parentId: string | null,
  size: number,
  mimeType: string,
  uploadedChunks: number,
  channelId: number,
  messageId: number
) {
  return request.post<FileItem>('upload/merge', {
    upload_id: uploadId,
    channel_id: channelId,
    message_id: messageId,
    file_name: fileName,
    parent_id: parentId ?? '',
    size,
    mime_type: mimeType,
    upload_count: uploadedChunks,
  })
}

/** 清理失败上传留下的临时分片（同时删除 Telegram 中的消息） */
export function cleanupUploadSession(uploadId: string, channelId: number) {
  return request.post<boolean>('upload/cleanup', {
    upload_id: uploadId,
    channel_id: channelId,
  })
}
