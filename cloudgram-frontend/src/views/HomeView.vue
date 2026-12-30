<template>
  <div class="flex h-full flex-col bg-[var(--canvas)]">
    <AppHeader @open-channel="channelOpen = true" />

    <main
      class="relative flex min-h-0 flex-1 flex-col"
      @dragenter.prevent="onDragEnter"
      @dragover.prevent="onDragOver"
      @dragleave.prevent="onDragLeave"
      @drop.prevent="onDrop"
    >
      <div class="border-b border-[var(--border)] bg-[var(--surface-low)]">
        <div class="app-container flex flex-wrap items-center gap-2 px-3 py-2 sm:px-4">
          <PathBreadcrumb :crumbs="breadcrumbStore.crumbs" @navigate="onNavigate" />
          <span
            v-if="isGuest"
            class="inline-flex shrink-0 items-center gap-1 rounded bg-[var(--primary)]/10 px-1.5 py-0.5 text-[10px] font-medium text-[var(--primary)]"
            title="访客模式仅可浏览与下载当前目录中的内容"
          >
            <Lock :size="10" />
            访客只读
          </span>
          <div class="ml-auto flex shrink-0 items-center gap-1.5">
            <button v-if="!isGuest" type="button" class="btn-primary" @click="uploadOpen = true">
              <Upload :size="13" />
              <span>上传</span>
            </button>
            <button v-if="!isGuest" type="button" class="btn-secondary" @click="newFolderOpen = true">
              <FolderPlus :size="13" />
              <span class="max-sm:hidden">新建文件夹</span>
            </button>
            <button
              type="button"
              class="btn-icon"
              title="刷新当前目录"
              :disabled="loading"
              @click="loadFiles"
            >
              <RefreshCw :size="14" :class="loading ? 'animate-spin' : ''" />
            </button>
          </div>
        </div>
      </div>

      <div class="min-h-0 flex-1 overflow-y-auto">
        <div class="app-container flex min-h-full flex-col px-3 py-3 sm:px-4">
          <div
            class="flex min-h-0 flex-1 flex-col overflow-hidden rounded-lg border border-[var(--border)] bg-[var(--surface)]"
          >
            <FileList
              v-model:selected-ids="selectedIds"
              v-model:sort-key="sortKey"
              v-model:sort-dir="sortDir"
              :files="files"
              :loading="loading"
              :error="error"
              :readonly="isGuest"
              @open="onFileOpen"
              @preview="onPreview"
              @download="onDownload"
              @rename="onRename"
              @move="onMove"
              @delete="onDelete"
              @refresh="loadFiles"
            />
          </div>
        </div>
      </div>

      <div
        v-if="dragActive && !isGuest"
        class="pointer-events-none absolute inset-0 z-20 flex items-center justify-center bg-[var(--primary)]/10 p-4"
      >
        <div
          class="flex flex-col items-center gap-2 rounded-xl border-2 border-dashed border-[var(--primary)] bg-[var(--surface)] px-8 py-6 text-center shadow-lg"
        >
          <CloudUpload :size="28" class="text-[var(--primary)]" />
          <p class="text-sm font-medium text-[var(--text-primary)]">
            松开即可上传到「{{ currentFolderName }}」
          </p>
          <p class="text-[11px] text-[var(--text-muted)]">
            支持文件与文件夹，文件夹会按原有层级递归上传
          </p>
        </div>
      </div>
    </main>

    <AppFooter :file-count="fileCount" :folder-count="folderCount" />

    <div
      v-if="dropUploadActive"
      class="fixed right-3 bottom-3 z-30 w-72 max-w-[calc(100vw-1.5rem)] rounded-lg border border-[var(--border)] bg-[var(--surface)] p-3 shadow-xl sm:right-4 sm:bottom-4"
    >
      <div class="flex items-center gap-2">
        <LoaderCircle :size="14" class="shrink-0 animate-spin text-[var(--primary)]" />
        <span class="min-w-0 flex-1 truncate text-xs font-medium text-[var(--text-primary)]">
          正在上传到「{{ dropUploadTargetName }}」
        </span>
        <button
          type="button"
          class="btn-icon !h-6 !w-6"
          title="停止上传"
          :disabled="dropUploadCancel"
          @click="dropUploadCancel = true"
        >
          <CircleX :size="13" />
        </button>
      </div>
      <p class="mt-1 truncate text-[11px] text-[var(--text-muted)]">
        {{ dropUploadProgress.currentName || '正在准备…' }}
      </p>
      <div class="mt-2 h-1.5 w-full overflow-hidden rounded-full bg-[var(--surface-high)]">
        <div
          class="h-full rounded-full bg-[var(--primary)] transition-all"
          :style="{ width: `${dropUploadProgress.percent}%` }"
        />
      </div>
      <div class="mt-1.5 flex items-center justify-between text-[10px] text-[var(--text-muted)] tabular-nums">
        <span>{{ dropUploadProgress.percent }}%</span>
        <span>
          已完成 {{ dropUploadProgress.finishedFiles }} / {{ dropUploadProgress.totalFiles }}
          <template v-if="dropUploadProgress.failedFiles > 0">
            · 失败 {{ dropUploadProgress.failedFiles }}
          </template>
        </span>
      </div>
    </div>

    <ChannelModal v-model="channelOpen" />
    <NewFolderModal
      v-model="newFolderOpen"
      :parent-id="parentId"
      :channel-id="activeChannelId"
      @created="onCreated"
    />
    <UploadModal v-model="uploadOpen" :parent-id="parentId" @uploaded="loadFiles" />
    <RenameModal v-model="renameOpen" :file="renameTarget" @renamed="onRenamed" />
    <MoveModal
      v-model="moveOpen"
      :files="moveTargets"
      :current-parent-id="parentId"
      @moved="onMoved"
    />
    <DeleteModal v-model="deleteOpen" :files="deleteTargets" @deleted="onDeleted" />
    <DownloadModal v-model="downloadOpen" :files="downloadTargets" />
    <FilePreviewModal v-model="previewOpen" :file="previewFile" />
    <ImageViewer v-model="imageViewerOpen" :files="imageFiles" :start-id="imageStartId" />
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { CircleX, CloudUpload, FolderPlus, LoaderCircle, Lock, RefreshCw, Upload } from 'lucide-vue-next'
import AppFooter from '@/components/AppFooter.vue'
import AppHeader from '@/components/AppHeader.vue'
import ChannelModal from '@/components/ChannelModal.vue'
import DeleteModal from '@/components/DeleteModal.vue'
import DownloadModal from '@/components/DownloadModal.vue'
import FileList from '@/components/FileList.vue'
import FilePreviewModal from '@/components/FilePreviewModal.vue'
import ImageViewer from '@/components/ImageViewer.vue'
import MoveModal from '@/components/MoveModal.vue'
import NewFolderModal from '@/components/NewFolderModal.vue'
import PathBreadcrumb from '@/components/PathBreadcrumb.vue'
import RenameModal from '@/components/RenameModal.vue'
import UploadModal from '@/components/UploadModal.vue'
import { listChannels } from '@/api/channel'
import { getFileById, getFilesByParentId } from '@/api/file'
import { useBreadcrumbStore } from '@/store/breadcrumb'
import { useChannelStore } from '@/store/channel'
import { useGuestStore } from '@/store/guest'
import { useUserStore } from '@/store/user'
import type { ChannelItem, FileItem } from '@/types'
import type { BreadcrumbItem } from '@/types/breadcrumb'
import { downloadFile } from '@/utils/download'
import { collectDropEntries, runDropUpload } from '@/utils/dropUpload'
import type { DropUploadProgress, DropUploadResult } from '@/utils/dropUpload'
import { resolveFileKind } from '@/utils/fileType'
import { sortFiles } from '@/utils/fileSort'
import type { SortDir, SortKey } from '@/utils/fileSort'
import { errorMessage, toast } from '@/utils/toast'

const route = useRoute()
const router = useRouter()
const breadcrumbStore = useBreadcrumbStore()
const channelStore = useChannelStore()
const guestStore = useGuestStore()
const userStore = useUserStore()

const files = ref<FileItem[]>([])
const loading = ref(true)
const error = ref('')
const selectedIds = ref<string[]>([])

const channelOpen = ref(false)
const newFolderOpen = ref(false)
const uploadOpen = ref(false)
const renameOpen = ref(false)
const moveOpen = ref(false)
const deleteOpen = ref(false)
const downloadOpen = ref(false)
const previewOpen = ref(false)

const renameTarget = ref<FileItem | null>(null)
const moveTargets = ref<FileItem[]>([])
const deleteTargets = ref<FileItem[]>([])
const downloadTargets = ref<FileItem[]>([])
const previewFile = ref<FileItem | null>(null)

/** 列表排序状态：由本组件持有，使图片查看器与列表保持同一顺序 */
const sortKey = ref<SortKey>('name')
const sortDir = ref<SortDir>('asc')

/** 图片查看器：打开时定位到指定图片，可在当前目录的图片之间左右切换 */
const imageViewerOpen = ref(false)
const imageStartId = ref<string | null>(null)

/** 拖入上传：拖拽中的高亮遮罩与上传进度面板状态 */
const dragActive = ref(false)
const dropUploadActive = ref(false)
const dropUploadCancel = ref(false)
const dropUploadTargetName = ref('根目录')
const dropUploadProgress = ref<DropUploadProgress>({
  totalFiles: 0,
  finishedFiles: 0,
  failedFiles: 0,
  percent: 0,
  currentName: '',
})
// dragenter / dragleave 在子元素间移动时会成对触发，用计数避免遮罩闪烁
let dragDepth = 0

let loadSeq = 0
let syncSeq = 0
let lastChannelId = 0

/** 频道列表校准完成前不加载文件，避免用错误的频道发起请求 */
const channelReady = ref(false)

/** 未登录用户进入首页即为访客只读浏览（路由守卫已确认访客访问开启） */
const isGuest = computed(() => !userStore.isLoggedIn)

/** 当前频道 ID：访客模式下来自管理员配置的访客范围，0 表示不可用 */
const activeChannelId = computed(() =>
  isGuest.value ? guestStore.channelId : (channelStore.channel?.channelId ?? 0)
)

/** 访客可浏览的根目录 ID，空字符串表示频道根目录 */
const guestRootId = computed(() => (isGuest.value ? guestStore.directoryId : ''))

/** URL 路径中的当前目录 ID，根目录时为空字符串 */
const routeFolderId = computed(() => {
  const raw = route.params.folderId
  return typeof raw === 'string' ? raw : ''
})

const parentId = computed(() => breadcrumbStore.currentId || null)

const folderCount = computed(() => files.value.filter((file) => file.is_dir).length)

const fileCount = computed(() => files.value.length - folderCount.value)

/** 与文件列表显示顺序一致的图片文件集合，供图片查看器左右切换 */
const imageFiles = computed(() =>
  sortFiles(files.value, sortKey.value, sortDir.value).filter(
    (file) => !file.is_dir && resolveFileKind(false, file.name, file.mime_type).preview === 'image'
  )
)

/** 当前所在目录名称（用于拖入提示 / 进度面板标题） */
const currentFolderName = computed(() => breadcrumbStore.currentName)

async function loadFiles() {
  const channelId = activeChannelId.value
  if (!channelReady.value || !channelId) {
    return
  }
  const seq = ++loadSeq
  const target = breadcrumbStore.currentId || null
  loading.value = true
  error.value = ''
  try {
    const list = await getFilesByParentId(target, channelId)
    if (seq !== loadSeq || channelId !== activeChannelId.value) {
      return
    }
    files.value = Array.isArray(list) ? list : []
  } catch (err) {
    if (seq !== loadSeq || channelId !== activeChannelId.value) {
      return
    }
    files.value = []
    error.value = errorMessage(err, '加载文件列表失败')
  } finally {
    if (seq === loadSeq) {
      loading.value = false
    }
  }
}

/**
 * 通过 parent_id 逐级回溯，重建「根 → 当前目录」的路径链，并校验目录属于当前频道。
 * stopAtId 非空时（访客访问的根目录）回溯到该目录即停止，不暴露其上层路径。
 */
async function fetchCrumbChain(
  folderId: string,
  channelId: number,
  stopAtId = ''
): Promise<BreadcrumbItem[]> {
  const chain: BreadcrumbItem[] = []
  const visited = new Set<string>()
  let cursor = folderId
  while (cursor) {
    if (visited.has(cursor) || chain.length >= 32) {
      throw new Error('目录层级异常')
    }
    visited.add(cursor)
    const detail = await getFileById(cursor)
    if (!detail || !detail.is_dir) {
      throw new Error('目录不存在或已被删除')
    }
    if ((detail.channel_id ?? 0) !== channelId) {
      throw new Error('该目录不属于当前频道')
    }
    chain.unshift({ id: detail.id, name: detail.name })
    if (cursor === stopAtId) {
      break
    }
    cursor = detail.parent_id || ''
  }
  return chain
}

function folderLocation(id: string) {
  return id ? { name: 'home', params: { folderId: id } } : { name: 'home' }
}

/** 让面包屑与 URL 路径参数保持同步，再加载当前目录内容 */
async function syncFromRoute() {
  if (!channelReady.value) {
    return
  }
  const seq = ++syncSeq
  const channelId = activeChannelId.value
  selectedIds.value = []

  if (!channelId) {
    // 没有任何可用频道（访客模式下表示访客访问配置已失效）：清空列表并提示
    breadcrumbStore.resetCrumbs()
    loadSeq += 1
    files.value = []
    loading.value = false
    error.value = isGuest.value
      ? '访客访问未开启或配置已失效，请登录后使用'
      : '还没有可用的 Telegram 频道，请点击右上角频道按钮新建或选择频道'
    return
  }

  // 访客访问以管理员配置的目录为根，未配置目录时为频道根目录
  const rootId = guestRootId.value
  const folderId = routeFolderId.value || rootId

  if (breadcrumbStore.currentId !== folderId) {
    if (!folderId) {
      breadcrumbStore.resetCrumbs()
    } else if (breadcrumbStore.crumbs.some((crumb) => crumb.id === folderId)) {
      breadcrumbStore.navigateToId(folderId)
    } else {
      try {
        const chain = await fetchCrumbChain(folderId, channelId, rootId)
        if (seq !== syncSeq) {
          return
        }
        breadcrumbStore.setCrumbs(chain)
      } catch (err) {
        if (seq !== syncSeq) {
          return
        }
        toast.error(errorMessage(err, '目录不存在或已被删除'))
        breadcrumbStore.resetCrumbs()
        if (folderId && folderId === routeFolderId.value) {
          void router.replace({ name: 'home' })
        } else {
          // 访客根目录本身不可用时仍加载一次，把服务端错误展示在列表区域
          await loadFiles()
        }
        return
      }
    }
  }

  if (seq !== syncSeq) {
    return
  }
  await loadFiles()
}

/**
 * 校准当前频道：
 * 访客模式下频道来自管理员配置的访客范围，不读取 / 不写入本地频道偏好；
 * 管理端则用服务端频道列表校准，本地缓存的频道仍存在则保留，否则回退到列表中的第一个频道。
 */
async function ensureChannel() {
  if (isGuest.value) {
    await guestStore.load()
    breadcrumbStore.setRootName(guestStore.directory ? '访客目录' : '根目录')
    lastChannelId = activeChannelId.value
    channelReady.value = true
    void syncFromRoute()
    return
  }
  breadcrumbStore.setRootName('根目录')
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
    // 频道列表获取失败时沿用本地缓存的频道，不阻断首页
  } finally {
    lastChannelId = activeChannelId.value
    channelReady.value = true
    void syncFromRoute()
  }
}

function onNavigate(index: number) {
  const crumb = breadcrumbStore.crumbs[index]
  if (!crumb || index === breadcrumbStore.crumbs.length - 1) {
    return
  }
  // 根节点在访客模式下指向访客可浏览的根目录
  const currentId = routeFolderId.value || guestRootId.value
  if (crumb.id === currentId) {
    return
  }
  void router.push(folderLocation(crumb.id))
}

function onFileOpen(file: FileItem) {
  if (file.is_dir) {
    if (routeFolderId.value === file.id) {
      return
    }
    breadcrumbStore.enterFolder(file)
    void router.push(folderLocation(file.id))
    return
  }
  openPreview(file)
}

function onPreview(file: FileItem) {
  openPreview(file)
}

/** 统一预览入口：图片使用支持左右切换 / 缩放 / 旋转的查看器，其它类型使用通用预览弹窗 */
function openPreview(file: FileItem) {
  if (!file.is_dir && resolveFileKind(false, file.name, file.mime_type).preview === 'image') {
    imageStartId.value = file.id
    imageViewerOpen.value = true
    return
  }
  previewFile.value = file
  previewOpen.value = true
}

function onDownload(list: FileItem[]) {
  if (list.length === 0) {
    return
  }
  const first = list[0]
  if (list.length === 1 && first && !first.is_dir) {
    downloadFile(first)
    toast.info(`开始下载：${first.name}`)
    return
  }
  downloadTargets.value = list
  downloadOpen.value = true
}

function onRename(file: FileItem) {
  if (isGuest.value) {
    return
  }
  renameTarget.value = file
  renameOpen.value = true
}

function onRenamed(payload: { id: string; name: string }) {
  const target = files.value.find((file) => file.id === payload.id)
  if (target) {
    target.name = payload.name
  }
  if (target?.is_dir) {
    breadcrumbStore.renameFolder(payload.id, payload.name)
  }
}

function onMove(list: FileItem[]) {
  if (isGuest.value || list.length === 0) {
    return
  }
  moveTargets.value = list
  moveOpen.value = true
}

function onMoved() {
  selectedIds.value = []
  void loadFiles()
}

function onDelete(list: FileItem[]) {
  if (isGuest.value || list.length === 0) {
    return
  }
  deleteTargets.value = list
  deleteOpen.value = true
}

function onDeleted(ids: string[]) {
  const removed = new Set(ids)
  files.value = files.value.filter((file) => !removed.has(file.id))
  selectedIds.value = selectedIds.value.filter((id) => !removed.has(id))
  // 兜底同步一次服务端状态
  void loadFiles()
}

function onCreated() {
  void loadFiles()
}

function hasDraggedFiles(event: DragEvent): boolean {
  const types = event.dataTransfer?.types
  return !!types && Array.from(types).includes('Files')
}

function onDragEnter(event: DragEvent) {
  if (isGuest.value || !hasDraggedFiles(event) || dropUploadActive.value) {
    return
  }
  dragDepth += 1
  dragActive.value = true
}

function onDragOver(event: DragEvent) {
  if (!hasDraggedFiles(event)) {
    return
  }
  if (event.dataTransfer) {
    event.dataTransfer.dropEffect = dropUploadActive.value || isGuest.value ? 'none' : 'copy'
  }
}

function onDragLeave() {
  if (dragDepth === 0) {
    return
  }
  dragDepth -= 1
  if (dragDepth === 0) {
    dragActive.value = false
  }
}

async function onDrop(event: DragEvent) {
  dragDepth = 0
  dragActive.value = false
  const transfer = event.dataTransfer
  if (!transfer) {
    return
  }
  if (isGuest.value) {
    toast.warning('访客模式仅支持浏览与下载，登录后才能上传文件')
    return
  }
  if (dropUploadActive.value) {
    toast.warning('当前有上传任务正在进行，请等待完成或先停止')
    return
  }
  const channelId = activeChannelId.value
  if (!channelReady.value || !channelId) {
    toast.error('请先配置并选择一个 Telegram 频道')
    return
  }

  // 固定本次拖入的目标频道与目录，避免上传过程中切换目录导致位置错乱
  const targetParentId = parentId.value
  dropUploadTargetName.value = currentFolderName.value

  // DataTransfer 只在事件回调同步阶段有效，collectDropEntries 会先同步取出所有条目再递归读取目录
  const { entries, skipped } = await collectDropEntries(
    Array.from(transfer.items ?? []),
    Array.from(transfer.files ?? [])
  )
  if (skipped > 0) {
    toast.warning(`${skipped} 个条目无法读取，已跳过`)
  }
  if (entries.length === 0) {
    return
  }

  dropUploadCancel.value = false
  dropUploadProgress.value = {
    totalFiles: 0,
    finishedFiles: 0,
    failedFiles: 0,
    percent: 0,
    currentName: '',
  }
  dropUploadActive.value = true

  let result: DropUploadResult
  try {
    result = await runDropUpload({
      entries,
      channelId,
      parentId: targetParentId,
      shouldCancel: () => dropUploadCancel.value,
      onProgress: (progress) => {
        dropUploadProgress.value = progress
      },
    })
  } catch (error) {
    toast.error(errorMessage(error, '上传失败'))
    return
  } finally {
    dropUploadActive.value = false
  }

  if (result.skippedEmpty > 0) {
    toast.warning(`已忽略 ${result.skippedEmpty} 个空文件`)
  }
  if (result.failed > 0) {
    const firstError = result.errors[0]
    toast.error(`${result.failed} 个文件上传失败${firstError ? `：${firstError}` : ''}`)
  }
  if (result.succeeded > 0) {
    toast.success(
      result.canceled
        ? `已停止上传，已完成 ${result.succeeded} 个文件`
        : `已上传 ${result.succeeded} 个文件`
    )
  } else if (result.canceled) {
    toast.info('已停止上传')
  }

  // 仍停留在拖入时的频道和目录时刷新列表（可能已创建新文件夹 / 上传了新文件）
  if (targetParentId === parentId.value && channelId === activeChannelId.value) {
    void loadFiles()
  }
}

/** 阻止在页面其他区域误放文件时浏览器直接打开该文件 */
function preventWindowFileDrop(event: DragEvent) {
  if (hasDraggedFiles(event)) {
    event.preventDefault()
  }
}

watch(
  routeFolderId,
  () => {
    void syncFromRoute()
  },
  { immediate: true }
)

/** 切换频道：重置面包屑并回到该频道的根目录，再加载新频道的文件 */
watch(activeChannelId, (channelId) => {
  if (!channelReady.value || channelId === lastChannelId) {
    return
  }
  lastChannelId = channelId
  selectedIds.value = []
  breadcrumbStore.resetCrumbs()
  if (routeFolderId.value) {
    void router.replace({ name: 'home' })
    return
  }
  void syncFromRoute()
})

onMounted(() => {
  window.addEventListener('dragover', preventWindowFileDrop)
  window.addEventListener('drop', preventWindowFileDrop)
  void ensureChannel()
})

onBeforeUnmount(() => {
  window.removeEventListener('dragover', preventWindowFileDrop)
  window.removeEventListener('drop', preventWindowFileDrop)
})

</script>
