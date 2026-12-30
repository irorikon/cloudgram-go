<template>
  <div class="flex min-h-0 flex-col gap-2">
    <div class="flex flex-wrap items-center gap-2">
      <span class="text-[11px] text-[var(--text-secondary)]">
        {{ formatLabel }} · {{ cues.length }} 条字幕
      </span>
      <span v-if="parseWarning" class="text-[10px] text-[var(--warning)]">{{ parseWarning }}</span>
      <button
        type="button"
        class="preview-toggle ml-auto"
        @click="mode = mode === 'timeline' ? 'raw' : 'timeline'"
      >
        <CodeXml v-if="mode === 'timeline'" :size="12" />
        <Captions v-else :size="12" />
        {{ mode === 'timeline' ? '查看源码' : '返回时间轴' }}
      </button>
    </div>

    <div
      v-if="mode === 'raw' || cues.length === 0"
      class="rounded-lg border border-[var(--border)] bg-[var(--surface-low)] p-3"
    >
      <CodePreview :content="content" :file-name="fileName || 'subtitle.srt'" plain />
    </div>

    <div
      v-else
      class="max-h-[68vh] overflow-auto rounded-lg border border-[var(--border)] bg-[var(--surface-low)]"
    >
      <div
        v-for="cue in cues"
        :key="`${cue.index}-${cue.start}`"
        class="flex items-start gap-3 border-b border-[var(--border-muted)] px-3 py-2 last:border-b-0"
      >
        <div class="w-28 shrink-0 pt-0.5 font-mono text-[10px] text-[var(--text-muted)]">
          <div class="text-[var(--secondary)]">{{ formatTime(cue.start) }}</div>
          <div>→ {{ formatTime(cue.end) }}</div>
        </div>
        <div class="min-w-0 flex-1 text-xs leading-relaxed whitespace-pre-wrap break-words text-[var(--text-primary)]">
          {{ cue.text || '（空字幕）' }}
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { Captions, CodeXml } from 'lucide-vue-next'
import CodePreview from '@/components/preview/CodePreview.vue'
import { fileNameExt } from '@/utils/preview'

interface SubtitleCue {
  index: number
  start: number
  end: number
  text: string
}

const props = withDefaults(
  defineProps<{
    content: string
    fileName?: string
  }>(),
  { fileName: '' }
)

const mode = ref<'timeline' | 'raw'>('timeline')

const formatLabel = computed(() => {
  const ext = fileNameExt(props.fileName)
  return ext === '.vtt' ? 'WebVTT' : ext === '.ass' || ext === '.ssa' ? 'ASS/SSA' : ext === '.lrc' ? 'LRC' : 'SRT'
})

function parseTimestamp(value: string): number | null {
  const match = /^(?:(\d{1,3}):)?(\d{1,2}):(\d{1,2})(?:[.,](\d{1,3}))?$/.exec(value.trim())
  if (!match) return null
  const hours = match[1] ? Number(match[1]) : 0
  const minutes = Number(match[2] ?? 0)
  const seconds = Number(match[3] ?? 0)
  const fraction = Number((match[4] ?? '0').padEnd(3, '0')) / 1000
  return hours * 3600 + minutes * 60 + seconds + fraction
}

function decodeEntities(value: string): string {
  if (!/[&<]/.test(value)) return value
  const doc = new DOMParser().parseFromString(`<body>${value.replace(/</g, '&lt;')}</body>`, 'text/html')
  return doc.body.textContent ?? value
}

function cleanCueText(value: string): string {
  return decodeEntities(value).replace(/\r/g, '').trim()
}

function parseTimedBlocks(text: string): SubtitleCue[] {
  const blocks = text.replace(/^\uFEFF/, '').replace(/\r\n?/g, '\n').split(/\n[ \t]*\n+/)
  const cues: SubtitleCue[] = []
  const timingPattern =
    /((?:\d{1,3}:)?\d{1,2}:\d{1,2}(?:[.,]\d{1,3})?)\s*-->\s*((?:\d{1,3}:)?\d{1,2}:\d{1,2}(?:[.,]\d{1,3})?)/
  for (const block of blocks) {
    const lines = block.split('\n')
    const timingIndex = lines.findIndex((line) => timingPattern.test(line))
    if (timingIndex === -1) continue
    const timing = timingPattern.exec(lines[timingIndex] ?? '')
    if (!timing) continue
    const start = parseTimestamp(timing[1] ?? '')
    const end = parseTimestamp(timing[2] ?? '')
    if (start === null || end === null) continue
    const textLines = lines
      .slice(timingIndex + 1)
      .filter((line) => !/^\s*(NOTE|STYLE|REGION)\b/.test(line))
      .map((line) => line.replace(/<[^>]+>/g, ''))
    cues.push({ index: cues.length + 1, start, end, text: cleanCueText(textLines.join('\n')) })
  }
  return cues
}

function parseAss(text: string): SubtitleCue[] {
  const lines = text.replace(/^\uFEFF/, '').replace(/\r\n?/g, '\n').split('\n')
  let inEvents = false
  let formatFields: string[] = []
  const cues: SubtitleCue[] = []
  for (const rawLine of lines) {
    const line = rawLine.trim()
    if (!line) continue
    if (/^\[.*Events.*\]$/i.test(line)) {
      inEvents = true
      continue
    }
    if (/^\[/.test(line)) {
      inEvents = false
      continue
    }
    if (!inEvents) continue
    if (/^Format:/i.test(line)) {
      formatFields = line
        .slice(line.indexOf(':') + 1)
        .split(',')
        .map((field) => field.trim().toLowerCase())
      continue
    }
    if (!/^Dialogue:/i.test(line)) continue
    const payload = line.slice(line.indexOf(':') + 1).trim()
    const fields =
      formatFields.length > 0
        ? formatFields
        : ['layer', 'start', 'end', 'style', 'name', 'marginl', 'marginr', 'marginv', 'effect', 'text']
    const parts: string[] = []
    let rest = payload
    for (let i = 0; i < fields.length - 1; i += 1) {
      const comma = rest.indexOf(',')
      if (comma === -1) {
        parts.push(rest)
        rest = ''
      } else {
        parts.push(rest.slice(0, comma).trim())
        rest = rest.slice(comma + 1)
      }
    }
    parts.push(rest)
    const startIndex = fields.indexOf('start')
    const endIndex = fields.indexOf('end')
    const textIndex = fields.indexOf('text')
    const start = parseTimestamp(parts[Math.max(0, startIndex)] ?? '')
    const end = parseTimestamp(parts[Math.max(0, endIndex)] ?? '')
    if (start === null || end === null) continue
    const rawText = parts[textIndex >= 0 ? textIndex : parts.length - 1] ?? ''
    const cleaned = rawText
      .replace(/\{\\[^}]*\}/g, '')
      .replace(/\\[Nn]/g, '\n')
      .replace(/\\h/g, ' ')
    cues.push({ index: cues.length + 1, start, end, text: cleanCueText(cleaned) })
  }
  return cues
}

function parseLrc(text: string): SubtitleCue[] {
  const lines = text.replace(/^\uFEFF/, '').replace(/\r\n?/g, '\n').split('\n')
  const entries: Array<{ time: number; text: string }> = []
  for (const line of lines) {
    const matches = Array.from(line.matchAll(/\[(\d{1,3}):(\d{1,2})(?:[.:](\d{1,3}))?\]/g))
    if (matches.length === 0) continue
    const lyric = line.replace(/\[[^\]]*\]/g, '').trim()
    for (const match of matches) {
      const minutes = Number(match[1] ?? 0)
      const seconds = Number(match[2] ?? 0)
      const fraction = Number((match[3] ?? '0').padEnd(3, '0')) / 1000
      entries.push({ time: minutes * 60 + seconds + fraction, text: lyric })
    }
  }
  entries.sort((a, b) => a.time - b.time)
  return entries.map((entry, index) => {
    const next = entries[index + 1]
    return {
      index: index + 1,
      start: entry.time,
      end: next ? next.time : entry.time + 5,
      text: entry.text,
    }
  })
}

const cues = computed<SubtitleCue[]>(() => {
  const text = props.content ?? ''
  const ext = fileNameExt(props.fileName)
  let parsed: SubtitleCue[] = []
  if (ext === '.ass' || ext === '.ssa') {
    parsed = parseAss(text)
  } else if (ext === '.lrc') {
    parsed = parseLrc(text)
  } else {
    parsed = parseTimedBlocks(text)
  }
  return parsed.filter(
    (cue) => Number.isFinite(cue.start) && Number.isFinite(cue.end) && cue.end >= cue.start
  )
})

const parseWarning = computed(() => {
  const text = props.content ?? ''
  return text.trim() && cues.value.length === 0 ? '未识别到标准字幕时间轴，已按源码显示' : ''
})

function formatTime(seconds: number): string {
  const safe = Math.max(0, seconds)
  const hours = Math.floor(safe / 3600)
  const minutes = Math.floor((safe % 3600) / 60)
  const secs = Math.floor(safe % 60)
  const ms = Math.round((safe - Math.floor(safe)) * 1000)
  const pad = (value: number, length = 2) => String(value).padStart(length, '0')
  return hours > 0
    ? `${pad(hours)}:${pad(minutes)}:${pad(secs)}.${pad(ms, 3)}`
    : `${pad(minutes)}:${pad(secs)}.${pad(ms, 3)}`
}
</script>

<style scoped>
.preview-toggle {
  display: inline-flex;
  height: 24px;
  cursor: pointer;
  align-items: center;
  gap: 4px;
  border-radius: 4px;
  padding: 0 8px;
  font-size: 10px;
  color: var(--text-secondary);
  transition:
    color 0.15s,
    background-color 0.15s;
}
.preview-toggle:hover {
  background: var(--surface-high);
  color: var(--text-primary);
}
</style>

