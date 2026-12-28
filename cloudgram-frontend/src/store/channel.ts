import { defineStore } from 'pinia'

export interface ChannelInfo {
  channelId: number
  channelName: string
  messageId: number
  limited: boolean
}

export const useChannelStore = defineStore('channel', {
  state: () => ({
    channel: null as ChannelInfo | null,
  }),

  getters: {
    hasChannel: (state) => Boolean(state.channel && state.channel.channelId),
    channelId: (state) => state.channel?.channelId ?? 0,
  },

  actions: {
    setChannel(channelId: number, channelName: string, messageId: number, limited: boolean) {
      this.channel = { channelId, channelName, messageId, limited }
    },
    clearChannel() {
      this.channel = null
    },
  },

  persist: true,
})
