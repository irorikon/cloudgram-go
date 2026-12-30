<template>
  <div class="flex min-h-0 flex-col gap-2">
    <div
      v-if="loading"
      class="flex min-h-[320px] flex-col items-center justify-center gap-2 rounded-lg border border-[var(--border)] bg-[var(--surface-low)] text-xs text-[var(--text-muted)]"
    >
      <LoaderCircle :size="16" class="animate-spin" />
      <span>{{ loadingText }}</span>
    </div>

    <div
      v-else-if="error"
      class="flex min-h-[320px] flex-col items-center justify-center gap-3 rounded-lg border border-[var(--border)] bg-[var(--surface-low)] px-6 py-10 text-center"
    >
      <TriangleAlert :size="26" class="text-[var(--warning)]" />
      <p class="max-w-md text-xs break-words text-[var(--text-secondary)]">{{ error }}</p>
      <button v-if="!tooLarge" type="button" class="btn-secondary" @click="load">
        <RefreshCw :size="13" />
        重试
      </button>
    </div>

    <template v-else-if="sheets.length > 0 && activeSheet">
      <div class="flex flex-wrap items-center gap-2">
        <div class="flex max-w-full items-center gap-1 overflow-x-auto">
          <button
            v-for="(sheet, index) in sheets"
            :key="sheet.name"
            type="button"
            class="sheet-tab"
            :class="{ 'is-active': index === activeIndex }"
            @click="activeIndex = index"
          >
            {{ sheet.name }}
          </button>
        </div>
        <span class="ml-auto text-[10px] text-[var(--text-muted)]">
          {{ activeSheet.totalRows }} 行 × {{ activeSheet.totalCols }} 列
        </span>
      </div>

      <p v-if="activeSheet.truncated" class="text-[11px] text-[var(--warning)]">
        当前工作表较大，仅预览前 {{ MAX_ROWS }} 行 / 前 {{ MAX_COLS }} 列，完整内容请下载后查看。
      </p>

      <PreviewTable
        :rows="activeSheet.rows"
        :column-labels="columnLabels"
        :merges="activeSheet.merges"
        :covered-cells="activeSheet.covered"
      />
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { LoaderCircle, RefreshCw, TriangleAlert } from 'lucide-vue-next'
import { fetchFileBlob } from '@/api/file'
import PreviewTable from '@/components/preview/PreviewTable.vue'
import type { CellSpan } from '@/types/preview'
import type { FileItem } from '@/types'
import { columnLabel, MAX_SPREADSHEET_PREVIEW_BYTES } from '@/utils/preview'
import { formatSize } from '@/utils/format'
import { errorMessage } from '@/utils/toast'

const MAX_ROWS = 200
const MAX_COLS = 100

interface SheetPreview {
  name: string
  rows: string[][]
  totalRows: number
  totalCols: number
  colOffset: number
  merges: Record<string, CellSpan>
  covered: Set<string>
  truncated: boolean
}

const props = defineProps<{
  file: FileItem
}>()

const loading = ref(true)
const loadedBytes = ref(0)
const error = ref('')
const tooLarge = ref(false)
const sheets = ref<SheetPreview[]>([])
const activeIndex = ref(0)

let requestToken = 0
let controller: AbortController | null = null

const loadingText = computed(() => {
  const total = props.file.size || 0
  if (total > 0 && loadedBytes.value > 0) {
    return `正在读取并解析表格 ${formatSize(Math.min(loadedBytes.value, total))} / ${formatSize(total)}…`
  }
  return '正在读取并解析表格…'
})

const activeSheet = computed<SheetPreview | null>(() => sheets.value[activeIndex.value] ?? null)

const columnLabels = computed(() => {
  const sheet = activeSheet.value
  if (!sheet) return []
  return Array.from({ length: sheet.totalCols }, (_, index) => columnLabel(sheet.colOffset + index))
})

async function load() {
  const token = ++requestToken
  controller?.abort()
  controller = new AbortController()
  loading.value = true
  error.value = ''
  tooLarge.value = false
  loadedBytes.value = 0
  sheets.value = []
  activeIndex.value = 0

  if ((props.file.size || 0) > MAX_SPREADSHEET_PREVIEW_BYTES) {
    loading.value = false
    tooLarge.value = true
    error.value = `文件大小超过 ${formatSize(MAX_SPREADSHEET_PREVIEW_BYTES)}，已跳过在线解析，请下载后查看。`
    return
  }

  try {
    const blob = await fetchFileBlob(props.file.id, {
      signal: controller.signal,
      onProgress: (loaded) => {
        loadedBytes.value = loaded
      },
    })
    if (token !== requestToken) return

    const buffer = await blob.arrayBuffer()
    if (token !== requestToken) return
    const XLSX = await import('@e965/xlsx')
    if (token !== requestToken) return

    const workbook = XLSX.read(new Uint8Array(buffer), { type: 'array', cellDates: true })
    const previews: SheetPreview[] = []

    for (const name of workbook.SheetNames || []) {
      const worksheet = workbook.Sheets[name]
      const ref = worksheet?.['!ref']
      if (!worksheet || !ref) continue

      const range = XLSX.utils.decode_range(ref)
      const totalRows = range.e.r - range.s.r + 1
      const totalCols = range.e.c - range.s.c + 1
      const endRow = Math.min(range.e.r, range.s.r + MAX_ROWS - 1)
      const endCol = Math.min(range.e.c, range.s.c + MAX_COLS - 1)

      const rawRows = XLSX.utils.sheet_to_json(worksheet, {
        header: 1,
        raw: false,
        defval: '',
        blankrows: true,
        range: {
          s: { r: range.s.r, c: range.s.c },
          e: { r: endRow, c: endCol },
        },
      }) as unknown[][]
      const rows = rawRows.map((row) =>
        Array.isArray(row) ? row.map((cell) => (cell == null ? '' : String(cell))) : []
      )

      const merges: Record<string, CellSpan> = {}
      const covered = new Set<string>()
      const sourceMerges = (worksheet['!merges'] || []) as Array<{
        s: { r: number; c: number }
        e: { r: number; c: number }
      }>
      for (const merge of sourceMerges) {
        const r0 = Math.max(merge.s.r, range.s.r) - range.s.r
        const c0 = Math.max(merge.s.c, range.s.c) - range.s.c
        const r1 = Math.min(merge.e.r, endRow) - range.s.r
        const c1 = Math.min(merge.e.c, endCol) - range.s.c
        if (r1 < r0 || c1 < c0) continue
        merges[`${r0}:${c0}`] = { rowSpan: r1 - r0 + 1, colSpan: c1 - c0 + 1 }
        for (let r = r0; r <= r1; r += 1) {
          for (let c = c0; c <= c1; c += 1) {
            if (r !== r0 || c !== c0) covered.add(`${r}:${c}`)
          }
        }
      }

      previews.push({
        name,
        rows,
        totalRows,
        totalCols,
        colOffset: range.s.c,
        merges,
        covered,
        truncated: totalRows > MAX_ROWS || totalCols > MAX_COLS,
      })
    }

    if (previews.length === 0) {
      throw new Error('工作簿中没有可显示的工作表')
    }
    sheets.value = previews
    activeIndex.value = 0
  } catch (err) {
    if (token !== requestToken) return
    error.value = errorMessage(err, '电子表格解析失败，请下载后查看')
  } finally {
    if (token === requestToken) {
      loading.value = false
    }
  }
}

watch(
  () => props.file.id,
  () => {
    void load()
  },
  { immediate: true }
)

onBeforeUnmount(() => {
  requestToken += 1
  controller?.abort()
})
</script>

<style scoped>
.sheet-tab {
  height: 26px;
  flex-shrink: 0;
  cursor: pointer;
  border: 1px solid var(--border);
  border-radius: 4px;
  background: var(--surface-container);
  padding: 0 9px;
  font-size: 10px;
  white-space: nowrap;
  color: var(--text-secondary);
  transition:
    color 0.15s,
    border-color 0.15s,
    background-color 0.15s;
}
.sheet-tab:hover {
  color: var(--text-primary);
  border-color: var(--border-subtle);
}
.sheet-tab.is-active {
  border-color: var(--primary);
  background: color-mix(in srgb, var(--primary) 12%, transparent);
  color: var(--primary);
}
</style>

