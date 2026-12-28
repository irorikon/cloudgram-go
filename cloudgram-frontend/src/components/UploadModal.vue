<template>
  <BaseModal
    v-model="open"
    title="上传文件"
    :subtitle="subtitle"
    size="lg"
    :close-on-backdrop="!uploading"
  >
    <div class="flex flex-col gap-3">
      <input ref="inputRef" type="file" multiple class="hidden" @change="onPick" />

      <div
        class="flex cursor-pointer flex-col items-center justify-center gap-1.5 rounded-lg border border-dashed px-4 py-7 text-center transition-colors"
        :class="
          dragging
            ? 'border-[var(--primary)] bg-[var(--primary)]/5'
            : 'border-[var(--border-subtle)] bg-[var(--surface-low)] hover:border-[var(--primary)]/50'
        "
        @click="pickFiles"
        @dragover.prevent="dragging = true"
        @dragleave.prevent="dragging = false"
        @drop.prevent="onDrop"
      >
        <CloudUpload :size="26" class="text-[var(--primary)]" />
        <p class="text-xs text-[var(--text-secondary)]">拖拽文件到此处，或点击选择文件</p>
        <p class="text-[11px] text-[var(--text-muted)]">大文件会按 10 MB 分片依次上传到 Telegram 频道</p>
      </div>

      <div
        v-if="channelStore.hasChannel"
        class="flex flex-wrap items-center gap-x-2 gap-y-0.5 rounded-lg border border-[var(--border)] bg-[var(--surface-low)] px-3 py-2 text-[11px] text-[var(--text-muted)]"
      >
        <span>上传目标频道：</span>
        <span class="font-medium text-[var(--text-secondary)]">
          {{ channelStore.channel?.channelName }}
        </span>
        <span class="font-mono text-[10px]">#{{ channelStore.channel?.channelId }}</span>
        <span>· 每个频道的文件目录相互独立</span>
      </div>

      <div
        v-if="!channelStore.hasChannel"
        class="flex items-start gap-2 rounded-lg border border-[var(--warning)]/30 bg-[var(--warning)]/10 px-3 py-2 text-[11px] text-[var(--warning)]"
      >
        <TriangleAlert :size="14" class="mt-0.5 shrink-0" />
        <span>尚未配置可用的 Telegram 频道，请先点击顶部频道按钮添加并选择一个频道。</span>
      </div>

      <div v-if="uploading" class="flex flex-col gap-1">
        <div class="flex items-center justify-between text-[11px] text-[var(--text-secondary)]">
          <span>总进度</span>
          <span class="tabular-nums">{{ overallProgress }}%</span>
        </div>
        <div class="h-1.5 w-full overflow-hidden rounded-full bg-[var(--surface-high)]">
          <div
            class="h-full rounded-full bg-[var(--primary)] transition-all"
            :style="{ width: `${overallProgress}%` }"
          />
        </div>
      </div>

      <ul
        v-if="items.length > 0"
        class="max-h-64 divide-y divide-[var(--border-muted)] overflow-y-auto rounded-lg border border-[var(--border)] bg-[var(--surface-low)]"
      >
        <li v-for="item in items" :key="item.id" class="flex flex-col gap-1.5 px-3 py-2">
          <div class="flex items-center gap-2">
            <component :is="iconFor(item.file)" :size="14" class="shrink-0 text-[var(--text-secondary)]" />
            <span class="min-w-0 flex-1 truncate text-xs" :title="item.file.name">{{ item.file.name }}</span>
            <span class="shrink-0 text-[10px] text-[var(--text-muted)] tabular-nums">
              {{ formatSize(item.file.size) }}
            </span>
            <span
              class="shrink-0 text-[10px] font-medium"
              :class="statusClass(item)"
            >
              {{ statusText(item) }}
            </span>
            <button
              v-if="item.status === 'pending' || item.status === 'error' || item.status === 'canceled'"
              type="button"
              class="btn-icon !h-6 !w-6"
              title="移除"
              @click="removeItem(item.id)"
            >
              <X :size="13" />
            </button>
          </div>
          <div class="h-1 w-full overflow-hidden rounded-full bg-[var(--surface-high)]">
            <div
              class="h-full rounded-full transition-all"
              :class="item.status === 'error' ? 'bg-[var(--danger)]' : 'bg-[var(--primary)]'"
              :style="{ width: `${item.progress}%` }"
            />
          </div>
          <p v-if="item.error" class="text-[10px] break-words text-[var(--danger)]">{{ item.error }}</p>
        </li>
      </ul>
    </div>

    <template #footer>
      <button
        type="button"
        class="btn-secondary mr-auto"
        :disabled="uploading || items.length === 0"
        @click="clearItems"
      >
        <Trash2 :size="13" />
        清空列表
      </button>
      <button v-if="uploading" type="button" class="btn-danger" @click="cancelRequested = true">
        <CircleX :size="13" />
        停止上传
      </button>
      <button type="button" class="btn-secondary" :disabled="uploading" @click="open = false">
        {{ completed > 0 ? '关闭' : '取消' }}
      </button>
      <button
        type="button"
        class="btn-primary"
        :disabled="uploading || pendingCount === 0 || !channelStore.hasChannel"
        @click="startUpload"
      >
        <LoaderCircle v-if="uploading" :size="13" class="animate-spin" />
        <Upload v-else :size="13" />
        <span>{{ uploading ? '上传中…' : `开始上传${pendingCount > 0 ? `（${pendingCount}）` : ''}` }}</span>
      </button>
    </template>
  </BaseModal>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import type { Component } from 'vue'
import { CircleX, CloudUpload, LoaderCircle, Trash2, TriangleAlert, Upload, X } from 'lucide-vue-next'
import BaseModal from '@/components/BaseModal.vue'
import { useChannelStore } from '@/store/channel'
import { resolveFileKind } from '@/utils/fileType'
import { formatSize } from '@/utils/format'
import { errorMessage, toast } from '@/utils/toast'
import { UploadCanceledError, uploadFileToChannel } from '@/utils/uploader'

type UploadStatus = 'pending' | 'uploading' | 'success' | 'error' | 'canceled'

interface UploadItem {
  id: number
  file: File
  progress: number
  status: UploadStatus
  error: string
}

const MAX_FILES = 50

const open = defineModel<boolean>({ required: true })

const props = defineProps<{
  parentId: string | null
}>()

const emit = defineEmits<{
  (e: 'uploaded'): void
}>()

const channelStore = useChannelStore()

const items = ref<UploadItem[]>([])
const uploading = ref(false)
const dragging = ref(false)
const cancelRequested = ref(false)
const inputRef = ref<HTMLInputElement | null>(null)

let seq = 0

const pendingCount = computed(
  () =>
    items.value.filter(
      (item) => item.status === 'pending' || item.status === 'error' || item.status === 'canceled'
    ).length
)

const completed = computed(() => items.value.filter((item) => item.status === 'success').length)

const overallProgress = computed(() => {
  const total = items.value.reduce((sum, item) => sum + (item.file.size || 0), 0)
  if (total === 0) {
    return 0
  }
  const done = items.value.reduce((sum, item) => sum + (item.file.size || 0) * (item.progress / 100), 0)
  return Math.min(100, Math.round((done / total) * 100))
})

const subtitle = computed(() => {
  if (uploading.value) {
    return '上传过程中请勿关闭页面'
  }
  return items.value.length > 0 ? `已选择 ${items.value.length} 个文件` : '支持多选与拖拽'
})

function iconFor(file: File): Component {
  return resolveFileKind(false, file.name, file.type).icon
}

function statusText(item: UploadItem): string {
  switch (item.status) {
    case 'uploading':
      return `${item.progress}%`
    case 'success':
      return '已完成'
    case 'error':
      return '失败'
    case 'canceled':
      return '已取消'
    default:
      return '等待中'
  }
}

function statusClass(item: UploadItem): string {
  switch (item.status) {
    case 'success':
      return 'text-[var(--success)]'
    case 'error':
      return 'text-[var(--danger)]'
    case 'uploading':
      return 'text-[var(--primary)]'
    case 'canceled':
      return 'text-[var(--warning)]'
    default:
      return 'text-[var(--text-muted)]'
  }
}

function pickFiles() {
  if (uploading.value) {
    return
  }
  inputRef.value?.click()
}

function addFiles(fileList: FileList | File[] | null) {
  if (!fileList) {
    return
  }
  const incoming = Array.from(fileList)
  const next: UploadItem[] = []
  let skippedEmpty = 0

  for (const file of incoming) {
    if (items.value.length + next.length >= MAX_FILES) {
      toast.warning(`一次最多上传 ${MAX_FILES} 个文件`)
      break
    }
    if (file.size === 0) {
      skippedEmpty += 1
      continue
    }
    const duplicated = items.value.some(
      (item) =>
        item.file.name === file.name &&
        item.file.size === file.size &&
        item.file.lastModified === file.lastModified
    )
    if (duplicated) {
      continue
    }
    next.push({ id: ++seq, file, progress: 0, status: 'pending', error: '' })
  }

  if (skippedEmpty > 0) {
    toast.warning(`已忽略 ${skippedEmpty} 个空文件`)
  }
  if (next.length > 0) {
    items.value = [...items.value, ...next]
  }
}

function onPick(event: Event) {
  const input = event.target as HTMLInputElement
  addFiles(input.files)
  input.value = ''
}

function onDrop(event: DragEvent) {
  dragging.value = false
  if (uploading.value) {
    return
  }
  addFiles(event.dataTransfer?.files ?? null)
}

function removeItem(id: number) {
  items.value = items.value.filter((item) => item.id !== id)
}

function clearItems() {
  if (uploading.value) {
    return
  }
  items.value = []
}

async function uploadOne(item: UploadItem, channelId: number, parentId: string | null) {
  item.status = 'uploading'
  item.progress = 0
  item.error = ''

  try {
    await uploadFileToChannel(item.file, {
      channelId,
      parentId,
      onProgress: (progress) => {
        item.progress = progress
      },
      shouldCancel: () => cancelRequested.value,
    })
    item.progress = 100
    item.status = 'success'
  } catch (error) {
    if (error instanceof UploadCanceledError) {
      item.status = 'canceled'
      item.progress = 0
      item.error = ''
      return
    }
    item.status = 'error'
    item.error = errorMessage(error, '上传失败')
  }
}

async function startUpload() {
  if (uploading.value) {
    return
  }
  const channelId = channelStore.channel?.channelId
  if (!channelId) {
    toast.error('请先配置并选择一个 Telegram 频道')
    return
  }
  if (pendingCount.value === 0) {
    return
  }

  uploading.value = true
  cancelRequested.value = false
  // 固定本次上传的目标目录，避免上传过程中切换文件夹 / 频道导致目录与频道错配
  const targetParentId = props.parentId ?? null
  const queue = items.value.filter(
    (item) => item.status === 'pending' || item.status === 'error' || item.status === 'canceled'
  )

  for (const item of queue) {
    if (cancelRequested.value) {
      break
    }
    await uploadOne(item, channelId, targetParentId)
  }

  uploading.value = false
  const succeeded = items.value.filter((item) => item.status === 'success').length
  const failed = items.value.filter((item) => item.status === 'error').length

  if (succeeded > 0) {
    emit('uploaded')
  }
  if (failed > 0) {
    toast.error(`${failed} 个文件上传失败`)
  } else if (succeeded > 0 && !cancelRequested.value) {
    toast.success(`已上传 ${succeeded} 个文件`)
  }
  if (failed === 0 && cancelRequested.value) {
    toast.info('已停止上传')
  }
}

watch(open, (visible) => {
  if (visible) {
    cancelRequested.value = false
  }
})

</script>

