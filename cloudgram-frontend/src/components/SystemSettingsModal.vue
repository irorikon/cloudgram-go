<template>
  <BaseModal
    v-model="open"
    title="系统设置"
    subtitle="访客访问与系统信息"
    size="lg"
    :close-on-backdrop="!busy"
  >
    <div class="flex flex-col gap-4">
      <!-- 标签页 -->
      <div class="flex items-center gap-1 rounded-lg border border-[var(--border)] bg-[var(--surface-low)] p-1">
        <button
          v-for="tab in tabs"
          :key="tab.key"
          type="button"
          class="flex flex-1 cursor-pointer items-center justify-center gap-1.5 rounded-md px-3 py-1.5 text-xs font-medium transition-colors"
          :class="
            activeTab === tab.key
              ? 'bg-[var(--primary)]/15 text-[var(--primary)]'
              : 'text-[var(--text-secondary)] hover:bg-[var(--surface-high)] hover:text-[var(--text-primary)]'
          "
          @click="activeTab = tab.key"
        >
          <component :is="tab.icon" :size="13" />
          {{ tab.label }}
        </button>
      </div>

      <!-- 访客访问 -->
      <div v-if="activeTab === 'guest'" class="flex flex-col gap-4">
        <div
          class="flex items-start justify-between gap-3 rounded-lg border border-[var(--border)] bg-[var(--surface-low)] px-3 py-3"
        >
          <div class="min-w-0">
            <p class="flex items-center gap-1.5 text-xs font-medium text-[var(--text-primary)]">
              <Users :size="13" class="text-[var(--primary)]" />
              启用访客访问
            </p>
            <p class="mt-1 text-[11px] leading-relaxed text-[var(--text-muted)]">
              开启后，未登录的访客只能浏览、预览并下载指定频道中指定目录内的文件，目录之外的内容不会暴露；关闭后访客只能看到登录页。
            </p>
          </div>
          <button
            type="button"
            role="switch"
            :aria-checked="form.enabled"
            :disabled="busy"
            class="relative mt-0.5 inline-flex h-5 w-9 shrink-0 cursor-pointer items-center rounded-full transition-colors disabled:cursor-not-allowed disabled:opacity-40"
            :class="form.enabled ? 'bg-[var(--primary)]' : 'bg-[var(--surface-highest)]'"
            @click="form.enabled = !form.enabled"
          >
            <span
              class="inline-block h-4 w-4 transform rounded-full bg-[var(--surface)] shadow transition-transform"
              :class="form.enabled ? 'translate-x-[18px]' : 'translate-x-[2px]'"
            />
          </button>
        </div>

        <div class="flex flex-col gap-1.5">
          <label class="field-label" for="guest-channel">共享的 Telegram 频道</label>
          <select
            id="guest-channel"
            v-model.number="form.channelId"
            class="input"
            :disabled="busy || channelsLoading"
          >
            <option :value="0">{{ channelsLoading ? '加载频道中…' : '请选择频道' }}</option>
            <option v-for="item in channels" :key="item.channel_id" :value="item.channel_id">
              {{ item.name }}（#{{ item.channel_id }}）
            </option>
          </select>
          <p class="text-[11px] text-[var(--text-muted)]">
            访客只能看到该频道中的内容，其它频道完全不可见。
          </p>
        </div>

        <div class="flex flex-col gap-1.5">
          <label class="field-label" for="guest-directory">访客可浏览的目录（留空表示整个频道）</label>
          <input
            id="guest-directory"
            v-model.trim="form.directory"
            class="input font-mono"
            type="text"
            placeholder="/公共资料/项目文档"
            :disabled="busy"
          />
          <p class="text-[11px] text-[var(--text-muted)]">
            目录路径相对于所选频道的根目录，例如 <code class="font-mono">/公共资料</code>；留空时访客可浏览整个频道。
          </p>
        </div>

        <div
          v-if="savedGuest"
          class="flex flex-col gap-1.5 rounded-lg border border-[var(--border)] bg-[var(--surface-low)] px-3 py-2.5 text-[11px]"
        >
          <p class="flex items-center gap-1.5 text-[var(--text-secondary)]">
            <component
              :is="savedGuest.enabled ? CircleCheck : CircleSlash"
              :size="13"
              :class="savedGuest.enabled ? 'text-[var(--success)]' : 'text-[var(--text-muted)]'"
            />
            <span class="font-medium text-[var(--text-primary)]">
              当前生效：{{ savedGuest.enabled ? '已开启' : '未开启' }}
            </span>
            <span v-if="savedGuest.enabled" class="min-w-0 truncate text-[var(--text-muted)]">
              {{ savedSummary }}
            </span>
          </p>
          <p
            v-if="savedGuest.enabled && !savedGuest.directory_exists"
            class="flex items-start gap-1.5 text-[var(--warning)]"
          >
            <TriangleAlert :size="13" class="mt-0.5 shrink-0" />
            <span>配置的目录已不存在，访客接口当前会被拒绝，请重新选择目录或关闭访客访问。</span>
          </p>
          <p v-if="savedGuest.enabled" class="break-all text-[var(--text-muted)]">
            访客链接：<span class="font-mono text-[var(--text-secondary)]">{{ guestLink }}</span>
          </p>
        </div>

        <p
          v-if="formHint"
          class="flex items-start gap-1.5 rounded-md border border-[var(--danger)]/30 bg-[var(--danger)]/10 px-3 py-2 text-xs text-[var(--danger)]"
        >
          <TriangleAlert :size="14" class="mt-0.5 shrink-0" />
          <span class="break-words">{{ formHint }}</span>
        </p>
      </div>

      <!-- 系统设置：系统信息总览 -->
      <div v-else class="flex flex-col gap-3">
        <div class="rounded-lg border border-[var(--border)] bg-[var(--surface-low)] px-3 py-3">
          <dl class="flex flex-col gap-2 text-[11px]">
            <div class="flex items-center gap-3">
              <dt class="w-20 shrink-0 text-[var(--text-muted)]">当前账号</dt>
              <dd class="min-w-0 flex-1 truncate text-[var(--text-primary)]">
                {{ userStore.username || '未登录' }}
                <span class="ml-1 text-[var(--text-muted)]">（单用户系统）</span>
              </dd>
            </div>
            <div class="flex items-center gap-3">
              <dt class="w-20 shrink-0 text-[var(--text-muted)]">访问地址</dt>
              <dd class="min-w-0 flex-1 truncate font-mono text-[var(--text-secondary)]">
                {{ origin }}
              </dd>
            </div>
            <div class="flex items-center gap-3">
              <dt class="w-20 shrink-0 text-[var(--text-muted)]">访客访问</dt>
              <dd class="min-w-0 flex-1 text-[var(--text-secondary)]">
                {{ savedGuest?.enabled ? '已开启' : '未开启' }}
              </dd>
            </div>
            <div class="flex items-center gap-3">
              <dt class="w-20 shrink-0 text-[var(--text-muted)]">当前版本</dt>
              <dd class="min-w-0 flex-1 text-[var(--text-secondary)]">v{{ version }}</dd>
            </div>
          </dl>
        </div>

        <p class="text-[11px] leading-relaxed text-[var(--text-muted)]">
          用户名与密码请在「用户设置」中修改；项目的详细说明请查看
          <RouterLink class="text-[var(--primary)] hover:underline" to="/about" @click="open = false">
            关于 CloudGram
          </RouterLink>
          。
        </p>
      </div>
    </div>

    <template #footer>
      <button
        v-if="activeTab === 'guest' && savedGuest?.enabled"
        type="button"
        class="btn-secondary mr-auto"
        :disabled="busy"
        @click="copyGuestLink"
      >
        <Copy :size="13" />
        <span>复制访客链接</span>
      </button>
      <button type="button" class="btn-secondary" :disabled="busy" @click="open = false">关闭</button>
      <button
        v-if="activeTab === 'guest'"
        type="button"
        class="btn-primary"
        :disabled="busy || loading"
        @click="onSave"
      >
        <LoaderCircle v-if="saving" :size="13" class="animate-spin" />
        <Save v-else :size="13" />
        <span>{{ saving ? '保存中…' : '保存' }}</span>
      </button>
    </template>
  </BaseModal>
</template>

<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import type { Component } from 'vue'
import { RouterLink } from 'vue-router'
import {
  CircleCheck,
  CircleSlash,
  Copy,
  LoaderCircle,
  Save,
  SlidersHorizontal,
  TriangleAlert,
  Users,
} from 'lucide-vue-next'
import { version } from '../../package.json'
import { listChannels } from '@/api/channel'
import { getSystemSettings, updateSystemSettings } from '@/api/system'
import BaseModal from '@/components/BaseModal.vue'
import { useGuestStore } from '@/store/guest'
import { useUserStore } from '@/store/user'
import type { ChannelItem, SystemSettings } from '@/types'
import { errorMessage, toast } from '@/utils/toast'

type TabKey = 'guest' | 'system'

interface TabItem {
  key: TabKey
  label: string
  icon: Component
}

const tabs: TabItem[] = [
  { key: 'guest', label: '访客访问', icon: Users },
  { key: 'system', label: '系统信息', icon: SlidersHorizontal },
]

const open = defineModel<boolean>({ required: true })

const userStore = useUserStore()
const guestStore = useGuestStore()

const activeTab = ref<TabKey>('guest')
const setting = ref<SystemSettings | null>(null)
const channels = ref<ChannelItem[]>([])
const loading = ref(false)
const saving = ref(false)
const channelsLoading = ref(false)
const formHint = ref('')

const form = reactive({
  enabled: false,
  channelId: 0,
  directory: '',
})

const busy = computed(() => loading.value || saving.value)

const savedGuest = computed(() => setting.value?.guest ?? null)

const origin = window.location.origin

/** 访客入口地址：访客打开后直接进入只读浏览 */
const guestLink = `${origin}/`

/** 当前生效配置的可读描述 */
const savedSummary = computed(() => {
  const guest = savedGuest.value
  if (!guest) {
    return ''
  }
  const channel = guest.channel_name || (guest.channel_id ? `#${guest.channel_id}` : '未选择频道')
  const directory = guest.directory || '频道根目录'
  return `${channel} · ${directory}`
})

function applySetting(data: SystemSettings | null) {
  const guest = data?.guest
  form.enabled = Boolean(guest?.enabled)
  form.channelId = guest?.channel_id ?? 0
  form.directory = guest?.directory ?? ''
}

async function loadSetting() {
  loading.value = true
  formHint.value = ''
  try {
    const data = await getSystemSettings()
    setting.value = data
    applySetting(data)
  } catch (error) {
    setting.value = null
    formHint.value = errorMessage(error, '获取系统设置失败')
  } finally {
    loading.value = false
  }
}

async function loadChannels() {
  channelsLoading.value = true
  try {
    channels.value = (await listChannels()) ?? []
  } catch (error) {
    channels.value = []
    toast.error(errorMessage(error, '获取频道列表失败'))
  } finally {
    channelsLoading.value = false
  }
}

function validate(): string {
  if (!form.enabled) {
    return ''
  }
  if (!form.channelId) {
    return '请选择要共享的 Telegram 频道'
  }
  const directory = form.directory.trim()
  if (directory && !directory.startsWith('/')) {
    return '目录路径需以 / 开头，例如 /公共资料/项目文档'
  }
  return ''
}

async function onSave() {
  if (busy.value) {
    return
  }
  formHint.value = ''
  const message = validate()
  if (message) {
    formHint.value = message
    return
  }

  saving.value = true
  try {
    const saved = await updateSystemSettings({
      guest: {
        enabled: form.enabled,
        channel_id: form.channelId,
        directory: form.directory.trim(),
      },
    })
    setting.value = saved
    applySetting(saved)
    toast.success(saved.guest.enabled ? '访客访问已开启' : '系统设置已保存')
    // 同步访客状态缓存，退出登录后立即按最新配置生效
    void guestStore.load(true)
  } catch (error) {
    formHint.value = errorMessage(error, '保存系统设置失败')
  } finally {
    saving.value = false
  }
}

async function copyText(text: string): Promise<boolean> {
  try {
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(text)
      return true
    }
  } catch {
    // 非安全上下文（如内网 HTTP）或权限被拒绝时回退到 execCommand
  }
  try {
    const area = document.createElement('textarea')
    area.value = text
    area.style.position = 'fixed'
    area.style.top = '-1000px'
    area.style.opacity = '0'
    document.body.appendChild(area)
    area.select()
    const ok = document.execCommand('copy')
    document.body.removeChild(area)
    return ok
  } catch {
    return false
  }
}

async function copyGuestLink() {
  const ok = await copyText(guestLink)
  if (ok) {
    toast.success('访客链接已复制')
    return
  }
  toast.error(`复制失败，请手动复制：${guestLink}`)
}

watch(open, (visible) => {
  if (!visible) {
    return
  }
  activeTab.value = 'guest'
  formHint.value = ''
  setting.value = null
  form.enabled = false
  form.channelId = 0
  form.directory = ''
  void loadChannels()
  void loadSetting()
})
</script>
