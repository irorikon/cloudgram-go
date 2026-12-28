import { defineStore } from 'pinia'
import { getGuestStatus } from '@/api/guest'
import { useUserStore } from '@/store/user'
import type { GuestStatus } from '@/types'

/**
 * 访客访问状态：由管理员在「系统设置 → 访客访问」中配置。
 * 未登录用户只能浏览管理员指定的频道与目录，状态每次会话实时向服务端确认，不做本地持久化。
 */
export const useGuestStore = defineStore('guest', {
  state: () => ({
    /** 是否已向服务端确认过访客访问状态 */
    loaded: false,
    enabled: false,
    channelId: 0,
    channelName: '',
    /** 访客可浏览的目录路径（空字符串表示频道根目录） */
    directory: '',
    /** 访客可浏览的目录 ID（空字符串表示频道根目录） */
    directoryId: '',
  }),

  actions: {
    /** 拉取访客访问状态并缓存；force 为 true 时强制重新拉取 */
    async load(force = false): Promise<boolean> {
      if (this.loaded && !force) {
        return this.enabled
      }
      let status: GuestStatus | null = null
      try {
        status = (await getGuestStatus()) ?? null
      } catch {
        // 状态探测失败按未开启处理，避免未登录用户误入不可用的访客视图
        status = null
      }
      const enabled = Boolean(status?.enabled)
      this.enabled = enabled
      this.channelId = enabled ? (status?.channel_id ?? 0) : 0
      this.channelName = enabled ? (status?.channel_name ?? '') : ''
      this.directory = enabled ? (status?.directory ?? '') : ''
      this.directoryId = enabled ? (status?.directory_id ?? '') : ''
      this.loaded = true
      return enabled
    },

    reset() {
      this.loaded = false
      this.enabled = false
      this.channelId = 0
      this.channelName = ''
      this.directory = ''
      this.directoryId = ''
    },
  },
})

/** 当前是否以访客身份浏览：未登录且管理员已开启访客访问 */
export function isGuestBrowsing(): boolean {
  return !useUserStore().token && useGuestStore().enabled
}
