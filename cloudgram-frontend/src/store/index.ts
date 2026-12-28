import type { App } from 'vue'
import { createPinia } from 'pinia'
import piniaPluginPersistedstate from 'pinia-plugin-persistedstate'

const pinia = createPinia()
pinia.use(piniaPluginPersistedstate)

/** 在 main.ts 中注册 store（避免组件之外无法使用 store） */
export function setupStore(app: App) {
  app.use(pinia)
}

export { pinia }
