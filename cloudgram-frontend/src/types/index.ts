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

/** 访客访问状态（公开接口 model/response.GuestStatus） */
export interface GuestStatus {
  enabled: boolean
  channel_id?: number
  channel_name?: string
  /** 访客可浏览的目录路径，空字符串表示频道根目录 */
  directory?: string
  /** 访客可浏览的目录 ID，空字符串表示频道根目录 */
  directory_id?: string
}

/** 访客访问配置（管理端 model/response.GuestAccessSetting） */
export interface GuestAccessSetting {
  enabled: boolean
  channel_id: number
  channel_name: string
  directory: string
  directory_id: string
  directory_exists: boolean
}

/** 系统设置（管理端 model/response.SystemSettings） */
export interface SystemSettings {
  guest: GuestAccessSetting
}

/** 系统设置更新请求（model/request.SettingsRequest） */
export interface SystemSettingsPayload {
  guest: {
    enabled: boolean
    channel_id: number
    directory: string
  }
}
