export interface FileItem {
  id: string
  name: string
  parent_id?: string | null
  channel_id?: number
  is_dir: boolean
  size: number
  mime_type?: string
  /** 回收站标记：仅回收站条目会返回该字段 */
  trashed_at?: string
  /** 回收站分组：同批移入的目录及其子项共享同一个分组 */
  trash_group_id?: string
  CreatedAt: string
  UpdatedAt: string
}

/** Telegram 消息删除结果（回收站彻底删除分片消息时返回） */
export interface TelegramDeleteResult {
  requested: number
  deleted: number
  /** 超过 Bot 48 小时删除窗口、无法删除而跳过的消息数 */
  skipped: number
  failed: number
  errors?: string[]
}

/** 回收站彻底删除 / 清空结果 */
export interface TrashPurgeResult {
  /** 实际彻底删除的记录数（包含目录的子项） */
  deleted_files: number
  /** 未勾选「同时删除 Telegram 分片」时为 null */
  telegram: TelegramDeleteResult | null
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

/** WebDAV 配置（管理端 model/response.WebDAVSetting） */
export interface WebDAVSetting {
  enabled: boolean
  /** 访问路径前缀（配置文件 webdav.prefix，例如 /webdav） */
  prefix: string
  username: string
  /** 仅配置了 WebDAV 专用账户时有值；沿用系统账户时为空字符串 */
  password: string
  /** 为 true 表示未配置专用账户，沿用系统账户登录（密码为系统登录密码） */
  system_account: boolean
  /** 挂载的频道，0 表示尚未选择频道；挂载范围保存在服务端本地 config.yaml 的 webdav 段 */
  channel_id?: number
  channel_name?: string
  /** 挂载的目录路径，空字符串表示频道根目录 */
  directory?: string
  /** 挂载目录的 ID，空字符串表示频道根目录 */
  directory_id?: string
  /** 挂载的频道与目录是否仍然有效 */
  directory_exists?: boolean
}

/** 系统设置（管理端 model/response.SystemSettings） */
export interface SystemSettings {
  guest: GuestAccessSetting
  /** 旧版后端响应不含该字段，使用时需判空 */
  webdav?: WebDAVSetting
}

/**
 * 系统设置更新请求（model/request.SettingsRequest）
 * 各段均可选：只提交需要更新的段，未提交的段保持原值
 */
export interface SystemSettingsPayload {
  guest?: {
    enabled: boolean
    channel_id: number
    directory: string
  }
  webdav?: {
    enabled: boolean
    /** 挂载的频道（0 表示不修改挂载范围，仅保存开关） */
    channel_id?: number
    /** 挂载的目录路径，空字符串表示频道根目录 */
    directory?: string
  }
}
