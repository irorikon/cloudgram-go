<template>
  <div class="flex min-h-0 flex-1 flex-col">
    <!-- 多选操作条 -->
    <div
      v-if="selectedIds.length > 0"
      class="flex flex-wrap items-center gap-2 border-b border-[var(--border)] bg-[var(--primary)]/5 px-3 py-2 text-[11px]"
    >
      <span class="text-[var(--text-secondary)]">
        已选择 <strong class="text-[var(--primary)]">{{ selectedIds.length }}</strong> 项
      </span>
      <button type="button" class="btn-secondary !h-7 !px-2 !py-0" @click="emit('download', selectedFiles)">
        <Download :size="12" />
        下载 / 打包
      </button>
      <template v-if="!readonly">
        <button type="button" class="btn-secondary !h-7 !px-2 !py-0" @click="emit('move', selectedFiles)">
          <FolderInput :size="12" />
          移动
        </button>
        <button type="button" class="btn-danger !h-7 !px-2 !py-0" @click="emit('delete', selectedFiles)">
          <Trash2 :size="12" />
          删除
        </button>
      </template>
      <button type="button" class="btn-icon !h-7 !w-auto !px-2 text-[11px]" @click="clearSelection">
        取消选择
      </button>
    </div>

    <!-- 表头 -->
    <div
      class="sticky top-0 z-10 grid grid-cols-[28px_minmax(0,1fr)_84px_132px_152px] items-center gap-2 border-b border-[var(--border)] bg-[var(--surface)] px-3 py-2 text-[11px] text-[var(--text-muted)] max-sm:grid-cols-[28px_minmax(0,1fr)_152px]"
    >
      <input
        type="checkbox"
        class="h-3.5 w-3.5 cursor-pointer"
        :checked="allSelected"
        :indeterminate="someSelected"
        :disabled="files.length === 0"
        aria-label="全选"
        @change="toggleAll"
      />
      <button
        type="button"
        class="flex w-fit cursor-pointer items-center gap-1 transition-colors hover:text-[var(--text-primary)]"
        @click="toggleSort('name')"
      >
        <span>名称</span>
        <ArrowUp v-if="sortKey === 'name' && sortDir === 'asc'" :size="11" />
        <ArrowDown v-else-if="sortKey === 'name'" :size="11" />
      </button>
      <button
        type="button"
        class="flex cursor-pointer items-center gap-1 transition-colors hover:text-[var(--text-primary)] max-sm:hidden"
        @click="toggleSort('size')"
      >
        <span>大小</span>
        <ArrowUp v-if="sortKey === 'size' && sortDir === 'asc'" :size="11" />
        <ArrowDown v-else-if="sortKey === 'size'" :size="11" />
      </button>
      <button
        type="button"
        class="flex cursor-pointer items-center gap-1 transition-colors hover:text-[var(--text-primary)] max-sm:hidden"
        @click="toggleSort('updated')"
      >
        <span>修改时间</span>
        <ArrowUp v-if="sortKey === 'updated' && sortDir === 'asc'" :size="11" />
        <ArrowDown v-else-if="sortKey === 'updated'" :size="11" />
      </button>
      <span class="text-right">操作</span>
    </div>

    <!-- 加载中 -->
    <div v-if="loading" class="divide-y divide-[var(--border-muted)]">
      <div v-for="n in 6" :key="n" class="flex items-center gap-3 px-3 py-3">
        <div class="h-3.5 w-3.5 animate-pulse rounded bg-[var(--surface-high)]" />
        <div class="h-4 w-4 animate-pulse rounded bg-[var(--surface-high)]" />
        <div class="h-3 animate-pulse rounded bg-[var(--surface-high)]" :style="{ width: `${30 + n * 7}%` }" />
      </div>
    </div>

    <div
      v-else-if="error"
      class="flex flex-1 flex-col items-center justify-center gap-3 px-4 py-14 text-center"
    >
      <TriangleAlert :size="26" class="text-[var(--danger)]" />
      <div class="text-xs text-[var(--danger)]">{{ error }}</div>
      <button type="button" class="btn-secondary" @click="emit('refresh')">
        <RefreshCw :size="13" />
        重新加载
      </button>
    </div>

    <div
      v-else-if="files.length === 0"
      class="flex flex-1 flex-col items-center justify-center gap-2 px-4 py-16 text-center"
    >
      <FolderOpen :size="34" class="text-[var(--text-muted)] opacity-60" />
      <p class="text-xs text-[var(--text-secondary)]">当前目录为空</p>
      <p class="text-[11px] text-[var(--text-muted)]">
        {{ readonly ? '这个目录里暂时没有可浏览的文件' : '上传文件、新建文件夹，或直接把文件 / 文件夹拖到此处' }}
      </p>
    </div>

    <ul v-else class="divide-y divide-[var(--border-muted)]">
      <li
        v-for="file in sortedFiles"
        :key="file.id"
        class="group grid cursor-pointer grid-cols-[28px_minmax(0,1fr)_84px_132px_152px] items-center gap-2 px-3 py-2 transition-colors select-none max-sm:grid-cols-[28px_minmax(0,1fr)_152px]"
        :class="selectedSet.has(file.id) ? 'bg-[var(--primary)]/10' : 'hover:bg-[var(--surface-low)]'"
        @click="emit('open', file)"
        @contextmenu.prevent="openMenu($event, file)"
      >
        <input
          type="checkbox"
          class="h-3.5 w-3.5 cursor-pointer"
          :checked="selectedSet.has(file.id)"
          :aria-label="`选择 ${file.name}`"
          @click.stop
          @change="toggleSelect(file.id)"
        />

        <div class="flex min-w-0 items-center gap-2.5">
          <span
            class="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg border border-[var(--border)] bg-[var(--surface-low)]"
          >
            <component :is="kindOf(file).icon" :size="15" :class="kindOf(file).color" />
          </span>
          <div class="flex min-w-0 flex-col">
            <span class="truncate text-xs text-[var(--text-primary)]" :title="file.name">
              {{ file.name }}
            </span>
            <span class="truncate text-[10px] text-[var(--text-muted)] sm:hidden">
              {{ kindOf(file).label }}
              <template v-if="!file.is_dir"> · {{ formatSize(file.size) }}</template>
              · {{ formatDate(file.UpdatedAt || file.CreatedAt) }}
            </span>
          </div>
        </div>

        <span class="text-[11px] text-[var(--text-secondary)] tabular-nums max-sm:hidden">
          {{ file.is_dir ? '—' : formatSize(file.size) }}
        </span>

        <span class="text-[11px] text-[var(--text-muted)] tabular-nums max-sm:hidden">
          {{ formatDate(file.UpdatedAt || file.CreatedAt) }}
        </span>

        <div class="flex items-center justify-end gap-0.5">
          <button v-if="file.is_dir" type="button" class="btn-icon" title="打开文件夹" @click.stop="emit('open', file)">
            <ChevronRight :size="15" />
          </button>
          <template v-else>
            <button
              v-if="canPreview(file)"
              type="button"
              class="btn-icon sm:opacity-0 sm:group-hover:opacity-100"
              title="预览"
              @click.stop="emit('preview', file)"
            >
              <Eye :size="15" />
            </button>
            <button
              type="button"
              class="btn-icon sm:opacity-0 sm:group-hover:opacity-100"
              title="下载"
              @click.stop="emit('download', [file])"
            >
              <Download :size="15" />
            </button>
          </template>
          <template v-if="!readonly">
            <button
              type="button"
              class="btn-icon sm:opacity-0 sm:group-hover:opacity-100"
              title="重命名"
              @click.stop="emit('rename', file)"
            >
              <Pencil :size="14" />
            </button>
            <button
              type="button"
              class="btn-icon sm:opacity-0 sm:group-hover:opacity-100"
              title="移动到…"
              @click.stop="emit('move', [file])"
            >
              <FolderInput :size="15" />
            </button>
            <button
              type="button"
              class="btn-icon hover:!text-[var(--danger)] sm:opacity-0 sm:group-hover:opacity-100"
              title="删除"
              @click.stop="emit('delete', [file])"
            >
              <Trash2 :size="15" />
            </button>
          </template>
        </div>
      </li>
    </ul>

    <!-- 右键菜单 -->
    <Teleport to="body">
      <div
        v-if="menu"
        ref="menuEl"
        class="fixed z-[70] w-max min-w-[8.5rem] max-w-[min(20rem,calc(100vw-2rem))] overflow-hidden rounded-lg border border-[var(--border-subtle)] bg-[var(--surface-container)] p-1 shadow-2xl shadow-black/60"
        :style="{ left: `${menu.x}px`, top: `${menu.y}px` }"
        @contextmenu.prevent
      >
        <button v-if="menu.file.is_dir" type="button" class="menu-item" @click="runMenu('open')">
          <FolderOpen :size="13" />
          打开文件夹
        </button>
        <button v-else-if="canPreview(menu.file)" type="button" class="menu-item" @click="runMenu('preview')">
          <Eye :size="13" />
          预览
        </button>
        <button v-if="!menu.file.is_dir" type="button" class="menu-item" @click="runMenu('download')">
          <Download :size="13" />
          下载
        </button>
        <template v-if="!readonly">
          <button type="button" class="menu-item" @click="runMenu('rename')">
            <Pencil :size="13" />
            重命名
          </button>
          <button type="button" class="menu-item" @click="runMenu('move')">
            <FolderInput :size="13" />
            移动到…
          </button>
          <div class="my-1 h-px bg-[var(--border)]" />
          <button type="button" class="menu-item !text-[var(--danger)]" @click="runMenu('delete')">
            <Trash2 :size="13" />
            删除
          </button>
        </template>
      </div>
    </Teleport>

  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import {
  ArrowDown,
  ArrowUp,
  ChevronRight,
  Download,
  Eye,
  FolderInput,
  FolderOpen,
  Pencil,
  RefreshCw,
  Trash2,
  TriangleAlert,
} from 'lucide-vue-next'
import type { FileItem } from '@/types'
import { canPreview as canPreviewFile, resolveFileKind } from '@/utils/fileType'
import { sortFiles } from '@/utils/fileSort'
import type { SortDir, SortKey } from '@/utils/fileSort'
import { formatDate, formatSize } from '@/utils/format'

type MenuAction = 'open' | 'preview' | 'download' | 'rename' | 'move' | 'delete'

const props = withDefaults(
  defineProps<{
    files: FileItem[]
    loading?: boolean
    error?: string
    selectedIds?: string[]
    /** 只读模式（访客访问）：隐藏重命名 / 移动 / 删除等写操作 */
    readonly?: boolean
    /** 排序字段由父组件持有，便于其它视图（如图片预览）复用同一排序结果 */
    sortKey?: SortKey
    sortDir?: SortDir
  }>(),
  {
    loading: false,
    error: '',
    selectedIds: () => [],
    readonly: false,
    sortKey: 'name',
    sortDir: 'asc',
  }
)

const emit = defineEmits<{
  (e: 'update:selectedIds', ids: string[]): void
  (e: 'update:sortKey', key: SortKey): void
  (e: 'update:sortDir', dir: SortDir): void
  (e: 'open', file: FileItem): void
  (e: 'preview', file: FileItem): void
  (e: 'download', files: FileItem[]): void
  (e: 'rename', file: FileItem): void
  (e: 'move', files: FileItem[]): void
  (e: 'delete', files: FileItem[]): void
  (e: 'refresh'): void
}>()

const menu = ref<{ x: number; y: number; file: FileItem } | null>(null)
const menuEl = ref<HTMLElement | null>(null)

const selectedSet = computed(() => new Set(props.selectedIds))

const selectedFiles = computed(() =>
  props.files.filter((file) => selectedSet.value.has(file.id))
)

const allSelected = computed(
  () => props.files.length > 0 && props.files.every((file) => selectedSet.value.has(file.id))
)

const someSelected = computed(
  () => !allSelected.value && props.files.some((file) => selectedSet.value.has(file.id))
)

const sortedFiles = computed(() => sortFiles(props.files, props.sortKey, props.sortDir))

function kindOf(file: FileItem) {
  return resolveFileKind(file.is_dir, file.name, file.mime_type)
}

function canPreview(file: FileItem) {
  return canPreviewFile(file.is_dir, file.name, file.mime_type)
}

function toggleSort(key: SortKey) {
  if (props.sortKey === key) {
    emit('update:sortDir', props.sortDir === 'asc' ? 'desc' : 'asc')
    return
  }
  emit('update:sortKey', key)
  emit('update:sortDir', key === 'updated' ? 'desc' : 'asc')
}

function toggleSelect(id: string) {
  const next = [...props.selectedIds]
  const index = next.indexOf(id)
  if (index === -1) {
    next.push(id)
  } else {
    next.splice(index, 1)
  }
  emit('update:selectedIds', next)
}

function toggleAll() {
  if (allSelected.value) {
    emit('update:selectedIds', [])
    return
  }
  emit(
    'update:selectedIds',
    props.files.map((file) => file.id)
  )
}

function clearSelection() {
  emit('update:selectedIds', [])
}

// 列表变化后剔除已不存在的选中项
watch(
  () => props.files,
  (files) => {
    if (props.selectedIds.length === 0) {
      return
    }
    const valid = new Set(files.map((file) => file.id))
    const next = props.selectedIds.filter((id) => valid.has(id))
    if (next.length !== props.selectedIds.length) {
      emit('update:selectedIds', next)
    }
  }
)

function openMenu(event: MouseEvent, file: FileItem) {
  const width = 180
  const height = 230
  const x = Math.min(event.clientX, window.innerWidth - width - 8)
  const y = Math.min(event.clientY, window.innerHeight - height - 8)
  menu.value = { x: Math.max(8, x), y: Math.max(8, y), file }
}

function closeMenu() {
  menu.value = null
}

function runMenu(action: MenuAction) {
  const target = menu.value
  closeMenu()
  if (!target) {
    return
  }
  const file = target.file
  if (action === 'open') {
    emit('open', file)
  } else if (action === 'preview') {
    emit('preview', file)
  } else if (action === 'download') {
    emit('download', [file])
  } else if (action === 'rename') {
    emit('rename', file)
  } else if (action === 'move') {
    emit('move', [file])
  } else if (action === 'delete') {
    emit('delete', [file])
  }
}

function onWindowMouseDown(event: Event) {
  if (!menu.value) {
    return
  }
  // 菜单内部的点击（mousedown）不能关闭菜单，否则按钮的 click 事件永远不会触发
  const target = event.target
  if (target instanceof Node && menuEl.value?.contains(target)) {
    return
  }
  closeMenu()
}

function onWindowKeydown(event: KeyboardEvent) {
  if (event.key === 'Escape' && menu.value) {
    closeMenu()
  }
}

watch(menu, (value) => {
  if (value) {
    window.addEventListener('mousedown', onWindowMouseDown)
    window.addEventListener('keydown', onWindowKeydown)
    window.addEventListener('scroll', onWindowMouseDown, true)
  } else {
    window.removeEventListener('mousedown', onWindowMouseDown)
    window.removeEventListener('keydown', onWindowKeydown)
    window.removeEventListener('scroll', onWindowMouseDown, true)
  }
})

onBeforeUnmount(() => {
  window.removeEventListener('mousedown', onWindowMouseDown)
  window.removeEventListener('keydown', onWindowKeydown)
  window.removeEventListener('scroll', onWindowMouseDown, true)
})
</script>

