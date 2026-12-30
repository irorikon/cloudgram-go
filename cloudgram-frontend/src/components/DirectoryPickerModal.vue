<template>
  <BaseModal v-model="open" title="选择目录" :subtitle="subtitle" size="md">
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
            :class="index === stack.length - 1 ? 'text-[var(--primary)]' : 'text-[var(--text-secondary)]'"
            @click="jumpTo(index + 1)"
          >
            {{ item.name }}
          </button>
        </template>
      </div>

      <!-- 文件夹列表 -->
      <div class="h-60 overflow-y-auto rounded-lg border border-[var(--border)] bg-[var(--surface-low)]">
        <div
          v-if="!channelId"
          class="flex h-full items-center justify-center px-4 text-center text-xs text-[var(--text-muted)]"
        >
          请先选择频道
        </div>
        <div
          v-else-if="loading"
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
        已选目录：<span class="text-[var(--text-primary)]">{{ targetPath || '频道根目录' }}</span>
      </p>
    </div>

    <template #footer>
      <button type="button" class="btn-secondary" @click="open = false">取消</button>
      <button type="button" class="btn-primary" :disabled="loading || !channelId" @click="onConfirm">
        <FolderInput :size="13" />
        <span>选择当前目录</span>
      </button>
    </template>
  </BaseModal>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { ChevronRight, Folder, FolderInput, FolderOpen, House, LoaderCircle, RefreshCw } from 'lucide-vue-next'
import BaseModal from '@/components/BaseModal.vue'
import { getFoldersByParentId } from '@/api/file'
import type { FileItem } from '@/types'
import { errorMessage } from '@/utils/toast'

interface StackItem {
  id: string
  name: string
}

const open = defineModel<boolean>({ required: true })

const props = defineProps<{
  channelId: number
  channelName?: string
}>()

const emit = defineEmits<{
  (e: 'picked', path: string): void
}>()

const stack = ref<StackItem[]>([])
const folders = ref<FileItem[]>([])
const loading = ref(false)
const error = ref('')

/** 当前浏览位置对应的父目录 ID，空字符串表示频道根目录 */
const targetId = computed(() => stack.value[stack.value.length - 1]?.id ?? '')

/** 当前浏览位置对应的目录路径，空字符串表示频道根目录 */
const targetPath = computed(() => (stack.value.length ? `/${stack.value.map((item) => item.name).join('/')}` : ''))

const subtitle = computed(() => {
  const channel = props.channelName || (props.channelId ? `#${props.channelId}` : '未选择频道')
  return `${channel} · ${stack.value.length ? stack.value.map((item) => item.name).join(' / ') : '根目录'}`
})

async function loadFolders() {
  loading.value = true
  error.value = ''
  if (!props.channelId) {
    loading.value = false
    folders.value = []
    return
  }
  try {
    folders.value = (await getFoldersByParentId(targetId.value || null, props.channelId)) ?? []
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

function onConfirm() {
  emit('picked', targetPath.value)
  open.value = false
}

function reset() {
  stack.value = []
  folders.value = []
  error.value = ''
  loading.value = false
}

watch(open, (visible) => {
  if (!visible) {
    return
  }
  reset()
  void loadFolders()
})

// 弹窗打开时切换频道：回到根目录重新加载
watch(
  () => props.channelId,
  () => {
    if (!open.value) {
      return
    }
    reset()
    void loadFolders()
  }
)
</script>
