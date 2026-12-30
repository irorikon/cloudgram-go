<template>
  <div
    class="preview-table-wrap overflow-auto rounded-lg border border-[var(--border)] bg-[var(--surface-low)]"
    :style="{ maxHeight }"
  >
    <table class="preview-table">
      <thead>
        <tr>
          <th class="row-no col-corner">#</th>
          <th v-for="(label, col) in columnLabels" :key="col" class="col-label">
            {{ label }}
          </th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="(row, rowIndex) in rows" :key="rowIndex">
          <td class="row-no">{{ rowIndex + 1 }}</td>
          <template v-for="(_, colIndex) in columnLabels" :key="`${rowIndex}:${colIndex}`">
            <td
              v-if="!coveredCells.has(`${rowIndex}:${colIndex}`)"
              :rowspan="spanAt(rowIndex, colIndex)?.rowSpan"
              :colspan="spanAt(rowIndex, colIndex)?.colSpan"
              :class="{ 'first-row': headerRow && rowIndex === 0 }"
            >
              {{ cellText(row, colIndex) }}
            </td>
          </template>
        </tr>
      </tbody>
    </table>
  </div>
</template>

<script setup lang="ts">
import type { CellSpan } from '@/types/preview'

const props = withDefaults(
  defineProps<{
    rows: string[][]
    columnLabels: string[]
    merges?: Record<string, CellSpan>
    coveredCells?: Set<string>
    /** 将首行按表头样式展示（CSV/TSV） */
    headerRow?: boolean
    maxHeight?: string
  }>(),
  {
    merges: () => ({}),
    coveredCells: () => new Set<string>(),
    headerRow: false,
    maxHeight: '68vh',
  }
)

function spanAt(row: number, col: number): CellSpan | undefined {
  return props.merges[`${row}:${col}`]
}

function cellText(row: string[] | undefined, col: number): string {
  return row?.[col] ?? ''
}
</script>

<style scoped>
.preview-table {
  min-width: 100%;
  width: max-content;
  border-collapse: separate;
  border-spacing: 0;
  font-size: 11px;
  line-height: 1.55;
  color: var(--text-primary);
}

.preview-table th,
.preview-table td {
  min-width: 84px;
  max-width: 420px;
  padding: 6px 10px;
  border-right: 1px solid var(--border);
  border-bottom: 1px solid var(--border);
  text-align: left;
  vertical-align: top;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}

.preview-table th {
  background: var(--surface-container);
  color: var(--text-secondary);
  font-family: var(--font-mono);
  font-size: 10px;
  font-weight: 600;
  letter-spacing: 0.01em;
}

.preview-table thead th {
  position: sticky;
  top: 0;
  z-index: 2;
  box-shadow: inset 0 -1px 0 var(--border);
}

.preview-table .row-no {
  position: sticky;
  left: 0;
  z-index: 1;
  min-width: 46px;
  width: 46px;
  max-width: 46px;
  padding: 6px 8px;
  background: var(--surface-container);
  color: var(--text-muted);
  font-family: var(--font-mono);
  font-size: 10px;
  text-align: right;
  user-select: none;
  font-variant-numeric: tabular-nums;
}

.preview-table .col-corner {
  left: 0;
  z-index: 3;
}

.preview-table tbody tr:nth-child(even) td:not(.row-no) {
  background: color-mix(in srgb, var(--surface) 55%, transparent);
}

.preview-table tbody td.first-row {
  background: var(--surface-container);
  color: var(--text-primary);
  font-weight: 600;
}

.preview-table tbody tr:hover td:not(.row-no) {
  background: color-mix(in srgb, var(--primary) 6%, var(--surface-low));
}
</style>
