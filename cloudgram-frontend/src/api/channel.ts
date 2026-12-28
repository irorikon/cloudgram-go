import { request } from '@/utils/request'
import type { ChannelItem } from '@/types'

/** 获取所有已配置的 Telegram 频道 */
export function listChannels() {
  return request.get<ChannelItem[]>('channel/list')
}

/** 获取一个可用的 Telegram 频道 */
export function getOneChannel() {
  return request.get<ChannelItem | null>('channel/get')
}

/** 创建一个 Telegram 频道 */
export function createChannel(channelId: number, channelName: string) {
  return request.post<ChannelItem>('channel/create', {
    channel_id: channelId,
    channel_name: channelName,
  })
}

/** 修改频道名称 */
export function updateChannel(channelId: number, channelName: string) {
  return request.post<ChannelItem>('channel/update', {
    channel_id: channelId,
    channel_name: channelName,
  })
}

/** 删除频道 */
export function deleteChannel(channelId: number) {
  return request.post('channel/delete', { channel_id: channelId })
}

/** 检查频道是否可用 */
export function checkChannel(channelId: number) {
  return request.post<{ channel_status: boolean }>('channel/check', { channel_id: channelId })
}
