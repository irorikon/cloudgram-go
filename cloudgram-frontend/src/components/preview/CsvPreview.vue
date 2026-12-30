<template>
  <div class="flex min-h-0 flex-col gap-2">
    <div class="flex flex-wrap items-center gap-2">
      <span class="text-[11px] text-[var(--text-secondary)]">
        {{ extLabel }} · {{ rowsTotal }} 行 × {{ columnsTotal }} 列
      </span>
      <span v-if="truncatedNote" class="text-[10px] text-[var(--warning)]">
        {{ truncatedNote }}
      </span>

      <div class="ml-auto flex items-center gap-1">
        <button
          type="button"
          class="preview-toggle"
          :class="headerRow ? 'is-active' : ''"
          :disabled="mode === 'raw'"
          title="将首行作为表头展示"
          @click="headerRow = !headerRow"
        >
          首行作为表头
        </button>
        <button
          type="button"
          class="preview-toggle"
          :class="mode === 'table' ? 'is-active' : ''"
          @click="mode = 'table'"
        >
          <Table2 :size="12" />
          表格
        </button>
        <button
          type="button"
          class="preview-toggle"
          :class="mode === 'raw' ? 'is-active' : ''"
          @click="mode = 'raw'"
        >
          <CodeXml :size="12" />
          源码
        </button>
      </div>
    </div>

    <div
      v-if="loading"
      class="flex items-center justify-center gap-2 rounded-lg border border-[var(--border)] bg-[var(--surface-low)] py-14 text-xs text-[var(--text-muted)]"
    >
      <LoaderCircle :size="15" class="animate-spin" />
      正在解析表格…
    </div>

    <div
      v-else-if="error"
      class="rounded-lg border border-[var(--border)] bg-[var(--surface-low)] px-4 py-4 text-xs text-[var(--danger)]"
    >
      {{ error }}
    </div>

    <CodePreview
      v-else-if="mode === 'raw'"
      :content="content"
      :file-name="fileName || 'table.csv'"
      plain
    />

    <div
      v-else-if="displayRows.length === 0"
      class="rounded-lg border border-[var(--border)] bg-[var(--surface-low)] px-4 py-10 text-center text-xs text-[var(--text-muted)]"
    >
      文件里没有可显示的表格数据
    </div>

    <PreviewTable
      v-else
      :rows="displayRows"
      :column-labels="columnLabels"
      :header-row="headerRow"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { CodeXml, LoaderCircle, Table2 } from 'lucide-vue-next'
import CodePreview from '@/components/preview/CodePreview.vue'
import PreviewTable from '@/components/preview/PreviewTable.vue'
import { columnLabel, fileNameExt } from '@/utils/preview'

const MAX_ROWS = 2000
const MAX_COLS = 200

const props = withDefaults(
  defineProps<{
    content: string
    fileName?: string
  }>(),
  { fileName: '' }
)

const mode = ref<'table' | 'raw'>('table')
const headerRow = ref(true)
const loading = ref(false)
const error = ref('')
const rows = ref<string[][]>([])
const columnsTotal = ref(0)
const rowsTotal = ref(0)

let parseToken = 0

const extLabel = computed(() => (fileNameExt(props.fileName) === '.tsv' ? 'TSV' : 'CSV'))

const displayRows = computed(() => rows.value)

const columnLabels = computed(() =>
  Array.from({ length: columnsTotal.value }, (_, index) => columnLabel(index))
)

const truncatedNote = computed(() => {
  const notes: string[] = []
  if (rowsTotal.value > MAX_ROWS) {
    notes.push(`仅显示前 ${MAX_ROWS} 行`)
  }
  if (columnsTotal.value > MAX_COLS) {
    notes.push(`仅显示前 ${MAX_COLS} 列`)
  }
  return notes.join('，')
})

function isBlank(text: string): boolean {
  return !text.replace(/^\uFEFF/, '').trim()
}

async function parse() {
  const token = ++parseToken
  const text = (props.content ?? '').replace(/^\uFEFF/, '')
  error.value = ''
  rows.value = []
  rowsTotal.value = 0
  columnsTotal.value = 0
  if (isBlank(text)) {
    loading.value = false
    return
  }

  loading.value = true
  try {
    const Papa = (await import('papaparse')).default
    if (token !== parseToken) {
      return
    }
    const delimiter = fileNameExt(props.fileName) === '.tsv' ? '\t' : ''
    const parsed = Papa.parse<string[]>(text, {
      delimiter,
      skipEmptyLines: 'greedy',
    })
    const allRows = (parsed.data || [])
      .map((row) => (Array.isArray(row) ? row.map((cell) => (cell == null ? '' : String(cell))) : []))
      .filter((row) => row.length > 0)

    if (allRows.length === 0) {
      throw new Error('未识别到有效的 CSV/TSV 数据')
    }

    let maxColumns = 0
    for (const row of allRows) {
      if (row.length > maxColumns) {
        maxColumns = row.length
      }
    }

    rowsTotal.value = allRows.length
    columnsTotal.value = maxColumns
    rows.value = allRows
      .slice(0, MAX_ROWS)
      .map((row) => row.slice(0, MAX_COLS))
  } catch (err) {
    if (token !== parseToken) {
      return
    }
    error.value = err instanceof Error ? err.message : '解析表格失败'
  } finally {
    if (token === parseToken) {
      loading.value = false
    }
  }
}

watch(
  [() => props.content, () => props.fileName],
  () => {
    void parse()
  },
  { immediate: true }
)
</script>

<style scoped>
.preview-toggle {
  display: inline-flex;
  height: 24px;
  cursor: pointer;
  align-items: center;
  gap: 4px;
  border-radius: 4px;
  padding: 0 7px;
  font-size: 10px;
  color: var(--text-secondary);
  transition:
    color 0.15s,
    background-color 0.15s;
}
.preview-toggle:hover:not(:disabled) {
  background: var(--surface-high);
  color: var(--text-primary);
}
.preview-toggle.is-active {
  background: color-mix(in srgb, var(--primary) 16%, transparent);
  color: var(--primary);
}
.preview-toggle:disabled {
  cursor: not-allowed;
  opacity: 0.4;
}
</style>
