<template>
  <BaseModal
    v-model="open"
    title="打包下载"
    :subtitle="subtitle"
    size="md"
    :close-on-backdrop="!running"
  >
    <div class="flex flex-col gap-4">
      <div
        class="flex items-start gap-3 rounded-lg border border-[var(--border)] bg-[var(--surface-low)] px-3 py-2.5"
      >
        <Archive :size="16" class="mt-0.5 shrink-0 text-[var(--warning)]" />
        <div class="min-w-0 flex-1 text-xs">
          <p class="truncate text-[var(--text-primary)]" :title="titleLabel">{{ titleLabel }}</p>
          <p class="mt-0.5 text-[11px] text-[var(--text-muted)]">{{ summaryText }}</p>
        </div>
      </div>

      <div class="flex flex-col gap-1.5">
        <div class="flex items-center justify-between gap-2 text-[11px] text-[var(--text-secondary)]">
          <span class="flex min-w-0 items-center gap-1.5">
            <LoaderCircle v-if="running" :size="12" class="shrink-0 animate-spin" />
            <CircleCheck v-else-if="state === 'done'" :size="12" class="shrink-0 text-[var(--success)]" />
            <CircleX v-else-if="state === 'error' || state === 'canceled'" :size="12" class="shrink-0 text-[var(--danger)]" />
            <span class="truncate">{{ statusText }}</span>
          </span>
          <span class="shrink-0 tabular-nums">{{ Math.round(progress) }}%</span>
        </div>
        <div class="h-1.5 w-full overflow-hidden rounded-full bg-[var(--surface-high)]">
          <div
            class="h-full rounded-full transition-all"
            :class="barClass"
            :style="{ width: `${progress}%` }"
          />
        </div>
      </div>

      <p v-if="error" class="text-[11px] break-words text-[var(--danger)]">{{ error }}</p>
      <p v-else class="text-[11px] text-[var(--text-muted)]">
        文件会逐个读取并合并为 ZIP 压缩包，完成后自动保存到本地下载目录。
      </p>
    </div>

    <template #footer>
      <button v-if="running" type="button" class="btn-secondary" @click="cancel">取消</button>
      <button v-if="state === 'done'" type="button" class="btn-primary" @click="saveAgain">
        <Download :size="13" />
        再次保存
      </button>
      <button type="button" class="btn-secondary" :disabled="running" @click="open = false">
        关闭
      </button>
    </template>
  </BaseModal>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { Archive, CircleCheck, CircleX, Download, LoaderCircle } from 'lucide-vue-next'
import JSZip from 'jszip'
import BaseModal from '@/components/BaseModal.vue'
import { fetchFileBlob, getFilesByParentId } from '@/api/file'
import { useChannelStore } from '@/store/channel'
import type { FileItem } from '@/types'
import { formatSize } from '@/utils/format'
import { triggerDownload } from '@/utils/download'
import { errorMessage } from '@/utils/toast'

type DownloadState = 'idle' | 'collecting' | 'downloading' | 'packing' | 'done' | 'error' | 'canceled'

interface ZipEntry {
  path: string
  file: FileItem
}

const open = defineModel<boolean>({ required: true })

const props = defineProps<{
  files: FileItem[]
}>()

const channelStore = useChannelStore()

const channelId = computed(() => channelStore.channel?.channelId ?? 0)

const state = ref<DownloadState>('idle')
const progress = ref(0)
const statusText = ref('')
const error = ref('')

let abortController: AbortController | null = null
let resultBlob: Blob | null = null
let resultName = ''
let runToken = 0

const running = computed(
  () => state.value === 'collecting' || state.value === 'downloading' || state.value === 'packing'
)

const subtitle = computed(() => {
  if (running.value) {
    return '下载过程中请勿关闭页面'
  }
  if (state.value === 'done') {
    return '打包完成'
  }
  if (state.value === 'error') {
    return '打包失败'
  }
  if (state.value === 'canceled') {
    return '已取消'
  }
  return '将所选内容压缩为 ZIP'
})

const titleLabel = computed(() => {
  const files = props.files
  if (files.length === 0) {
    return '未选择内容'
  }
  if (files.length === 1) {
    const first = files[0]
    if (first) {
      return first.is_dir ? `${first.name}（文件夹）` : first.name
    }
  }
  return `共 ${files.length} 项`
})

const summaryText = computed(() => {
  const known = props.files.reduce((sum, item) => sum + (item.size || 0), 0)
  return known > 0 ? `预计大小 ${formatSize(known)} 起` : '大小将在打包时统计'
})

const barClass = computed(() => {
  if (state.value === 'error' || state.value === 'canceled') {
    return 'bg-[var(--danger)]'
  }
  if (state.value === 'done') {
    return 'bg-[var(--success)]'
  }
  return 'bg-[var(--primary)]'
})

function isCanceledError(error: unknown): boolean {
  if (error instanceof DOMException && error.name === 'AbortError') {
    return true
  }
  const message = error instanceof Error ? error.message : String(error)
  return /取消|cancel|abort/i.test(message)
}

function sleep(ms: number) {
  return new Promise((resolve) => window.setTimeout(resolve, ms))
}

function saveBlob(blob: Blob, name: string) {
  const url = URL.createObjectURL(blob)
  triggerDownload(url, name)
  window.setTimeout(() => URL.revokeObjectURL(url), 60_000)
}

function zipNameFor(files: FileItem[]): string {
  const first = files[0]
  if (files.length === 1 && first) {
    if (first.is_dir) {
      return `${first.name}.zip`
    }
    const base = first.name.replace(/\.[^.]+$/, '') || first.name
    return `${base}.zip`
  }
  return `cloudgram-${new Date().toISOString().slice(0, 10)}.zip`
}

async function collectEntries(
  path: string,
  items: FileItem[],
  entries: ZipEntry[],
  token: number
) {
  for (const item of items) {
    if (token !== runToken) {
      return
    }
    if (item.is_dir) {
      const children = await getFilesByParentId(item.id, channelId.value)
      if (Array.isArray(children) && children.length > 0) {
        await collectEntries(`${path}${item.name}/`, children, entries, token)
      } else {
        // 空文件夹写入占位目录项
        entries.push({ path: `${path}${item.name}/.keep`, file: { ...item, id: '', name: '', size: 0 } })
      }
      continue
    }
    entries.push({ path: `${path}${item.name}`, file: item })
  }
}

async function start() {
  const token = ++runToken
  abortController?.abort()
  abortController = new AbortController()
  const signal = abortController.signal

  resultBlob = null
  resultName = ''
  error.value = ''
  progress.value = 0
  state.value = 'collecting'
  statusText.value = '正在整理文件列表…'

  try {
    const entries: ZipEntry[] = []
    await collectEntries('', props.files, entries, token)
    if (token !== runToken) {
      return
    }
    if (entries.length === 0) {
      throw new Error('没有可打包的文件')
    }

    const totalBytes = entries.reduce((sum, entry) => sum + (entry.file.size || 1), 0)
    let doneBytes = 0

    state.value = 'downloading'
    const zip = new JSZip()

    for (let index = 0; index < entries.length; index += 1) {
      if (token !== runToken) {
        return
      }
      const entry = entries[index]
      if (!entry) {
        continue
      }
      if (!entry.file.id) {
        zip.folder(entry.path.replace(/\.keep$/, ''))
        continue
      }
      statusText.value = `正在读取 ${index + 1} / ${entries.length}：${entry.file.name}`
      const blob = await fetchFileBlob(entry.file.id, {
        signal,
        onProgress: (loaded) => {
          if (token !== runToken) {
            return
          }
          progress.value = Math.min(99, ((doneBytes + loaded) / totalBytes) * 100)
        },
      })
      if (token !== runToken) {
        return
      }
      zip.file(entry.path, blob)
      doneBytes += entry.file.size || blob.size
      progress.value = Math.min(99, (doneBytes / totalBytes) * 100)
    }

    state.value = 'packing'
    statusText.value = '正在压缩打包…'
    const archive = await zip.generateAsync({ type: 'blob', compression: 'STORE' }, (meta) => {
      progress.value = Math.min(99.9, 99 + (meta.percent || 0) / 1000)
    })
    if (token !== runToken) {
      return
    }

    resultBlob = archive
    resultName = zipNameFor(props.files)
    saveBlob(archive, resultName)
    progress.value = 100
    state.value = 'done'
    statusText.value = `已生成 ${resultName}`
  } catch (err) {
    if (token !== runToken) {
      return
    }
    if (isCanceledError(err)) {
      state.value = 'canceled'
      progress.value = 0
      statusText.value = '已取消打包'
      error.value = ''
      return
    }
    state.value = 'error'
    statusText.value = '打包失败'
    error.value = errorMessage(err, '打包下载失败')
  }
}

function cancel() {
  runToken += 1
  abortController?.abort()
  abortController = null
  state.value = 'canceled'
  statusText.value = '已取消打包'
  error.value = ''
  progress.value = 0
}

async function saveAgain() {
  if (!resultBlob) {
    return
  }
  saveBlob(resultBlob, resultName)
  await sleep(0)
  statusText.value = `已保存 ${resultName}`
}

watch(open, (visible) => {
  if (visible) {
    void start()
    return
  }
  if (running.value) {
    cancel()
  }
})

onBeforeUnmount(() => {
  runToken += 1
  abortController?.abort()
})


</script>
