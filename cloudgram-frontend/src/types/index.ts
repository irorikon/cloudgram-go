export interface FileItem {
  id: string
  name: string
  parent_id?: string | null
  channel_id?: number
  is_dir: boolean
  size: number
  mime_type?: string
  CreatedAt: string
  UpdatedAt: string
}

export interface FileChunk {
  id: number
  file_id: string
  chunk_index: number
  chunk_size: number
  channel_id: number
  telegram_file_id: string
  telegram_msg_id: number
  CreatedAt?: string
  UpdatedAt?: string
}

export interface TempChunk {
  id: number
  upload_id: string
  chunk_index: number
  chunk_size: number
  channel_id: number
  telegram_file_id: string
  telegram_msg_id: number
}

export interface ChannelItem {
  channel_id: number
  name: string
  limited: boolean
  message_id: number
  CreatedAt?: string
  UpdatedAt?: string
}
