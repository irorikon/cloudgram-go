<template>
  <div class="flex h-full flex-col bg-[var(--canvas)]">
    <AppHeader />

    <main class="flex min-h-0 flex-1 flex-col">
      <div class="border-b border-[var(--border)] bg-[var(--surface-low)]">
        <div class="app-container flex flex-wrap items-center gap-2 px-3 py-2 sm:px-4">
          <div class="flex min-w-0 items-center gap-2">
            <RouterLink to="/" class="btn-icon" title="返回文件列表" aria-label="返回文件列表">
              <ArrowLeft :size="15" />
            </RouterLink>
            <span
              class="flex h-7 w-7 shrink-0 items-center justify-center rounded-md bg-[var(--surface-high)] text-[var(--text-secondary)]"
            >
              <Trash2 :size="14" />
            </span>
            <span class="text-xs font-medium text-[var(--text-primary)]">回收站</span>
            <span
              class="rounded-full bg-[var(--surface-high)] px-1.5 py-0.5 text-[10px] tabular-nums text-[var(--text-secondary)]"
            >
              {{ items.length }}
            </span>
            <span v-if="channelName" class="truncate text-[11px] text-[var(--text-muted)]">
              · 频道「{{ channelName }}」
            </span>
          </div>

          <div class="ml-auto flex shrink-0 flex-wrap items-center justify-end gap-2">
            <label
              class="flex cursor-pointer items-center gap-1.5 text-[11px] text-[var(--text-secondary)]"
              title="彻底删除时尝试删除 Telegram 中的分片消息；Bot 只能删除 48 小时内发送的消息，更早的消息会被跳过并在完成后提示"
            >
              <input v-model="deleteWithTg" type="checkbox" class="h-3.5 w-3.5" :disabled="busy" />
              同时清理 Telegram 消息
            </label>
            <button
              type="button"
              class="btn-icon"
              title="刷新回收站"
              :disabled="loading"
              @click="loadTrash"
            >
              <RefreshCw :size="14" :class="loading ? 'animate-spin' : ''" />
            </button>
            <button
              type="button"
              class="btn-danger"
              :disabled="busy || loading || items.length === 0"
              @click="askClear"
            >
              <Trash2 :size="13" />
              清空回收站
            </button>
          </div>
        </div>
      </div>

      <div class="min-h-0 flex-1 overflow-y-auto">
        <div class="app-container flex min-h-full flex-col px-3 py-3 sm:px-4">
          <div
            class="flex min-h-0 flex-1 flex-col overflow-hidden rounded-lg border border-[var(--border)] bg-[var(--surface)]"
          >
            <div v-if="loading" class="divide-y divide-[var(--border-muted)]">
              <div v-for="n in 5" :key="n" class="flex items-center gap-3 px-3 py-3">
                <div class="h-8 w-8 animate-pulse rounded-lg bg-[var(--surface-high)]" />
                <div
                  class="h-3 animate-pulse rounded bg-[var(--surface-high)]"
                  :style="{ width: `${30 + n * 8}%` }"
                />
              </div>
            </div>

            <div
              v-else-if="error"
              class="flex flex-1 flex-col items-center justify-center gap-3 px-4 py-14 text-center"
            >
              <TriangleAlert :size="26" class="text-[var(--danger)]" />
              <div class="text-xs text-[var(--danger)]">{{ error }}</div>
              <button type="button" class="btn-secondary" @click="loadTrash">
                <RefreshCw :size="13" />
                重新加载
              </button>
            </div>

            <div
              v-else-if="items.length === 0"
              class="flex flex-1 flex-col items-center justify-center gap-2 px-4 py-16 text-center"
            >
              <span class="flex h-12 w-12 items-center justify-center rounded-full bg-[var(--surface-low)]">
                <Trash2 :size="22" class="text-[var(--text-muted)] opacity-70" />
              </span>
              <p class="text-xs text-[var(--text-secondary)]">回收站是空的</p>
              <p class="text-[11px] text-[var(--text-muted)]">
                在文件列表中删除的项目会先移入这里，可随时恢复或彻底删除
              </p>
              <RouterLink to="/" class="btn-secondary mt-1">
                <ArrowLeft :size="13" />
                返回文件列表
              </RouterLink>
            </div>

            <ul v-else class="divide-y divide-[var(--border-muted)]">
              <li
                v-for="item in items"
                :key="item.id"
                class="flex items-center gap-3 px-3 py-2.5 transition-colors hover:bg-[var(--surface-low)]"
              >
                <span
                  class="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg border border-[var(--border)] bg-[var(--surface-low)]"
                >
                  <component :is="kindOf(item).icon" :size="15" :class="kindOf(item).color" />
                </span>

                <div class="flex min-w-0 flex-1 flex-col">
                  <span class="truncate text-xs text-[var(--text-primary)]" :title="item.name">
                    {{ item.name }}
                  </span>
                  <span class="truncate text-[10px] text-[var(--text-muted)]">
                    {{ kindOf(item).label }}
                    <template v-if="!item.is_dir"> · {{ formatSize(item.size) }}</template>
                    · 移入于 {{ formatDate(item.trashed_at) }}
                  </span>
                </div>

                <div class="flex shrink-0 items-center gap-1">
                  <button
                    type="button"
                    class="btn-secondary !h-7 !px-2 !py-0"
                    :disabled="busy"
                    :title="`恢复「${item.name}」`"
                    @click="onRestore(item)"
                  >
                    <RotateCcw :size="12" />
                    恢复
                  </button>
                  <button
                    type="button"
                    class="btn-danger !h-7 !px-2 !py-0"
                    :disabled="busy"
                    :title="`彻底删除「${item.name}」`"
                    @click="askPurge(item)"
                  >
                    <Trash2 :size="12" />
                    彻底删除
                  </button>
                </div>
              </li>
            </ul>
          </div>
        </div>
      </div>
    </main>

    <AppFooter :summary="trashSummary" />

    <BaseModal
      :model-value="confirm !== null"
      :title="confirm?.mode === 'all' ? '清空回收站' : '彻底删除'"
      :subtitle="confirmSubtitle"
      size="sm"
      :close-on-backdrop="!busy"
      @update:model-value="onModalToggle"
    >
      <div class="flex flex-col gap-3">
        <div
          class="flex items-start gap-2.5 rounded-lg border border-[var(--danger)]/30 bg-[var(--danger)]/10 px-3 py-2.5"
        >
          <TriangleAlert :size="15" class="mt-0.5 shrink-0 text-[var(--danger)]" />
          <div class="text-xs leading-relaxed text-[var(--text-secondary)]">
            <template v-if="confirm?.mode === 'all'">
              将彻底删除回收站中的
              <span class="font-semibold text-[var(--text-primary)]">{{ items.length }}</span>
              个条目（含文件夹内的子项），
            </template>
            <template v-else>
              将彻底删除「<span class="font-semibold text-[var(--text-primary)]">{{ confirm?.item?.name }}</span>」
              <template v-if="confirm?.item?.is_dir">及其全部子项</template>，
            </template>
            <span class="text-[var(--danger)]">此操作不可恢复</span>。
          </div>
        </div>
        <p v-if="deleteWithTg" class="text-[11px] leading-relaxed text-[var(--text-muted)]">
          已勾选「同时清理 Telegram 消息」：会尝试删除对应的 Telegram 分片消息。Bot 只能删除 48
          小时内发送的消息，更早的消息会自动跳过，并在完成后提示数量。
        </p>
      </div>

      <template #footer>
        <button type="button" class="btn-secondary" :disabled="busy" @click="confirm = null">
          取消
        </button>
        <button type="button" class="btn-danger" :disabled="busy" @click="onConfirm">
          <LoaderCircle v-if="busy" :size="13" class="animate-spin" />
          <Trash2 v-else :size="13" />
          <span>{{ busy ? '处理中…' : confirm?.mode === 'all' ? '清空回收站' : '彻底删除' }}</span>
        </button>
      </template>
    </BaseModal>
  </div>
</template>


<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { RouterLink } from 'vue-router'
import { ArrowLeft, LoaderCircle, RefreshCw, RotateCcw, Trash2, TriangleAlert } from 'lucide-vue-next'
import AppFooter from '@/components/AppFooter.vue'
import AppHeader from '@/components/AppHeader.vue'
import BaseModal from '@/components/BaseModal.vue'
import { listChannels } from '@/api/channel'
import { clearTrash, getTrashList, purgeTrashFile, restoreTrashFile } from '@/api/file'
import { useChannelStore } from '@/store/channel'
import { resolveFileKind } from '@/utils/fileType'
import { formatDate, formatSize } from '@/utils/format'
import { errorMessage, notifyTelegramCleanup, toast } from '@/utils/toast'
import type { ChannelItem, FileItem } from '@/types'

interface ConfirmState {
  mode: 'one' | 'all'
  item?: FileItem
}

const channelStore = useChannelStore()

const items = ref<FileItem[]>([])
const loading = ref(false)
const error = ref('')
const busy = ref(false)
const deleteWithTg = ref(false)
const confirm = ref<ConfirmState | null>(null)
const channelReady = ref(false)

const channelId = computed(() => channelStore.channel?.channelId ?? 0)
const channelName = computed(() => channelStore.channel?.channelName ?? '')

const trashSummary = computed(() => {
  const folders = items.value.filter((item) => item.is_dir).length
  return `回收站 · ${folders} 个文件夹 · ${items.value.length - folders} 个文件`
})

const confirmSubtitle = computed(() =>
  confirm.value?.mode === 'all' ? `共 ${items.value.length} 个条目` : (confirm.value?.item?.name ?? '')
)

function kindOf(item: FileItem) {
  return resolveFileKind(item.is_dir, item.name, item.mime_type)
}

/** 用服务端频道列表校准当前频道，本地缓存的频道仍存在则保留，否则回退到第一个频道 */
async function ensureChannel() {
  try {
    const list = (await listChannels()) ?? []
    const current = channelStore.channel
    const matched = current
      ? list.find((item: ChannelItem) => item.channel_id === current.channelId)
      : undefined
    const target = matched ?? list[0]
    if (target) {
      channelStore.setChannel(
        target.channel_id,
        target.name || String(target.channel_id),
        target.message_id,
        target.limited
      )
    } else {
      channelStore.clearChannel()
    }
  } catch {
    // 频道列表获取失败时沿用本地缓存的频道
  } finally {
    channelReady.value = true
    void loadTrash()
  }
}

async function loadTrash() {
  if (!channelReady.value) {
    return
  }
  const id = channelId.value
  if (!id) {
    items.value = []
    error.value = '还没有可用的 Telegram 频道，请先在首页配置频道后再使用回收站'
    return
  }
  loading.value = true
  error.value = ''
  try {
    const list = await getTrashList(id)
    if (id !== channelId.value) {
      return
    }
    items.value = Array.isArray(list) ? list : []
  } catch (err) {
    if (id !== channelId.value) {
      return
    }
    items.value = []
    error.value = errorMessage(err, '加载回收站失败')
  } finally {
    loading.value = false
  }
}

async function onRestore(item: FileItem) {
  if (busy.value) {
    return
  }
  busy.value = true
  try {
    const restored = await restoreTrashFile(item.id)
    if (restored && restored.name && restored.name !== item.name) {
      toast.info(`「${item.name}」已恢复，因同名冲突重命名为「${restored.name}」`)
    } else {
      toast.success(`已恢复「${item.name}」`)
    }
    await loadTrash()
  } catch (err) {
    toast.error(errorMessage(err, `恢复「${item.name}」失败`))
  } finally {
    busy.value = false
  }
}

function askPurge(item: FileItem) {
  confirm.value = { mode: 'one', item }
}

function askClear() {
  confirm.value = { mode: 'all' }
}

function onModalToggle(open: boolean) {
  if (!open) {
    confirm.value = null
  }
}

async function onConfirm() {
  const target = confirm.value
  if (!target || busy.value) {
    return
  }
  busy.value = true
  try {
    if (target.mode === 'all') {
      if (!channelId.value) {
        return
      }
      const result = await clearTrash(channelId.value, deleteWithTg.value)
      toast.success(`回收站已清空，共彻底删除 ${result.deleted_files} 条记录`)
      notifyTelegramCleanup(result.telegram)
    } else if (target.item) {
      const result = await purgeTrashFile(target.item.id, deleteWithTg.value)
      toast.success(`已彻底删除「${target.item.name}」（含子项共 ${result.deleted_files} 条记录）`)
      notifyTelegramCleanup(result.telegram)
    }
    confirm.value = null
    await loadTrash()
  } catch (err) {
    toast.error(errorMessage(err, '彻底删除失败'))
  } finally {
    busy.value = false
  }
}

/** 切换频道后回收站内容随之变化，重新加载 */
watch(channelId, (id, old) => {
  if (!channelReady.value || !id || id === old) {
    return
  }
  confirm.value = null
  void loadTrash()
})

onMounted(() => {
  void ensureChannel()
})
</script>

