<template>
  <BaseModal
    v-model="open"
    title="移动到"
    :subtitle="subtitle"
    size="md"
    :close-on-backdrop="!submitting"
  >
    <div class="flex flex-col gap-3">
      <!-- 当前浏览位置 -->
      <div
        class="flex min-w-0 items-center gap-1 overflow-x-auto rounded-lg border border-[var(--border)] bg-[var(--surface-low)] px-2 py-1.5 text-[11px] whitespace-nowrap"
      >
        <button
          type="button"
          class="flex shrink-0 cursor-pointer items-center gap-1 rounded px-1.5 py-0.5 transition-colors hover:bg-[var(--surface-high)]"
          :class="stack.length === 0 ? 'text-[var(--primary)]' : 'text-[var(--text-secondary)]'"
          @click="jumpTo(0)"
        >
          <House :size="12" />
          根目录
        </button>
        <template v-for="(item, index) in stack" :key="item.id">
          <ChevronRight :size="12" class="shrink-0 text-[var(--text-muted)]" />
          <button
            type="button"
            class="max-w-[140px] shrink-0 cursor-pointer truncate rounded px-1.5 py-0.5 transition-colors hover:bg-[var(--surface-high)]"
            :class="
              index === stack.length - 1 ? 'text-[var(--primary)]' : 'text-[var(--text-secondary)]'
            "
            @click="jumpTo(index + 1)"
          >
            {{ item.name }}
          </button>
        </template>
      </div>

      <!-- 文件夹列表 -->
      <div
        class="h-60 overflow-y-auto rounded-lg border border-[var(--border)] bg-[var(--surface-low)]"
      >
        <div
          v-if="loading"
          class="flex h-full items-center justify-center gap-2 text-xs text-[var(--text-muted)]"
        >
          <LoaderCircle :size="14" class="animate-spin" />
          加载中…
        </div>
        <div
          v-else-if="error"
          class="flex h-full flex-col items-center justify-center gap-2 px-4 text-center text-xs text-[var(--danger)]"
        >
          <span class="break-words">{{ error }}</span>
          <button type="button" class="btn-secondary" @click="loadFolders">
            <RefreshCw :size="12" />
            重试
          </button>
        </div>
        <div
          v-else-if="folders.length === 0"
          class="flex h-full flex-col items-center justify-center gap-1.5 text-xs text-[var(--text-muted)]"
        >
          <FolderOpen :size="20" class="opacity-50" />
          当前目录下没有子文件夹
        </div>
        <ul v-else class="p-1.5">
          <li v-for="folder in folders" :key="folder.id">
            <button
              type="button"
              class="flex w-full cursor-pointer items-center gap-2 rounded-md px-2 py-1.5 text-left text-xs transition-colors hover:bg-[var(--surface-high)]"
              :title="`进入 ${folder.name}`"
              @click="enter(folder)"
            >
              <Folder :size="14" class="shrink-0 text-[var(--warning)]" />
              <span class="min-w-0 flex-1 truncate">{{ folder.name }}</span>
              <ChevronRight :size="13" class="shrink-0 text-[var(--text-muted)]" />
            </button>
          </li>
        </ul>
      </div>

      <p class="text-[11px] text-[var(--text-muted)]">
        目标目录：<span class="text-[var(--text-primary)]">{{ targetLabel }}</span>
        <span v-if="isSameLocation" class="ml-1 text-[var(--warning)]">（与当前位置相同）</span>
      </p>
    </div>

    <template #footer>
      <button type="button" class="btn-secondary" :disabled="submitting" @click="open = false">
        取消
      </button>
      <button
        type="button"
        class="btn-primary"
        :disabled="submitting || loading || isSameLocation"
        @click="onConfirm"
      >
        <LoaderCircle v-if="submitting" :size="13" class="animate-spin" />
        <FolderInput :size="13" />
        <span>移动到此处</span>
      </button>
    </template>
  </BaseModal>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import {
  ChevronRight,
  Folder,
  FolderInput,
  FolderOpen,
  House,
  LoaderCircle,
  RefreshCw,
} from 'lucide-vue-next'
import BaseModal from '@/components/BaseModal.vue'
import { getFoldersByParentId, moveFiles } from '@/api/file'
import { useChannelStore } from '@/store/channel'
import type { FileItem } from '@/types'
import { errorMessage, toast } from '@/utils/toast'

interface StackItem {
  id: string
  name: string
}

const open = defineModel<boolean>({ required: true })

const props = defineProps<{
  files: FileItem[]
  currentParentId?: string | null
}>()

const emit = defineEmits<{
  (e: 'moved'): void
}>()

const channelStore = useChannelStore()

const stack = ref<StackItem[]>([])
const folders = ref<FileItem[]>([])
const loading = ref(false)
const submitting = ref(false)
const error = ref('')

const channelId = computed(() => channelStore.channel?.channelId ?? 0)

const movingIds = computed(() => new Set(props.files.map((file) => file.id)))
const targetId = computed(() => stack.value[stack.value.length - 1]?.id ?? '')

const subtitle = computed(() => {
  if (props.files.length === 1) {
    return props.files[0]?.name ?? ''
  }
  return `共 ${props.files.length} 个项目`
})

const targetLabel = computed(() => ['根目录', ...stack.value.map((item) => item.name)].join(' / '))

const isSameLocation = computed(() => {
  const current = props.currentParentId ?? ''
  return (
    targetId.value === current && props.files.every((file) => (file.parent_id ?? '') === current)
  )
})

async function loadFolders() {
  loading.value = true
  error.value = ''
  if (!channelId.value) {
    loading.value = false
    error.value = '请先选择频道'
    folders.value = []
    return
  }
  try {
    const list = await getFoldersByParentId(targetId.value || null, channelId.value)
    // 排除正在移动的文件夹本身，避免移动到自己内部
    folders.value = (list ?? []).filter((folder) => !movingIds.value.has(folder.id))
  } catch (err) {
    error.value = errorMessage(err, '加载文件夹失败')
    folders.value = []
  } finally {
    loading.value = false
  }
}

function enter(folder: FileItem) {
  stack.value = [...stack.value, { id: folder.id, name: folder.name }]
  void loadFolders()
}

function jumpTo(level: number) {
  stack.value = stack.value.slice(0, level)
  void loadFolders()
}

async function onConfirm() {
  if (submitting.value) {
    return
  }
  submitting.value = true
  try {
    await moveFiles(
      props.files.map((file) => file.id),
      targetId.value || null
    )
    toast.success(`已移动 ${props.files.length} 个项目`)
    emit('moved')
    open.value = false
  } catch (err) {
    toast.error(errorMessage(err, '移动失败'))
  } finally {
    submitting.value = false
  }
}

watch(open, (visible) => {
  if (!visible) {
    return
  }
  stack.value = []
  folders.value = []
  error.value = ''
  submitting.value = false
  void loadFolders()
})

</script>
