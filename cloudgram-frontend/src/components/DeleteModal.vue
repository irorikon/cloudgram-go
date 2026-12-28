<template>
  <BaseModal
    v-model="open"
    title="删除确认"
    :subtitle="subtitle"
    size="md"
    :close-on-backdrop="!processing"
  >
    <div class="flex flex-col gap-4">
      <div
        class="flex items-start gap-2.5 rounded-lg border border-[var(--danger)]/30 bg-[var(--danger)]/10 px-3 py-2.5"
      >
        <TriangleAlert :size="15" class="mt-0.5 shrink-0 text-[var(--danger)]" />
        <div class="text-xs leading-relaxed text-[var(--text-secondary)]">
          将删除
          <span class="font-semibold text-[var(--text-primary)]">{{ props.files.length }}</span>
          个项目，此操作不可恢复。
        </div>
      </div>

      <ul
        v-if="props.files.length > 0"
        class="max-h-32 overflow-y-auto rounded-lg border border-[var(--border)] bg-[var(--surface-low)] p-1.5"
      >
        <li
          v-for="file in props.files"
          :key="file.id"
          class="flex items-center gap-2 rounded px-2 py-1 text-xs"
        >
          <component
            :is="kindOf(file).icon"
            :size="13"
            class="shrink-0"
            :class="kindOf(file).color"
          />
          <span class="min-w-0 flex-1 truncate" :title="file.name">{{ file.name }}</span>
          <span class="shrink-0 text-[10px] text-[var(--text-muted)]">
            {{ file.is_dir ? '文件夹' : formatSize(file.size) }}
          </span>
        </li>
      </ul>

      <label
        v-if="hasFolder"
        class="flex cursor-pointer items-start gap-2.5 rounded-lg border border-[var(--border)] px-3 py-2.5"
      >
        <input v-model="recursive" type="checkbox" class="mt-0.5" :disabled="processing" />
        <span class="flex flex-col gap-0.5">
          <span class="text-xs text-[var(--text-primary)]">递归删除文件夹内容</span>
          <span class="text-[11px] text-[var(--text-muted)]">
            关闭后，非空文件夹将无法删除
          </span>
        </span>
      </label>

      <label
        class="flex cursor-pointer items-start gap-2.5 rounded-lg border border-[var(--border)] px-3 py-2.5"
      >
        <input v-model="deleteWithTg" type="checkbox" class="mt-0.5" :disabled="processing" />
        <span class="flex flex-col gap-0.5">
          <span class="text-xs text-[var(--text-primary)]">同时删除 Telegram 中的文件分片</span>
          <span class="text-[11px] text-[var(--text-muted)]">
            开启后会同时清理频道消息，释放 Telegram 存储空间
          </span>
        </span>
      </label>

      <div v-if="progressText" class="flex items-center gap-2 text-[11px] text-[var(--text-secondary)]">
        <LoaderCircle v-if="processing" :size="12" class="animate-spin" />
        <span>{{ progressText }}</span>
      </div>

      <ul
        v-if="failed.length > 0"
        class="max-h-28 overflow-y-auto rounded-lg border border-[var(--danger)]/30 bg-[var(--danger)]/5 p-2 text-[11px] text-[var(--danger)]"
      >
        <li v-for="item in failed" :key="item.name" class="break-words">
          {{ item.name }}：{{ item.message }}
        </li>
      </ul>
    </div>

    <template #footer>
      <button type="button" class="btn-secondary" :disabled="processing" @click="open = false">
        取消
      </button>
      <button type="button" class="btn-danger" :disabled="processing || props.files.length === 0" @click="onConfirm">
        <LoaderCircle v-if="processing" :size="13" class="animate-spin" />
        <Trash2 :size="13" />
        <span>{{ processing ? '删除中…' : '确认删除' }}</span>
      </button>
    </template>
  </BaseModal>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { LoaderCircle, Trash2, TriangleAlert } from 'lucide-vue-next'
import BaseModal from '@/components/BaseModal.vue'
import { deleteFile } from '@/api/file'
import type { FileItem } from '@/types'
import { resolveFileKind } from '@/utils/fileType'
import { formatSize } from '@/utils/format'
import { errorMessage, toast } from '@/utils/toast'

const open = defineModel<boolean>({ required: true })

const props = defineProps<{
  files: FileItem[]
}>()

const emit = defineEmits<{
  (e: 'deleted', ids: string[]): void
}>()

const recursive = ref(true)
const deleteWithTg = ref(false)
const processing = ref(false)
const done = ref(0)
const failed = ref<{ name: string; message: string }[]>([])

const hasFolder = computed(() => props.files.some((file) => file.is_dir))

const subtitle = computed(() => {
  if (props.files.length === 1) {
    return props.files[0]?.name ?? ''
  }
  return `共 ${props.files.length} 个项目`
})

const progressText = computed(() => {
  if (!processing.value && failed.value.length === 0) {
    return ''
  }
  return `已处理 ${done.value} / ${props.files.length}`
})

function kindOf(file: FileItem) {
  return resolveFileKind(file.is_dir, file.name, file.mime_type)
}

watch(open, (visible) => {
  if (visible) {
    recursive.value = true
    deleteWithTg.value = false
    processing.value = false
    done.value = 0
    failed.value = []
  }
})

async function onConfirm() {
  if (processing.value) {
    return
  }
  processing.value = true
  done.value = 0
  failed.value = []
  const successIds: string[] = []

  for (const file of props.files) {
    try {
      await deleteFile(file.id, deleteWithTg.value, file.is_dir ? recursive.value : false)
      successIds.push(file.id)
    } catch (error) {
      failed.value = [...failed.value, { name: file.name, message: errorMessage(error, '删除失败') }]
    }
    done.value += 1
  }

  processing.value = false

  if (successIds.length > 0) {
    emit('deleted', successIds)
  }

  if (failed.value.length === 0) {
    toast.success(`已删除 ${successIds.length} 个项目`)
    open.value = false
  } else {
    toast.error(`${failed.value.length} 个项目删除失败`)
  }
}
</script>
