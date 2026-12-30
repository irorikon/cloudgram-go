<template>
  <div class="flex min-h-0 flex-col overflow-hidden rounded-lg border border-[var(--border)] bg-[var(--surface-low)]">
    <div
      class="flex flex-wrap items-center gap-2 border-b border-[var(--border)] bg-[var(--surface-container)] px-3 py-2"
    >
      <span
        class="rounded bg-[var(--surface-high)] px-1.5 py-0.5 font-mono text-[10px] font-medium text-[var(--text-secondary)]"
      >
        {{ languageText }}
      </span>
      <span v-if="highlighting" class="flex items-center gap-1 text-[10px] text-[var(--text-muted)]">
        <LoaderCircle :size="11" class="animate-spin" />
        正在高亮…
      </span>
      <span class="text-[10px] text-[var(--text-muted)]">{{ lineCount }} 行</span>

      <div class="ml-auto flex items-center gap-1">
        <button
          type="button"
          :class="toolButtonClass"
          :title="wrap ? '关闭自动换行' : '开启自动换行'"
          @click="wrap = !wrap"
        >
          <WrapText :size="13" />
          <span class="max-sm:hidden">{{ wrap ? '不换行' : '换行' }}</span>
        </button>
        <button type="button" :class="toolButtonClass" title="复制全部内容" @click="copy">
          <Check v-if="copied" :size="13" class="text-[var(--success)]" />
          <Copy v-else :size="13" />
          <span class="max-sm:hidden">{{ copied ? '已复制' : '复制' }}</span>
        </button>
      </div>
    </div>

    <div class="min-h-0 flex-1 overflow-auto">
      <div class="flex min-w-full items-stretch font-mono text-[11px] leading-[1.7]">
        <pre
          v-if="!wrap"
          class="sticky left-0 z-10 shrink-0 border-r border-[var(--border)] bg-[var(--surface)] px-2 py-3 text-right text-[var(--text-muted)] select-none"
          aria-hidden="true"
        >{{ lineNumbers }}</pre>
        <pre
          class="m-0 min-w-0 flex-1 px-3 py-3 font-mono text-[11px] text-[var(--text-primary)]"
          :class="wrap ? 'break-words whitespace-pre-wrap' : 'whitespace-pre'"
        ><code :class="plain ? '' : 'hljs'" v-html="highlighted"></code></pre>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { Check, Copy, LoaderCircle, WrapText } from 'lucide-vue-next'
import { detectCodeLanguage, escapeHtml, languageLabel } from '@/utils/preview'
import { toast } from '@/utils/toast'

const props = withDefaults(
  defineProps<{
    content: string
    fileName?: string
    /** true 时不启用语法高亮，仅显示纯文本 */
    plain?: boolean
  }>(),
  {
    fileName: '',
    plain: false,
  }
)

const toolButtonClass =
  'inline-flex h-6 cursor-pointer items-center gap-1 rounded px-1.5 text-[10px] text-[var(--text-secondary)] transition-colors hover:bg-[var(--surface-high)] hover:text-[var(--text-primary)]'

const wrap = ref(false)
const copied = ref(false)
const highlighting = ref(false)
const highlighted = ref('')
const detectedLanguage = ref('')

let highlightToken = 0
let copiedTimer = 0

const contentSafe = computed(() => props.content ?? '')
const plain = computed(() => props.plain)

const lineCount = computed(() => {
  const text = contentSafe.value
  if (!text) {
    return 0
  }
  return text.split(/\r?\n/).length
})

const lineNumbers = computed(() => {
  if (lineCount.value <= 0) {
    return '1'
  }
  return Array.from({ length: lineCount.value }, (_, index) => String(index + 1)).join('\n')
})

const languageText = computed(() => {
  if (plain.value) {
    return '纯文本'
  }
  return languageLabel(detectedLanguage.value || detectCodeLanguage(props.fileName))
})

async function highlight() {
  const token = ++highlightToken
  const text = contentSafe.value
  if (plain.value || !text) {
    highlighting.value = false
    highlighted.value = escapeHtml(text)
    detectedLanguage.value = ''
    return
  }

  const expected = detectCodeLanguage(props.fileName)
  // 未识别扩展名且内容较长时不做自动探测，避免高亮耗时阻塞预览
  if (!expected && text.length > 200_000) {
    highlighted.value = escapeHtml(text)
    detectedLanguage.value = ''
    return
  }

  highlighting.value = true
  try {
    const hljs = (await import('highlight.js/lib/common')).default
    if (token !== highlightToken) {
      return
    }

    let result: { value: string; language?: string } | null = null
    if (expected && hljs.getLanguage(expected)) {
      result = hljs.highlight(text, { language: expected, ignoreIllegals: true })
    } else if (text.length <= 200_000) {
      const auto = hljs.highlightAuto(text)
      result = { value: auto.value, language: auto.language ?? '' }
    }

    highlighted.value = result?.value ?? escapeHtml(text)
    detectedLanguage.value = result?.language ?? expected
  } catch {
    if (token === highlightToken) {
      highlighted.value = escapeHtml(text)
      detectedLanguage.value = expected
    }
  } finally {
    if (token === highlightToken) {
      highlighting.value = false
    }
  }
}

async function copy() {
  try {
    await navigator.clipboard.writeText(contentSafe.value)
    copied.value = true
    toast.success('已复制到剪贴板')
    window.clearTimeout(copiedTimer)
    copiedTimer = window.setTimeout(() => {
      copied.value = false
    }, 1800)
  } catch {
    toast.error('复制失败，请手动选择内容复制')
  }
}

watch(
  [() => props.content, () => props.fileName, () => props.plain],
  () => {
    copied.value = false
    void highlight()
  },
  { immediate: true }
)

onBeforeUnmount(() => {
  highlightToken += 1
  window.clearTimeout(copiedTimer)
})
</script>
