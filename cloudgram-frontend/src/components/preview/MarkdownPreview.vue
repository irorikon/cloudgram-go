<template>
  <div class="flex min-h-0 flex-col gap-2">
    <div class="flex flex-wrap items-center gap-2">
      <span class="text-[11px] text-[var(--text-secondary)]">Markdown · {{ textStats }}</span>
      <div class="ml-auto flex items-center gap-1">
        <button
          type="button"
          class="preview-toggle"
          :class="mode === 'rendered' ? 'is-active' : ''"
          @click="mode = 'rendered'"
        >
          <BookOpenText :size="12" />
          渲染
        </button>
        <button
          type="button"
          class="preview-toggle"
          :class="mode === 'source' ? 'is-active' : ''"
          @click="mode = 'source'"
        >
          <CodeXml :size="12" />
          源码
        </button>
      </div>
    </div>

    <div
      v-if="mode === 'rendered'"
      class="markdown-body preview-scroll max-h-[68vh] max-w-none overflow-auto rounded-lg border border-[var(--border)] bg-[var(--surface-low)] px-5 py-4"
      v-html="renderedHtml"
    />
    <CodePreview
      v-else
      :content="content"
      :file-name="fileName || 'README.md'"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { BookOpenText, CodeXml } from 'lucide-vue-next'
import { marked } from 'marked'
import CodePreview from '@/components/preview/CodePreview.vue'
import { escapeHtml, sanitizePreviewHtml } from '@/utils/preview'

const props = withDefaults(
  defineProps<{
    content: string
    fileName?: string
  }>(),
  { fileName: '' }
)

const mode = ref<'rendered' | 'source'>('rendered')

const textStats = computed(() => {
  const text = props.content ?? ''
  const lines = text ? text.split(/\r?\n/).length : 0
  return `${lines} 行 · ${text.length} 字符`
})

const renderedHtml = computed(() => {
  const text = props.content ?? ''
  if (!text) {
    return ''
  }
  try {
    const raw = marked.parse(text, { gfm: true, breaks: false }) as string
    const safe = sanitizePreviewHtml(raw)
    // 在新窗口打开链接，避免离开预览；同时保留站内锚点
    const doc = new DOMParser().parseFromString(safe, 'text/html')
    doc.querySelectorAll('a[href]').forEach((anchor) => {
      const href = anchor.getAttribute('href') || ''
      if (/^javascript:/i.test(href)) {
        anchor.removeAttribute('href')
        return
      }
      if (/^https?:\/\//i.test(href)) {
        anchor.setAttribute('target', '_blank')
        anchor.setAttribute('rel', 'noopener noreferrer')
      }
    })
    return doc.body.innerHTML
  } catch {
    return `<pre>${escapeHtml(text)}</pre>`
  }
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
.preview-toggle:hover {
  background: var(--surface-high);
  color: var(--text-primary);
}
.preview-toggle.is-active {
  background: color-mix(in srgb, var(--primary) 16%, transparent);
  color: var(--primary);
}
.preview-scroll :deep(.task-list-item) {
  list-style: none;
}
.preview-scroll :deep(.task-list-item input[type='checkbox']) {
  margin-right: 6px;
  vertical-align: middle;
}
</style>
