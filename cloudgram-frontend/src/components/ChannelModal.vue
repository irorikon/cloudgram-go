<template>
  <BaseModal
    v-model="open"
    title="频道管理"
    subtitle="每个频道对应一个 Telegram 频道，文件目录互相独立"
    size="xl"
    :close-on-backdrop="!busy"
  >
    <div class="flex flex-col gap-4">
      <!-- 当前使用的频道 -->
      <div
        class="flex items-center gap-3 rounded-lg border px-3 py-2.5"
        :class="
          channelStore.hasChannel
            ? 'border-[var(--border)] bg-[var(--surface-low)]'
            : 'border-[var(--warning)]/30 bg-[var(--warning)]/10'
        "
      >
        <span
          class="flex h-8 w-8 shrink-0 items-center justify-center rounded-full"
          :class="
            channelStore.hasChannel
              ? 'bg-[var(--primary)]/15 text-[var(--primary)]'
              : 'bg-[var(--warning)]/15 text-[var(--warning)]'
          "
        >
          <Megaphone v-if="channelStore.hasChannel" :size="15" />
          <TriangleAlert v-else :size="15" />
        </span>
        <div class="min-w-0 flex-1">
          <div class="text-[10px] tracking-wide text-[var(--text-muted)]">当前频道</div>
          <div v-if="channelStore.hasChannel" class="mt-0.5 flex min-w-0 items-center gap-2">
            <span class="truncate text-xs font-medium" :title="channelStore.channel?.channelName">
              {{ channelStore.channel?.channelName }}
            </span>
            <span
              class="shrink-0 rounded bg-[var(--surface-high)] px-1.5 py-0.5 font-mono text-[10px] text-[var(--text-secondary)]"
            >
              #{{ channelStore.channel?.channelId }}
            </span>
          </div>
          <div v-else class="mt-0.5 text-xs font-medium text-[var(--warning)]">
            尚未选择频道，上传文件前请先添加并启用一个频道
          </div>
        </div>
        <span
          v-if="channelStore.hasChannel"
          class="inline-flex shrink-0 items-center gap-1 rounded-full bg-[var(--primary)]/15 px-2 py-0.5 text-[10px] font-medium text-[var(--primary)]"
        >
          <span class="h-1 w-1 rounded-full bg-[var(--primary)]" />
          使用中
        </span>
      </div>

      <!-- 添加频道 -->
      <section class="rounded-lg border border-[var(--border)] bg-[var(--surface-low)] p-3">
        <div class="mb-2.5 flex items-center gap-2">
          <span
            class="flex h-6 w-6 shrink-0 items-center justify-center rounded-md bg-[var(--primary)]/15 text-[var(--primary)]"
          >
            <Plus :size="14" />
          </span>
          <h3 class="text-xs font-semibold text-[var(--text-primary)]">添加频道</h3>
          <span class="ml-auto text-[10px] text-[var(--text-muted)]">
            需先将机器人加入频道并设为管理员
          </span>
        </div>

        <form class="grid grid-cols-1 gap-2 sm:grid-cols-[1fr_1fr_auto]" @submit.prevent="onCreate">
          <div class="flex flex-col gap-1">
            <label class="field-label" for="channel-new-id">频道 ID</label>
            <input
              id="channel-new-id"
              v-model.trim="newChannelId"
              class="input font-mono"
              type="text"
              inputmode="numeric"
              autocomplete="off"
              placeholder="-1001234567890"
              :disabled="busy"
            />
          </div>
          <div class="flex flex-col gap-1">
            <label class="field-label" for="channel-new-name">频道名称</label>
            <input
              id="channel-new-name"
              v-model.trim="newChannelName"
              class="input"
              type="text"
              autocomplete="off"
              placeholder="例如：影音资料库"
              :disabled="busy"
            />
          </div>
          <div class="flex items-end">
            <button
              type="submit"
              class="btn-primary h-[34px] w-full sm:w-auto"
              :disabled="busy || !newChannelId || !newChannelName"
            >
              <LoaderCircle v-if="creating" :size="13" class="animate-spin" />
              <Plus v-else :size="13" />
              <span>添加</span>
            </button>
          </div>
        </form>

        <p class="mt-2 text-[11px] text-[var(--text-muted)]">
          频道 ID 为数字形式的超级群 ID（通常以 -100 开头），可在 Telegram 频道链接或机器人日志中获取。
        </p>
        <p
          v-if="formHint"
          class="mt-2 flex items-start gap-1.5 rounded-md border border-[var(--danger)]/30 bg-[var(--danger)]/10 px-2.5 py-2 text-[11px] text-[var(--danger)]"
        >
          <TriangleAlert :size="13" class="mt-px shrink-0" />
          <span class="break-words">{{ formHint }}</span>
        </p>
      </section>

      <!-- 频道列表 -->
      <section class="flex flex-col gap-2">
        <div class="flex items-center gap-2">
          <h3 class="text-xs font-semibold text-[var(--text-secondary)]">已配置频道</h3>
          <span
            class="rounded-full bg-[var(--surface-high)] px-1.5 py-0.5 text-[10px] text-[var(--text-muted)] tabular-nums"
          >
            {{ channels.length }}
          </span>
          <button
            type="button"
            class="btn-icon ml-auto !h-6 !w-6"
            title="刷新频道列表"
            :disabled="loading || busy"
            @click="loadChannels"
          >
            <RefreshCw :size="13" :class="loading ? 'animate-spin' : ''" />
          </button>
        </div>

        <div v-if="loading" class="flex flex-col gap-2">
          <div
            v-for="n in 2"
            :key="n"
            class="h-[58px] animate-pulse rounded-lg border border-[var(--border)] bg-[var(--surface-low)]"
          />
        </div>

        <div
          v-else-if="channels.length === 0"
          class="flex flex-col items-center gap-2 rounded-lg border border-dashed border-[var(--border-subtle)] bg-[var(--surface-low)] px-4 py-8 text-center"
        >
          <span
            class="flex h-10 w-10 items-center justify-center rounded-full bg-[var(--surface-high)] text-[var(--text-muted)]"
          >
            <Server :size="18" />
          </span>
          <p class="text-xs text-[var(--text-secondary)]">还没有配置任何 Telegram 频道</p>
          <p class="text-[11px] text-[var(--text-muted)]">
            填写上方表单添加第一个频道，之后即可开始上传文件
          </p>
        </div>

        <ul v-else class="flex max-h-72 flex-col gap-2 overflow-y-auto pr-0.5">
          <li
            v-for="channel in channels"
            :key="channel.channel_id"
            class="rounded-lg border px-3 py-2.5 transition-colors"
            :class="
              activeId === channel.channel_id
                ? 'border-[var(--primary)]/30 bg-[var(--primary)]/5'
                : 'border-[var(--border)] bg-[var(--surface-low)] hover:border-[var(--border-subtle)]'
            "
          >
            <!-- 行内重命名 -->
            <div v-if="editingId === channel.channel_id" class="flex items-center gap-2">
              <input
                id="channel-rename-input"
                v-model.trim="editingName"
                class="input min-w-0 flex-1 py-1 text-xs"
                type="text"
                placeholder="频道名称"
                :disabled="busy"
                @keydown.enter.prevent="onSaveEdit(channel.channel_id)"
                @keydown.esc.stop.prevent="cancelEdit"
              />
              <button
                type="button"
                class="btn-primary !h-7 !px-2 !py-0"
                :disabled="busy || !editingName"
                @click="onSaveEdit(channel.channel_id)"
              >
                <LoaderCircle v-if="savingEdit" :size="12" class="animate-spin" />
                <span>保存</span>
              </button>
              <button
                type="button"
                class="btn-secondary !h-7 !px-2 !py-0"
                :disabled="busy"
                @click="cancelEdit"
              >
                取消
              </button>
            </div>

            <!-- 行内删除确认 -->
            <div v-else-if="confirmDeleteId === channel.channel_id" class="flex items-center gap-2">
              <TriangleAlert :size="15" class="shrink-0 text-[var(--danger)]" />
              <div class="min-w-0 flex-1">
                <div class="truncate text-[11px] font-medium text-[var(--text-primary)]">
                  确定删除频道「{{ channel.name }}」？
                </div>
                <div class="mt-0.5 text-[10px] text-[var(--text-muted)]">
                  {{ deleteHint(channel) }}
                </div>
              </div>
              <button
                type="button"
                class="btn-danger !h-7 !px-2 !py-0"
                :disabled="busy"
                @click="onDelete(channel)"
              >
                <LoaderCircle
                  v-if="deletingId === channel.channel_id"
                  :size="12"
                  class="animate-spin"
                />
                <span>删除</span>
              </button>
              <button
                type="button"
                class="btn-secondary !h-7 !px-2 !py-0"
                :disabled="busy"
                @click="cancelDelete"
              >
                取消
              </button>
            </div>

            <!-- 普通展示 -->
            <div v-else class="flex items-center gap-2.5">
              <span
                class="flex h-8 w-8 shrink-0 items-center justify-center rounded-full text-xs font-semibold uppercase"
                :class="
                  activeId === channel.channel_id
                    ? 'bg-[var(--primary)]/15 text-[var(--primary)]'
                    : 'bg-[var(--surface-high)] text-[var(--text-secondary)]'
                "
              >
                {{ initialOf(channel.name) }}
              </span>

              <div class="min-w-0 flex-1">
                <div class="flex min-w-0 items-center gap-1.5">
                  <span class="truncate text-xs font-medium" :title="channel.name">
                    {{ channel.name }}
                  </span>
                  <span
                    v-if="activeId === channel.channel_id"
                    class="inline-flex shrink-0 items-center gap-1 rounded bg-[var(--primary)]/15 px-1.5 py-0.5 text-[10px] font-medium text-[var(--primary)]"
                  >
                    <span class="h-1 w-1 rounded-full bg-[var(--primary)]" />
                    使用中
                  </span>
                  <span
                    v-if="channel.limited"
                    class="shrink-0 rounded bg-[var(--warning)]/15 px-1.5 py-0.5 text-[10px] font-medium text-[var(--warning)]"
                    title="该频道消息数接近上限（98 万+），建议新建频道存放新文件"
                  >
                    接近上限
                  </span>
                </div>
                <div
                  class="mt-1 flex flex-wrap items-center gap-x-1.5 gap-y-0.5 font-mono text-[10px] text-[var(--text-muted)]"
                >
                  <span class="whitespace-nowrap">#{{ channel.channel_id }}</span>
                  <span v-if="channel.message_id" class="whitespace-nowrap">
                    · 消息位置 {{ channel.message_id }}
                  </span>
                </div>
              </div>

              <div class="flex shrink-0 items-center gap-0.5">
                <button
                  v-if="activeId !== channel.channel_id"
                  type="button"
                  class="btn-secondary mr-1 !h-7 !px-2 !py-0 text-[11px]"
                  :disabled="busy"
                  @click="onUse(channel)"
                >
                  <Power :size="12" />
                  <span>设为当前</span>
                </button>
                <button
                  type="button"
                  class="btn-icon"
                  title="检测频道连通性"
                  :disabled="busy"
                  @click="onCheck(channel)"
                >
                  <LoaderCircle
                    v-if="checkingId === channel.channel_id"
                    :size="14"
                    class="animate-spin"
                  />
                  <ShieldCheck v-else :size="14" />
                </button>
                <button
                  type="button"
                  class="btn-icon"
                  title="重命名"
                  :disabled="busy"
                  @click="startEdit(channel)"
                >
                  <Pencil :size="14" />
                </button>
                <button
                  type="button"
                  class="btn-icon hover:!text-[var(--danger)]"
                  title="删除频道"
                  :disabled="busy"
                  @click="askDelete(channel)"
                >
                  <Trash2 :size="14" />
                </button>
              </div>
            </div>
          </li>
        </ul>
      </section>
    </div>

    <template #footer>
      <button type="button" class="btn-secondary" :disabled="busy" @click="open = false">
        关闭
      </button>
    </template>
  </BaseModal>
</template>

<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import {
  LoaderCircle,
  Megaphone,
  Pencil,
  Plus,
  Power,
  RefreshCw,
  Server,
  ShieldCheck,
  Trash2,
  TriangleAlert,
} from 'lucide-vue-next'
import BaseModal from '@/components/BaseModal.vue'
import { checkChannel, createChannel, deleteChannel, listChannels, updateChannel } from '@/api/channel'
import { useChannelStore } from '@/store/channel'
import type { ChannelItem } from '@/types'
import { errorMessage, toast } from '@/utils/toast'

const open = defineModel<boolean>({ required: true })

const channelStore = useChannelStore()

const channels = ref<ChannelItem[]>([])
const loading = ref(false)
const creating = ref(false)
const checkingId = ref<number | null>(null)
const deletingId = ref<number | null>(null)
const savingEdit = ref(false)
const editingId = ref<number | null>(null)
const editingName = ref('')
const confirmDeleteId = ref<number | null>(null)
const newChannelId = ref('')
const newChannelName = ref('')
const formHint = ref('')

const busy = computed(
  () =>
    creating.value ||
    checkingId.value !== null ||
    deletingId.value !== null ||
    savingEdit.value
)

const activeId = computed(() => channelStore.channel?.channelId ?? null)

function initialOf(name: string) {
  return (name.trim().slice(0, 1) || '#').toUpperCase()
}

function deleteHint(channel: ChannelItem) {
  const base = '频道下仍有文件时无法删除，请先清空文件。'
  if (activeId.value === channel.channel_id) {
    return `当前使用中的频道，删除后会自动切换到其他频道。${base}`
  }
  return base
}

async function loadChannels() {
  loading.value = true
  try {
    channels.value = (await listChannels()) ?? []
  } catch (error) {
    toast.error(errorMessage(error, '获取频道列表失败'))
    channels.value = []
  } finally {
    loading.value = false
  }
}

function useChannel(channel: ChannelItem) {
  channelStore.setChannel(channel.channel_id, channel.name, channel.message_id, channel.limited)
}

async function onCreate() {
  const idText = newChannelId.value.trim()
  if (!/^-?\d+$/.test(idText) || Number(idText) === 0) {
    formHint.value = '频道 ID 必须是有效的整数（超级群通常以 -100 开头）'
    return
  }
  if (!newChannelName.value) {
    formHint.value = '请输入频道名称'
    return
  }

  creating.value = true
  formHint.value = ''
  try {
    const created = await createChannel(Number(idText), newChannelName.value)
    toast.success('频道已添加')
    newChannelId.value = ''
    newChannelName.value = ''
    await loadChannels()
    if (!channelStore.hasChannel && created) {
      useChannel(created)
    }
  } catch (error) {
    formHint.value = errorMessage(error, '添加频道失败')
  } finally {
    creating.value = false
  }
}

function onUse(channel: ChannelItem) {
  cancelEdit()
  cancelDelete()
  useChannel(channel)
  toast.success(`已切换到频道「${channel.name}」`)
}

async function onCheck(channel: ChannelItem) {
  checkingId.value = channel.channel_id
  try {
    await checkChannel(channel.channel_id)
    toast.success(`频道「${channel.name}」连接正常`)
  } catch (error) {
    toast.error(errorMessage(error, '频道检测失败'))
  } finally {
    checkingId.value = null
  }
}

function startEdit(channel: ChannelItem) {
  cancelDelete()
  editingId.value = channel.channel_id
  editingName.value = channel.name
  void nextTick(() => {
    const input = document.getElementById('channel-rename-input')
    if (input instanceof HTMLInputElement) {
      input.focus()
      input.select()
    }
  })
}

function cancelEdit() {
  editingId.value = null
  editingName.value = ''
}

async function onSaveEdit(channelId: number) {
  const name = editingName.value.trim()
  if (!name || savingEdit.value) {
    return
  }
  savingEdit.value = true
  try {
    await updateChannel(channelId, name)
    toast.success('频道名称已更新')
    cancelEdit()
    await loadChannels()
    const current = channelStore.channel
    if (current && current.channelId === channelId) {
      channelStore.setChannel(current.channelId, name, current.messageId, current.limited)
    }
  } catch (error) {
    toast.error(errorMessage(error, '更新失败'))
  } finally {
    savingEdit.value = false
  }
}

function askDelete(channel: ChannelItem) {
  cancelEdit()
  confirmDeleteId.value = channel.channel_id
}

function cancelDelete() {
  confirmDeleteId.value = null
}

async function onDelete(channel: ChannelItem) {
  if (deletingId.value !== null) {
    return
  }
  deletingId.value = channel.channel_id
  try {
    const wasActive = channelStore.channel?.channelId === channel.channel_id
    await deleteChannel(channel.channel_id)
    toast.success('频道已删除')
    cancelDelete()
    await loadChannels()
    if (wasActive) {
      // 当前频道被删除后自动切到剩余频道，避免停留在已失效的频道
      const next = channels.value[0]
      if (next) {
        useChannel(next)
        toast.info(`已切换到频道「${next.name}」`)
      } else {
        channelStore.clearChannel()
      }
    }
  } catch (error) {
    toast.error(errorMessage(error, '删除失败'))
  } finally {
    deletingId.value = null
  }
}

watch(open, (visible) => {
  if (!visible) {
    return
  }
  formHint.value = ''
  newChannelId.value = ''
  newChannelName.value = ''
  confirmDeleteId.value = null
  deletingId.value = null
  savingEdit.value = false
  cancelEdit()
  void loadChannels()
})
</script>
