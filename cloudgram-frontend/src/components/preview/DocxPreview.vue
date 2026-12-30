<template>
  <div class="flex min-h-0 flex-col">
    <div
      v-if="loading"
      class="flex min-h-[420px] items-center justify-center gap-2 rounded-lg border border-[var(--border)] bg-[var(--surface-low)] text-xs text-[var(--text-muted)]"
    >
      <LoaderCircle :size="16" class="animate-spin" />
      正在解析 Word 文档…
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

    <iframe
      v-else-if="srcdoc"
      :srcdoc="srcdoc"
      sandbox=""
      class="h-[72vh] w-full rounded-lg border border-[var(--border)] bg-white"
      :title="`Word 文档预览：${file.name}`"
    />
  </div>
</template>

<script setup lang="ts">
import { onBeforeUnmount, ref, watch } from 'vue'
import { LoaderCircle, RefreshCw, TriangleAlert } from 'lucide-vue-next'
import { fetchFileBlob } from '@/api/file'
import type { FileItem } from '@/types'
import { MAX_DOCX_PREVIEW_BYTES, sandboxedDocument } from '@/utils/preview'
import { errorMessage } from '@/utils/toast'
import { formatSize } from '@/utils/format'

const props = defineProps<{
  file: FileItem
}>()

const loading = ref(true)
const error = ref('')
const srcdoc = ref('')
const tooLarge = ref(false)

let requestToken = 0
let controller: AbortController | null = null

async function load() {
  const token = ++requestToken
  controller?.abort()
  controller = new AbortController()
  loading.value = true
  error.value = ''
  srcdoc.value = ''
  tooLarge.value = false

  if ((props.file.size || 0) > MAX_DOCX_PREVIEW_BYTES) {
    loading.value = false
    tooLarge.value = true
    error.value = `文件大小超过 ${formatSize(MAX_DOCX_PREVIEW_BYTES)}，为避免浏览器内存占用过高，已跳过在线预览，请下载后查看。`
    return
  }

  try {
    const blob = await fetchFileBlob(props.file.id, { signal: controller.signal })
    if (token !== requestToken) return

    const { renderAsync } = await import('docx-preview')
    if (token !== requestToken) return

    const bodyContainer = document.createElement('div')
    const styleContainer = document.createElement('div')
    await renderAsync(blob, bodyContainer, styleContainer, {
      inWrapper: true,
      breakPages: true,
      ignoreFonts: true,
      ignoreWidth: false,
      ignoreHeight: false,
      useBase64URL: true,
      renderHeaders: true,
      renderFooters: true,
      renderFootnotes: true,
      renderEndnotes: true,
      renderComments: false,
      renderAltChunks: false,
      renderChanges: true,
    })
    if (token !== requestToken) return

    const styles = Array.from(styleContainer.querySelectorAll('style'))
      .map((style) => style.outerHTML)
      .join('')
    srcdoc.value = sandboxedDocument(`${styles}${bodyContainer.innerHTML}`, props.file.name)
  } catch (err) {
    if (token !== requestToken) return
    error.value = errorMessage(err, 'Word 文档解析失败，请下载后查看')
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
