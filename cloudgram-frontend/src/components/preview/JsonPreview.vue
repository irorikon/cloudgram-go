<template>
  <div class="flex min-h-0 flex-col gap-2">
    <div class="flex flex-wrap items-center gap-2">
      <span class="text-[11px] text-[var(--text-secondary)]">
        JSON<span v-if="parsed.ok"> · {{ typeSummary }}</span>
      </span>

      <div class="ml-auto flex items-center gap-1">
        <template v-if="parsed.ok && mode === 'tree'">
          <button type="button" class="preview-toggle" title="展开全部节点" @click="expandMode = 'all'">
            <ChevronsUpDown :size="12" />
            全部展开
          </button>
          <button type="button" class="preview-toggle" title="折叠全部节点" @click="expandMode = 'none'">
            <ChevronsDownUp :size="12" />
            全部折叠
          </button>
        </template>
        <button type="button" class="preview-toggle" title="复制 JSON 源码" @click="copy">
          <Check v-if="copied" :size="12" class="text-[var(--success)]" />
          <Copy v-else :size="12" />
          复制
        </button>
        <button
          type="button"
          class="preview-toggle"
          :class="mode === 'tree' ? 'is-active' : ''"
          :disabled="!parsed.ok"
          @click="mode = 'tree'"
        >
          <ListTree :size="12" />
          树形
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

    <p
      v-if="!parsed.ok"
      class="rounded-md border border-[var(--warning)]/30 bg-[var(--warning)]/10 px-3 py-2 text-[11px] break-words text-[var(--warning)]"
    >
      JSON 解析失败，已按源码显示：{{ parsed.error }}
    </p>

    <CodePreview
      v-if="mode === 'raw' || !parsed.ok"
      :content="content"
      :file-name="fileName || 'data.json'"
    />

    <div
      v-else
      class="max-h-[68vh] overflow-auto rounded-lg border border-[var(--border)] bg-[var(--surface-low)] px-3 py-3"
    >
      <JsonNode :value="parsed.value" :expand-mode="expandMode" headerless last />
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref } from 'vue'
import { Check, ChevronsDownUp, ChevronsUpDown, CodeXml, Copy, ListTree } from 'lucide-vue-next'
import CodePreview from '@/components/preview/CodePreview.vue'
import JsonNode from '@/components/preview/JsonNode.vue'
import type { JsonExpandMode } from '@/types/preview'
import { fileNameExt } from '@/utils/preview'
import { toast } from '@/utils/toast'

interface JsonParseResult {
  ok: boolean
  value?: unknown
  error?: string
}

const props = withDefaults(
  defineProps<{
    content: string
    fileName?: string
  }>(),
  { fileName: '' }
)

const mode = ref<'tree' | 'raw'>('tree')
const expandMode = ref<JsonExpandMode>('default')
const copied = ref(false)

let copiedTimer = 0

function stripJsonComments(input: string): string {
  const out: string[] = []
  let inString = false
  let escaped = false
  for (let i = 0; i < input.length; i += 1) {
    const ch = input[i] ?? ''
    const next = input[i + 1] ?? ''
    if (inString) {
      out.push(ch)
      if (escaped) escaped = false
      else if (ch === '\\') escaped = true
      else if (ch === '"') inString = false
      continue
    }
    if (ch === '"') {
      inString = true
      out.push(ch)
      continue
    }
    if (ch === '/' && next === '/') {
      i += 1
      while (i + 1 < input.length && input[i + 1] !== '\n' && input[i + 1] !== '\r') i += 1
      continue
    }
    if (ch === '/' && next === '*') {
      i += 2
      while (i < input.length && !(input[i] === '*' && input[i + 1] === '/')) {
        if (input[i] === '\n') out.push('\n')
        i += 1
      }
      i += 1
      continue
    }
    out.push(ch)
  }

  const noComments = out.join('')
  let result = ''
  inString = false
  escaped = false
  for (let i = 0; i < noComments.length; i += 1) {
    const ch = noComments[i] ?? ''
    if (inString) {
      result += ch
      if (escaped) escaped = false
      else if (ch === '\\') escaped = true
      else if (ch === '"') inString = false
      continue
    }
    if (ch === '"') {
      inString = true
      result += ch
      continue
    }
    if (ch === ',') {
      let j = i + 1
      while (j < noComments.length && /\s/.test(noComments[j] ?? '')) j += 1
      const nextSignificant = noComments[j] ?? ''
      if (nextSignificant === '}' || nextSignificant === ']') continue
    }
    result += ch
  }
  return result
}

function parseJsonText(text: string, fileName: string): JsonParseResult {
  const cleanText = text.replace(/^\uFEFF/, '')
  const trimmed = cleanText.trim()
  if (!trimmed) return { ok: false, error: '文件内容为空' }

  try {
    if (fileNameExt(fileName) === '.ndjson') {
      const lines = cleanText.split(/\r?\n/)
      const values: unknown[] = []
      for (let index = 0; index < lines.length; index += 1) {
        const line = (lines[index] ?? '').trim()
        if (!line) continue
        try {
          values.push(JSON.parse(line))
        } catch {
          return { ok: false, error: `第 ${index + 1} 行不是合法的 JSON` }
        }
      }
      return { ok: true, value: values }
    }
    try {
      return { ok: true, value: JSON.parse(trimmed) }
    } catch {
      return { ok: true, value: JSON.parse(stripJsonComments(trimmed)) }
    }
  } catch (err) {
    return { ok: false, error: err instanceof Error ? err.message : '不是合法的 JSON' }
  }
}

const parsed = computed<JsonParseResult>(() => parseJsonText(props.content ?? '', props.fileName))

const typeSummary = computed(() => {
  const value = parsed.value.value
  if (Array.isArray(value)) return `数组 · ${value.length} 项`
  if (value !== null && typeof value === 'object') {
    return `对象 · ${Object.keys(value as Record<string, unknown>).length} 个字段`
  }
  if (typeof value === 'string') return `字符串 · ${value.length} 字符`
  if (value === null) return 'null'
  return typeof value
})

async function copy() {
  try {
    await navigator.clipboard.writeText(props.content ?? '')
    copied.value = true
    toast.success('已复制 JSON 源码')
    window.clearTimeout(copiedTimer)
    copiedTimer = window.setTimeout(() => {
      copied.value = false
    }, 1800)
  } catch {
    toast.error('复制失败，请手动选择内容复制')
  }
}

onBeforeUnmount(() => {
  window.clearTimeout(copiedTimer)
})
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

