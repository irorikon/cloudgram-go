<template>
  <div class="flex min-h-0 flex-col gap-3">
    <div
      v-if="loading"
      class="flex min-h-[320px] items-center justify-center gap-2 rounded-lg border border-[var(--border)] bg-[var(--surface-low)] text-xs text-[var(--text-muted)]"
    >
      <LoaderCircle :size="16" class="animate-spin" />
      正在加载字体…
    </div>

    <div
      v-else-if="error"
      class="flex min-h-[300px] flex-col items-center justify-center gap-3 rounded-lg border border-[var(--border)] bg-[var(--surface-low)] px-6 py-10 text-center"
    >
      <TriangleAlert :size="26" class="text-[var(--warning)]" />
      <p class="max-w-md text-xs break-words text-[var(--text-secondary)]">{{ error }}</p>
      <button v-if="!tooLarge" type="button" class="btn-secondary" @click="load">
        <RefreshCw :size="13" />
        重试
      </button>
    </div>

    <template v-else>
      <div class="flex flex-wrap items-center gap-3 rounded-lg border border-[var(--border)] bg-[var(--surface-low)] px-3 py-2.5">
        <label class="flex min-w-[180px] flex-1 items-center gap-2">
          <span class="shrink-0 text-[11px] text-[var(--text-secondary)]">示例文字</span>
          <input
            v-model="sampleText"
            type="text"
            class="input !py-1.5"
            aria-label="字体示例文字"
          />
        </label>
        <label class="flex shrink-0 items-center gap-2 text-[11px] text-[var(--text-secondary)]">
          字号
          <input
            v-model.number="fontSize"
            type="range"
            min="14"
            max="120"
            step="1"
            class="w-28 accent-[var(--primary)]"
            aria-label="预览字号"
          />
          <span class="w-10 text-right font-mono text-[10px] text-[var(--text-muted)] tabular-nums">
            {{ fontSize }}px
          </span>
        </label>
      </div>

      <div
        class="flex min-h-[300px] max-h-[64vh] items-center justify-center overflow-auto rounded-lg border border-[var(--border)] bg-[var(--surface-low)] px-5 py-8"
      >
        <p
          class="max-w-full text-center leading-[1.45] break-words whitespace-pre-wrap text-[var(--text-primary)]"
          :style="{ fontFamily: fontFamily, fontSize: `${fontSize}px` }"
        >
          {{ sampleText || '云盘 CloudGram 0123456789' }}
        </p>
      </div>

      <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
        <div class="rounded-lg border border-[var(--border)] bg-[var(--surface-low)] p-4">
          <p class="text-[10px] text-[var(--text-muted)]">大字号</p>
          <p
            class="mt-2 truncate text-[var(--text-primary)]"
            :style="{ fontFamily: fontFamily, fontSize: '56px' }"
          >
            Aa 云盘 123
          </p>
        </div>
        <div class="rounded-lg border border-[var(--border)] bg-[var(--surface-low)] p-4">
          <p class="text-[10px] text-[var(--text-muted)]">正文字号</p>
          <p
            class="mt-2 text-sm leading-relaxed break-words text-[var(--text-primary)]"
            :style="{ fontFamily: fontFamily, fontSize: '14px' }"
          >
            敏捷的棕色狐狸跳过了懒狗。The quick brown fox jumps over the lazy dog.
          </p>
        </div>
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
import { onBeforeUnmount, ref, watch } from 'vue'
import { LoaderCircle, RefreshCw, TriangleAlert } from 'lucide-vue-next'
import { fetchFileBlob } from '@/api/file'
import type { FileItem } from '@/types'
import { MAX_FONT_PREVIEW_BYTES } from '@/utils/preview'
import { formatSize } from '@/utils/format'
import { errorMessage } from '@/utils/toast'

const props = defineProps<{
  file: FileItem
}>()

const loading = ref(true)
const error = ref('')
const tooLarge = ref(false)
const fontFamily = ref('')
const sampleText = ref('云盘 CloudGram 敏捷的棕色狐狸跳过懒狗\nABCDEFGHIJKLMNOPQRSTUVWXYZ 0123456789')
const fontSize = ref(42)

let requestToken = 0
let controller: AbortController | null = null
let objectUrl = ''
let loadedFont: FontFace | null = null
let fontSeed = 0

function cleanupFont() {
  if (loadedFont) {
    document.fonts.delete(loadedFont)
    loadedFont = null
  }
  if (objectUrl) {
    URL.revokeObjectURL(objectUrl)
    objectUrl = ''
  }
  fontFamily.value = ''
}

async function load() {
  const token = ++requestToken
  controller?.abort()
  controller = new AbortController()
  loading.value = true
  error.value = ''
  tooLarge.value = false
  cleanupFont()

  if ((props.file.size || 0) > MAX_FONT_PREVIEW_BYTES) {
    loading.value = false
    tooLarge.value = true
    error.value = `字体文件超过 ${formatSize(MAX_FONT_PREVIEW_BYTES)}，已跳过在线预览，请下载后安装。`
    return
  }

  try {
    const blob = await fetchFileBlob(props.file.id, { signal: controller.signal })
    if (token !== requestToken) return
    const url = URL.createObjectURL(blob)
    if (token !== requestToken) {
      URL.revokeObjectURL(url)
      return
    }
    objectUrl = url

    fontSeed += 1
    const family = `CloudGramPreviewFont${fontSeed}`
    const font = new FontFace(family, `url("${url}")`)
    const loaded = await font.load()
    if (token !== requestToken) return
    document.fonts.add(loaded)
    loadedFont = loaded
    fontFamily.value = family
  } catch (err) {
    if (token !== requestToken) return
    cleanupFont()
    error.value = errorMessage(
      err,
      '字体加载失败：浏览器可能不支持该字体格式，或字体文件已损坏。请下载后安装查看。'
    )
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
  cleanupFont()
})
</script>
