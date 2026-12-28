import { ref } from 'vue'

export type Theme = 'light' | 'dark'

/** 与 index.html 首屏脚本使用同一个 localStorage 键 */
export const THEME_STORAGE_KEY = 'cloudgram-theme'

const LIGHT_QUERY = '(prefers-color-scheme: light)'

const media = window.matchMedia(LIGHT_QUERY)

/** 当前生效的主题（默认跟随设备系统外观） */
export const theme = ref<Theme>('dark')

let initialized = false

function systemTheme(): Theme {
  return media.matches ? 'light' : 'dark'
}

function readStoredTheme(): Theme | null {
  try {
    const value = localStorage.getItem(THEME_STORAGE_KEY)
    return value === 'light' || value === 'dark' ? value : null
  } catch {
    // 隐私模式等场景可能禁用 localStorage
    return null
  }
}

function applyTheme(value: Theme) {
  document.documentElement.dataset.theme = value
}

/** 在 main.ts 中注册：初始化主题并监听系统外观变化 */
export function initTheme() {
  if (initialized) {
    return
  }
  initialized = true
  theme.value = readStoredTheme() ?? systemTheme()
  applyTheme(theme.value)
  // 用户未手动选择过主题时，跟随系统外观实时切换
  media.addEventListener('change', () => {
    if (readStoredTheme()) {
      return
    }
    theme.value = systemTheme()
    applyTheme(theme.value)
  })
}

export function useTheme() {
  function setTheme(value: Theme) {
    theme.value = value
    applyTheme(value)
    try {
      localStorage.setItem(THEME_STORAGE_KEY, value)
    } catch {
      // 写入失败时仅本次会话生效
    }
  }

  function toggleTheme() {
    setTheme(theme.value === 'dark' ? 'light' : 'dark')
  }

  return { theme, setTheme, toggleTheme }
}
