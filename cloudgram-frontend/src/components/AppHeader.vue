<template>
  <header class="shrink-0 border-b border-[var(--border)] bg-[var(--surface)]">
    <div class="app-container flex h-14 items-center gap-3 px-4">
      <RouterLink to="/" class="flex shrink-0 items-center gap-2.5">
        <AppLogo class="h-8 w-8" />
        <span class="hidden flex-col leading-none sm:flex">
          <span class="text-sm font-semibold tracking-tight">CloudGram</span>
          <span class="mt-1 text-[10px] text-[var(--text-muted)]">Telegram Cloud Drive</span>
        </span>
      </RouterLink>

      <div class="min-w-0 flex-1" />

      <div
        v-if="isGuest"
        class="flex max-w-[220px] items-center gap-2 rounded-md border border-[var(--border)] bg-[var(--surface-low)] px-2.5 py-1.5 text-[11px] text-[var(--text-secondary)]"
        :title="guestScopeTitle"
      >
        <Lock :size="11" class="shrink-0 text-[var(--primary)]" />
        <span class="truncate">{{ guestStore.channelName || '访客访问' }}</span>
      </div>

      <div v-if="!isGuest" ref="switcherRef" class="relative">
        <button
          type="button"
          class="flex max-w-[220px] items-center gap-2 rounded-md border px-2.5 py-1.5 text-[11px] transition-colors"
          :class="
            channelStore.hasChannel
              ? 'border-[var(--border)] bg-[var(--surface-low)] text-[var(--text-secondary)] hover:border-[var(--border-subtle)]'
              : 'border-[var(--warning)]/30 bg-[var(--warning)]/10 text-[var(--warning)] hover:bg-[var(--warning)]/15'
          "
          :aria-expanded="switcherOpen"
          aria-haspopup="listbox"
          title="切换 / 管理 Telegram 频道"
          @click="toggleSwitcher"
        >
          <span
            class="h-1.5 w-1.5 shrink-0 rounded-full"
            :class="channelStore.hasChannel ? 'bg-[var(--success)]' : 'bg-[var(--warning)]'"
          />
          <span class="truncate">
            {{ channelStore.hasChannel ? channelStore.channel?.channelName : '未配置频道' }}
          </span>
          <ChevronsUpDown :size="12" class="shrink-0 opacity-60" />
        </button>

        <div
          v-if="switcherOpen"
          class="absolute right-0 z-40 mt-1.5 w-max min-w-[16rem] max-w-[min(24rem,calc(100vw-2rem))] overflow-hidden rounded-lg border border-[var(--border-subtle)] bg-[var(--surface)] shadow-xl shadow-black/50"
        >
          <div
            class="flex items-center gap-2 border-b border-[var(--border)] px-3 py-2 text-[10px] text-[var(--text-muted)]"
          >
            <span class="text-[11px] font-semibold text-[var(--text-secondary)]">切换频道</span>
            <span
              v-if="!channelsLoading"
              class="rounded-full bg-[var(--surface-high)] px-1.5 py-0.5 tabular-nums"
            >
              {{ channels.length }}
            </span>
            <button
              type="button"
              class="btn-icon ml-auto !h-6 !w-6"
              title="刷新频道列表"
              :disabled="channelsLoading"
              @click="loadChannels"
            >
              <RefreshCw :size="12" :class="channelsLoading ? 'animate-spin' : ''" />
            </button>
          </div>

          <div
            v-if="channelsLoading"
            class="flex items-center justify-center gap-2 bg-[var(--surface-low)] py-5 text-xs text-[var(--text-muted)]"
          >
            <LoaderCircle :size="14" class="animate-spin" />
            加载中…
          </div>
          <div
            v-else-if="channels.length === 0"
            class="flex flex-col items-center gap-1.5 bg-[var(--surface-low)] px-4 py-6 text-center"
          >
            <span
              class="flex h-9 w-9 items-center justify-center rounded-full bg-[var(--surface-high)] text-[var(--text-muted)]"
            >
              <Server :size="17" />
            </span>
            <p class="text-xs text-[var(--text-secondary)]">还没有配置任何 Telegram 频道</p>
            <p class="text-[10px] text-[var(--text-muted)]">添加频道后即可上传文件</p>
          </div>
          <ul
            v-else
            class="flex max-h-72 flex-col gap-0.5 overflow-y-auto p-1.5"
            role="listbox"
          >
            <li
              v-for="item in channels"
              :key="item.channel_id"
              role="option"
              :aria-selected="item.channel_id === activeChannelId"
            >
              <button
                type="button"
                class="flex w-full cursor-pointer items-center gap-2.5 rounded-md px-2 py-2 text-left transition-colors"
                :class="
                  item.channel_id === activeChannelId
                    ? 'bg-[var(--primary)]/10'
                    : 'hover:bg-[var(--surface-high)]'
                "
                :title="`${item.name}（#${item.channel_id}）`"
                @click="onSwitch(item)"
              >
                <span
                  class="flex h-7 w-7 shrink-0 items-center justify-center rounded-full text-[11px] leading-none font-semibold uppercase"
                  :class="
                    item.channel_id === activeChannelId
                      ? 'bg-[var(--primary)]/15 text-[var(--primary)]'
                      : 'bg-[var(--surface-high)] text-[var(--text-secondary)]'
                  "
                >
                  {{ initialOf(item.name) }}
                </span>

                <span class="min-w-0 flex-1">
                  <span class="flex min-w-0 items-center gap-1.5">
                    <span class="truncate text-xs font-medium text-[var(--text-primary)]">
                      {{ item.name }}
                    </span>
                    <span
                      v-if="item.channel_id === activeChannelId"
                      class="inline-flex shrink-0 items-center gap-1 rounded bg-[var(--primary)]/15 px-1.5 py-0.5 text-[10px] font-medium text-[var(--primary)]"
                    >
                      <span class="h-1 w-1 rounded-full bg-[var(--primary)]" />
                      使用中
                    </span>
                    <span
                      v-if="item.limited"
                      class="shrink-0 rounded bg-[var(--warning)]/15 px-1.5 py-0.5 text-[10px] font-medium text-[var(--warning)]"
                      title="该频道消息数接近上限（98 万+），建议新建频道存放新文件"
                    >
                      接近上限
                    </span>
                  </span>
                  <span
                    class="mt-1 flex flex-wrap items-center gap-x-1.5 font-mono text-[10px] text-[var(--text-muted)]"
                  >
                    <span class="whitespace-nowrap">#{{ item.channel_id }}</span>
                    <span v-if="item.message_id" class="whitespace-nowrap">
                      · 消息位置 {{ item.message_id }}
                    </span>
                  </span>
                </span>

                <Check
                  v-if="item.channel_id === activeChannelId"
                  :size="14"
                  class="shrink-0 text-[var(--primary)]"
                />
              </button>
            </li>
          </ul>

          <div
            v-if="!channelsLoading && channels.length > 0"
            class="border-t border-[var(--border)] px-3 py-1.5 text-[10px] text-[var(--text-muted)]"
          >
            每个频道目录相互独立，切换后文件列表会随之变化
          </div>

          <div class="border-t border-[var(--border)] p-1.5">
            <button
              v-if="!channelsLoading && channels.length === 0"
              type="button"
              class="btn-primary w-full"
              @click="openManage"
            >
              <Plus :size="13" />
              <span>新建频道</span>
            </button>
            <button
              v-else
              type="button"
              class="btn-secondary w-full"
              @click="openManage"
            >
              <Settings :size="13" />
              <span>新建 / 管理频道</span>
            </button>
          </div>
        </div>
      </div>

      <button
        v-if="!isGuest"
        type="button"
        class="btn-icon hidden sm:inline-flex"
        title="刷新登录状态"
        :disabled="refreshing"
        @click="onRefreshToken"
      >
        <RefreshCw :size="15" :class="refreshing ? 'animate-spin' : ''" />
      </button>

      <button
        type="button"
        class="btn-icon"
        :title="theme === 'dark' ? '切换到亮色模式' : '切换到暗色模式'"
        :aria-label="theme === 'dark' ? '切换到亮色模式' : '切换到暗色模式'"
        @click="toggleTheme"
      >
        <Sun v-if="theme === 'dark'" :size="15" />
        <Moon v-else :size="15" />
      </button>

      <button
        v-if="isGuest"
        type="button"
        class="btn-primary"
        title="登录后可管理文件与频道"
        @click="goLogin"
      >
        <LogIn :size="13" />
        <span>登录</span>
      </button>

      <template v-else>
        <div class="hidden h-6 w-px bg-[var(--border)] sm:block" />

        <div class="flex shrink-0 items-center gap-2">
          <div ref="userMenuRef" class="relative">
            <button
              type="button"
              class="flex items-center gap-2 rounded-md px-1 py-0.5 transition-colors hover:bg-[var(--surface-high)]"
              :class="userMenuOpen ? 'bg-[var(--surface-high)]' : ''"
              :aria-expanded="userMenuOpen"
              aria-haspopup="menu"
              title="用户设置"
              @click="toggleUserMenu"
            >
              <span
                class="flex h-7 w-7 items-center justify-center rounded-full bg-[var(--surface-high)] text-[11px] font-semibold text-[var(--primary)] uppercase"
                :title="userStore.username"
              >
                {{ initial }}
              </span>
              <span class="hidden max-w-[120px] truncate text-xs text-[var(--text-secondary)] md:inline">
                {{ userStore.username || '未登录' }}
              </span>
              <ChevronsUpDown :size="12" class="shrink-0 opacity-60" />
            </button>

            <div
              v-if="userMenuOpen"
              class="absolute right-0 z-40 mt-1.5 w-max min-w-full overflow-hidden rounded-lg border border-[var(--border-subtle)] bg-[var(--surface)] p-1 shadow-xl shadow-black/50"
              role="menu"
            >
              <button type="button" class="menu-item" role="menuitem" @click="openAccount">
                <UserCog :size="13" />
                用户设置
              </button>
              <button type="button" class="menu-item" role="menuitem" @click="openSystemSettings">
                <SlidersHorizontal :size="13" />
                系统设置
              </button>
            </div>
          </div>

          <button type="button" class="btn-icon" title="退出登录" @click="onLogout">
            <LogOut :size="15" />
          </button>
        </div>
      </template>

      <AccountModal v-model="accountOpen" />
      <SystemSettingsModal v-model="systemSettingsOpen" />
    </div>
  </header>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import {
  Check,
  ChevronsUpDown,
  LoaderCircle,
  Lock,
  LogIn,
  LogOut,
  Moon,
  Plus,
  RefreshCw,
  Server,
  Settings,
  SlidersHorizontal,
  Sun,
  UserCog,
} from 'lucide-vue-next'
import { listChannels } from '@/api/channel'
import { logout as logoutApi, refreshToken } from '@/api/auth'
import AccountModal from '@/components/AccountModal.vue'
import AppLogo from '@/components/AppLogo.vue'
import SystemSettingsModal from '@/components/SystemSettingsModal.vue'
import { useChannelStore } from '@/store/channel'
import { useGuestStore } from '@/store/guest'
import { useUserStore } from '@/store/user'
import type { ChannelItem } from '@/types'
import { useTheme } from '@/utils/theme'
import { errorMessage, toast } from '@/utils/toast'

const emit = defineEmits<{
  (e: 'openChannel'): void
}>()

const userStore = useUserStore()
const channelStore = useChannelStore()
const guestStore = useGuestStore()
const route = useRoute()
const router = useRouter()
const { theme, toggleTheme } = useTheme()

const refreshing = ref(false)
const accountOpen = ref(false)
const systemSettingsOpen = ref(false)

/** 未登录用户进入首页即为访客只读浏览（路由守卫已确认访客访问开启） */
const isGuest = computed(() => !userStore.isLoggedIn)

/** 访客可浏览范围的说明，用于悬浮提示 */
const guestScopeTitle = computed(() => {
  const channel = guestStore.channelName || '访客频道'
  const scope = guestStore.directory ? `目录 ${guestStore.directory}` : '整个频道'
  return `访客只读浏览：${channel} · ${scope}`
})

/** 用户下拉菜单（用户设置 / 系统设置） */
const userMenuRef = ref<HTMLElement | null>(null)
const userMenuOpen = ref(false)

const initial = computed(() => (userStore.username || '?').slice(0, 1).toUpperCase())

const activeChannelId = computed(() => channelStore.channel?.channelId ?? 0)

/** 频道名称首字符，用作列表里的圆形头像 */
function initialOf(name: string) {
  return (name.trim().slice(0, 1) || '#').toUpperCase()
}

const switcherRef = ref<HTMLElement | null>(null)
const switcherOpen = ref(false)
const channelsLoading = ref(false)
const channels = ref<ChannelItem[]>([])

async function loadChannels() {
  channelsLoading.value = true
  try {
    channels.value = (await listChannels()) ?? []
  } catch (error) {
    toast.error(errorMessage(error, '获取频道列表失败'))
    channels.value = []
  } finally {
    channelsLoading.value = false
  }
}

function toggleSwitcher() {
  switcherOpen.value = !switcherOpen.value
  if (switcherOpen.value) {
    userMenuOpen.value = false
    void loadChannels()
  }
}

function closeSwitcher() {
  switcherOpen.value = false
}

function toggleUserMenu() {
  userMenuOpen.value = !userMenuOpen.value
  if (userMenuOpen.value) {
    closeSwitcher()
  }
}

function closeUserMenu() {
  userMenuOpen.value = false
}

function openAccount() {
  closeUserMenu()
  accountOpen.value = true
}

function openSystemSettings() {
  closeUserMenu()
  systemSettingsOpen.value = true
}

function goLogin() {
  void router.push({
    name: 'login',
    query: {
      // login=1 表示用户主动要求登录，避免被访客访问的自动跳转拦回文件列表
      login: '1',
      ...(route.fullPath && route.fullPath !== '/' ? { redirect: route.fullPath } : {}),
    },
  })
}

function onSwitch(item: ChannelItem) {
  switcherOpen.value = false
  if (item.channel_id === activeChannelId.value) {
    return
  }
  channelStore.setChannel(
    item.channel_id,
    item.name || String(item.channel_id),
    item.message_id,
    item.limited
  )
  toast.success(`已切换到频道「${item.name}」`)
}

function openManage() {
  closeSwitcher()
  emit('openChannel')
}

function onDocumentPointerDown(event: PointerEvent) {
  const target = event.target as Node | null
  if (switcherOpen.value && target && switcherRef.value && !switcherRef.value.contains(target)) {
    closeSwitcher()
  }
  if (userMenuOpen.value && target && userMenuRef.value && !userMenuRef.value.contains(target)) {
    closeUserMenu()
  }
}

function onDocumentKeydown(event: KeyboardEvent) {
  if (event.key === 'Escape') {
    closeSwitcher()
    closeUserMenu()
  }
}

onMounted(() => {
  document.addEventListener('pointerdown', onDocumentPointerDown)
  document.addEventListener('keydown', onDocumentKeydown)
})

onBeforeUnmount(() => {
  document.removeEventListener('pointerdown', onDocumentPointerDown)
  document.removeEventListener('keydown', onDocumentKeydown)
})

async function onRefreshToken() {
  if (refreshing.value) {
    return
  }
  refreshing.value = true
  try {
    await refreshToken()
    toast.success('登录状态已刷新')
  } catch (error) {
    toast.error(errorMessage(error, '刷新登录状态失败'))
  } finally {
    refreshing.value = false
  }
}

async function onLogout() {
  try {
    // 通知后端把当前令牌加入黑名单，失败时仍继续退出本地登录
    await logoutApi()
  } catch {
    // 忽略：令牌可能已过期或已被其他修改作废
  }
  userStore.logout()
  toast.info('已退出登录')
}
</script>
