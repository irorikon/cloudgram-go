import { defineStore } from 'pinia'
import router from '@/router'

export const useUserStore = defineStore('user', {
  state: () => ({
    username: '',
    token: '',
    expiresAt: 0,
  }),

  getters: {
    isLoggedIn: (state) => Boolean(state.token),
    isExpired: (state) => state.expiresAt > 0 && Date.now() >= state.expiresAt,
  },

  actions: {
    setSession(username: string, token: string, expiresAt = 0) {
      this.username = username
      this.token = token
      this.expiresAt = expiresAt
    },
    clearUser() {
      this.username = ''
      this.token = ''
      this.expiresAt = 0
    },
    logout() {
      this.clearUser()
      router.replace('/login')
    },
  },

  persist: true,
})
