import { request } from '@/utils/request'
import type { SystemSettings, SystemSettingsPayload } from '@/types'

/** 获取系统设置（需登录） */
export function getSystemSettings() {
  return request.get<SystemSettings>('system/settings')
}

/** 更新系统设置（需登录），返回保存后的最新设置 */
export function updateSystemSettings(payload: SystemSettingsPayload) {
  return request.put<SystemSettings>('system/settings', payload)
}
